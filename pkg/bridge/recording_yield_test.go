package bridge

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func setupFakeEngineProc(t *testing.T, fdTarget string, fdFlags string) (string, func()) {
	t.Helper()
	proc := t.TempDir()
	pidDir := filepath.Join(proc, "4242")
	if err := os.MkdirAll(filepath.Join(pidDir, "fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pidDir, "fdinfo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pidDir, "comm"), []byte("Engine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fdTarget != "" {
		if err := os.Symlink(fdTarget, filepath.Join(pidDir, "fd", "7")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pidDir, "fdinfo", "7"), []byte("pos:\t0\nflags:\t"+fdFlags+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	origProc := engineProcDir
	origMedia := engineMediaDir
	engineProcDir = proc
	enginePIDMu.Lock()
	enginePIDProc = ""
	enginePIDMu.Unlock()
	return pidDir, func() {
		engineProcDir = origProc
		engineMediaDir = origMedia
		enginePIDMu.Lock()
		enginePIDProc = ""
		enginePIDMu.Unlock()
	}
}

func TestIsEngineRecordingDistinguishesWriteFromPlaybackAndMount(t *testing.T) {
	mediaRoot := t.TempDir()
	mountA := filepath.Join(mediaRoot, "RB-USB")
	mountB := filepath.Join(mediaRoot, "OTHER-USB")
	wavA := filepath.Join(mountA, "Engine Library", "Recordings", "Rec-001.WAV")

	// Read-only WAV (track playback on a deck) must NOT report recording.
	pidDir, cleanup := setupFakeEngineProc(t, wavA, "0100000") // O_RDONLY | O_LARGEFILE
	defer cleanup()
	engineMediaDir = mediaRoot + "/"

	if IsEngineRecording(mountA) {
		t.Fatal("O_RDONLY .wav fd must not report IsEngineRecording")
	}
	if IsAnyEngineRecording() {
		t.Fatal("O_RDONLY .wav fd must not report IsAnyEngineRecording")
	}

	// Writable WAV (O_WRONLY = 1) must report recording on mountA only, not mountB.
	if err := os.WriteFile(filepath.Join(pidDir, "fdinfo", "7"), []byte("pos:\t4096\nflags:\t0100001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsEngineRecording(mountA) {
		t.Fatal("O_WRONLY .wav fd must report IsEngineRecording on target mount")
	}
	if IsEngineRecording(mountB) {
		t.Fatal("recording on mountA must not report IsEngineRecording on mountB")
	}
	if !IsAnyEngineRecording() {
		t.Fatal("O_WRONLY .wav fd under mediaRoot must report IsAnyEngineRecording")
	}

	// Non-WAV writable file (e.g. m.db) must not falsely trigger recording.
	_ = os.Remove(filepath.Join(pidDir, "fd", "7"))
	if err := os.Symlink(filepath.Join(mountA, "Engine Library", "Database2", "m.db"), filepath.Join(pidDir, "fd", "7")); err != nil {
		t.Fatal(err)
	}
	if IsEngineRecording(mountA) {
		t.Fatal("writable m.db fd must not report IsEngineRecording")
	}
}

func TestPacerHaltsWhileRecordingOnTargetMount(t *testing.T) {
	mediaRoot := t.TempDir()
	mountA := filepath.Join(mediaRoot, "RB-USB")
	mountB := filepath.Join(mediaRoot, "OTHER-USB")
	wavA := filepath.Join(mountA, "Engine Library", "Recordings", "set.wav")

	pidDir, cleanup := setupFakeEngineProc(t, wavA, "0100002") // O_RDWR
	defer cleanup()
	engineMediaDir = mediaRoot + "/"

	origGap := loadingPollGap
	loadingPollGap = 5 * time.Millisecond
	defer func() { loadingPollGap = origGap }()

	// Pacer on unrelated mountB does not block.
	pB := newPacer(context.Background(), mountB)
	if pB.isLoading() {
		t.Fatal("pacer for mountB must not block when recording on mountA")
	}

	// Pacer on mountA blocks until the recording fd closes.
	pA := newPacer(context.Background(), mountA)
	if !pA.isLoading() {
		t.Fatal("pacer for mountA must report loading while recording on mountA")
	}
	done := make(chan error, 1)
	go func() { done <- pA.waitNotLoading() }()
	select {
	case err := <-done:
		t.Fatalf("waitNotLoading returned early while recording was active: %v", err)
	case <-time.After(25 * time.Millisecond):
	}

	// Close the WAV fd -> pacer resumes immediately.
	if err := os.Remove(filepath.Join(pidDir, "fd", "7")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("waitNotLoading returned error after recording stopped: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waitNotLoading did not resume after recording fd closed")
	}
}

func TestCueWatcherDefersWriteBackWhileRecording(t *testing.T) {
	mediaRoot := t.TempDir()
	mountA := filepath.Join(mediaRoot, "RB-USB")
	if err := os.MkdirAll(filepath.Join(mountA, "Engine Library", "Database2"), 0o755); err != nil {
		t.Fatal(err)
	}
	wavA := filepath.Join(mountA, "Engine Library", "Recordings", "set.wav")

	pidDir, cleanup := setupFakeEngineProc(t, wavA, "0100001") // O_WRONLY
	defer cleanup()
	engineMediaDir = mediaRoot + "/"

	var passCalls atomic.Int32
	w := &CueWatcher{
		poll:   10 * time.Millisecond,
		quiet:  10 * time.Millisecond,
		retry:  15 * time.Millisecond,
		sticks: map[string]*cueStick{},
		pass: func(ctx context.Context, mount string, opts WriteBackOptions) (WriteBackResult, error) {
			passCalls.Add(1)
			return WriteBackResult{}, nil
		},
	}
	st := &cueStick{}
	w.sticks[mountA] = st

	// Pass 1 while recording: must skip write-back and schedule a retry.
	done1 := make(chan struct{})
	st.running = done1
	w.run(context.Background(), mountA, st, done1)
	if got := passCalls.Load(); got != 0 {
		t.Fatalf("expected 0 cue write-back passes while recording, got %d", got)
	}
	if st.due.IsZero() {
		t.Fatal("expected deferred cue write-back to schedule a retry")
	}

	// Stop recording (remove WAV fd) -> next pass executes normally.
	if err := os.Remove(filepath.Join(pidDir, "fd", "7")); err != nil {
		t.Fatal(err)
	}
	done2 := make(chan struct{})
	st.running = done2
	st.due = time.Time{}
	w.run(context.Background(), mountA, st, done2)
	if got := passCalls.Load(); got != 1 {
		t.Fatalf("expected 1 cue write-back pass after recording stopped, got %d", got)
	}
}
