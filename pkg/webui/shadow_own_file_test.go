package webui

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A linked player's track is looked for on this player's own drives at every poll of the shadow decks. The look was made under the lock that
// every shadow request takes: a stick that did not answer stopped the shadow decks, their positions and this player's own posts.
func TestAStickThatDoesNotAnswerDoesNotStopTheShadowDecks(t *testing.T) {
	stuck, answer := make(chan struct{}), make(chan struct{})
	look := findOwnFile
	var hang atomic.Bool
	findOwnFile = func(np, dataRoot, mediaRoot string, engineCache bool) string {
		if !hang.Load() {
			return "/media/USB/Contents/track.flac"
		}
		select {
		case stuck <- struct{}{}:
		default:
		}
		<-answer
		return ""
	}
	s := New(Config{UIDir: filepath.Join(t.TempDir(), "ui"), StateDir: t.TempDir()}, nil)
	defer s.Close()
	defer func() { // every look ends before the real one is put back
		close(answer)
		for busy := true; busy; time.Sleep(time.Millisecond) {
			s.shadow.ownFileMu.Lock()
			busy = false
			for _, f := range s.shadow.ownFiles {
				busy = busy || f.look != nil
			}
			s.shadow.ownFileMu.Unlock()
		}
		findOwnFile = look
	}()
	s.shadow.dataRoot, s.shadow.mediaRoot = t.TempDir(), t.TempDir()
	post := func(net string) {
		s.shadow.mu.Lock()
		s.shadow.peerDecks[1] = peerDeck{deckState: deckState{Deck: 1, Net: net}, ip: "192.0.2.7", at: time.Now()}
		s.shadow.mu.Unlock()
	}
	compose := func() chan []deckState {
		c := make(chan []deckState, 1)
		go func() { c <- s.shadowComposeLegacy("24", time.Now()) }()
		return c
	}
	quick := func(what string) {
		t.Helper()
		done := make(chan int, 1)
		go func() {
			r := httptest.NewRequest("POST", "/v1/enginex/decks/alive", strings.NewReader("[]"))
			r.RemoteAddr = "127.0.0.1:40000"
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			done <- w.Code
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: another shadow request waits for the stick", what)
		}
	}
	post("net://uuid/USB/Contents/track.flac")
	if out := <-compose(); len(out) != 1 || out[0].Path != "/media/USB/Contents/track.flac" {
		t.Fatalf("this player's own file: %+v", out)
	}
	hang.Store(true)
	for range 3 { // three polls: the last answer stands
		c := compose()
		quick("a known track")
		select {
		case out := <-c:
			if len(out) != 1 || out[0].Path != "/media/USB/Contents/track.flac" || out[0].Loading {
				t.Fatalf("a stick that does not answer took the track away: %+v", out)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the poll waits for the stick")
		}
	}
	s.shadow.ownFileMu.Lock()
	n := len(s.shadow.ownFiles)
	s.shadow.ownFileMu.Unlock()
	if n != 1 {
		t.Fatalf("%d tracks kept in mind, want 1", n)
	}
	// A new track: its first answer is waited for, but by its own poll only.
	post("net://uuid/USB/Contents/next.flac")
	c := compose()
	select {
	case <-stuck:
	case <-time.After(5 * time.Second):
		t.Fatal("the new track is not looked for")
	}
	quick("a new track")
	select {
	case out := <-c:
		t.Fatalf("answered without having looked: %+v", out)
	case <-time.After(100 * time.Millisecond):
	}
}
