package stems

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"testing"
	"time"
)

// Review 107 (lane C+E, GPT-6.2) findings, as regression tests.

// TestProxyShortRenderWithFinalReplyFallsBackToTheDeck (P1): a renderer that answered one block of 40, then padded
// the rest with empty replies and its final zero reply and exited 0, must not leave Engine with a short render
// marked complete. The final reply while frames are owed is a failure, so the deck's separator takes the rest and
// Engine gets every frame. On 76834a23 Engine got the 1024 frames and its final reply and the session was
// reported complete without the fallback.
func TestProxyShortRenderWithFinalReplyFallsBackToTheDeck(t *testing.T) {
	tail := "sleep 1\ni=0\nwhile [ $i -le 41 ]; do printf 'returnFrames=0\\n\\n'; i=$((i+1)); done\nexit 0\n"
	fallbackRun(t, fallbackWorker(true, tail), 40, fallbackBlock)
}

// TestProxyWorkerThatNeverSpeaksFallsBackAtStartupTimeout (P2): the backend flushes HTTP 200 before it reads the
// worker's stdout, so a worker that never greets must be bounded by the startup timeout, not only the stall
// watchdog (30 s, and only while frames are owed). The deck's separator then finishes the session.
func TestProxyWorkerThatNeverSpeaksFallsBackAtStartupTimeout(t *testing.T) {
	prev := startupTimeout
	startupTimeout = 400 * time.Millisecond
	t.Cleanup(func() { startupTimeout = prev })
	fallbackRun(t, []string{"/bin/sh", "-c", "exec cat >/dev/null"}, 8, 0)
}

// TestProxyWorkerThatNeverSpeaksErrsUnavailableWithoutFallback (P2): with no deck fallback the same worker ends
// the attempt with ErrUnavailable at the startup timeout instead of running until the caller cancels.
func TestProxyWorkerThatNeverSpeaksErrsUnavailableWithoutFallback(t *testing.T) {
	prev := startupTimeout
	startupTimeout = 300 * time.Millisecond
	t.Cleanup(func() { startupTimeout = prev })
	s := httptest.NewServer(&Backend{Secret: secret, Worker: []string{"/bin/sh", "-c", "exec cat >/dev/null"}, Slot: make(chan struct{}, 1)})
	defer s.Close()
	engine, _ := fallbackEngine(2)
	in, send := io.Pipe()
	defer send.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Proxy(ctx, s.URL, secret, in, io.Discard) }()
	go send.Write(engine)
	select {
	case err := <-done:
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Proxy err=%v, want ErrUnavailable", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a worker that never greets held the attempt past the startup timeout")
	}
}
