package bridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"github.com/Cd1s/EngineX-OS/pkg/rbstate"
	"github.com/Cd1s/EngineX-OS/pkg/rekordbox"
)

// Write-back never removes a cue from rekordbox's files that the DJ did not delete on the deck.

func passNow(t *testing.T, mount string) WriteBackResult {
	t.Helper()
	wb, err := WriteBackCues(t.Context(), mount, WriteBackOptions{DateDir: "2026-12-22", SkipPreparingCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	return wb
}

func extHasPad(t *testing.T, mount string, idx int, pad uint32) bool {
	t.Helper()
	for _, c := range readSingleANLZCues(t, mount, issue381ANLZRel(idx, "EXT")) {
		if c.HotCue == pad {
			return true
		}
	}
	return false
}

// storedWithoutCues is a stick with n tracks with hot cue A; Engine stored the first one without it. mark: this deck knows.
func storedWithoutCues(t *testing.T, n int, filled, mark bool) (string, []rules8Track) {
	t.Helper()
	tracks := make([]rules8Track, n)
	for i := range tracks {
		tracks[i].file = rules8File{"lame", 2257, 2257}
	}
	mount := rules8Stick(t, tracks, []rekordbox.Cue{rules8A}, true)
	s := snapshot(t, mount)
	perf := onDemandPerf(t, mount, s.LibraryUUID, trackOf(t, s, tracks[0].rel))
	if !filled {
		root, err := rbstate.StageRoot()
		if err != nil {
			t.Fatal(err)
		}
		if err = os.RemoveAll(filepath.Join(root, s.LibraryUUID)); err != nil {
			t.Fatal(err)
		}
	}
	if mark {
		if err := NoteCuesOwed(s.LibraryUUID, tracks[0].id); err != nil {
			t.Fatal(err)
		}
	}
	engineSaves(t, mount, tracks[0].id, perf)
	return mount, tracks
}

// rekordbox's files in the same session.
func TestCuesOwedDoNotStopTheOtherTracks(t *testing.T) {
	mount, tracks := storedWithoutCues(t, 2, true, true)
	passNow(t, mount)
	if h := snapshot(t, mount).Header; !h.CuesOwed || !h.Pending.None() {
		t.Fatalf("owed %v, pending %+v: want the row noted and nothing pending", h.CuesOwed, h.Pending)
	}
	rules8Edit(t, mount, tracks[1].id, 1, 1000, 1700001000)
	if passNow(t, mount); !extHasPad(t, mount, 2, 2) {
		t.Fatal("the hot cue the DJ set on another track is not in rekordbox's file")
	}
	if !extHasPad(t, mount, 1, 1) {
		t.Fatal("the first track's own hot cue is gone")
	}
	// The next insert, on another deck, still looks at the row, and only once.
	t.Setenv(rbstate.StageEnv, t.TempDir())
	mountNow(t, mount, MountOptions{OnDemand: true})
	if !readPerfRow(t, mount, tracks[0].id).untouched() || snapshot(t, mount).Header.CuesOwed {
		t.Fatal("the next insert did not put the row right")
	}
	if res := mountNow(t, mount, MountOptions{OnDemand: true}); !res.Bypassed {
		t.Fatalf("the insert after that is not the quick one: %+v", res)
	}
}

// another deck and the stick was pulled before a pass. It never becomes the baseline of the DJ's next edits.
func TestRowWithoutCuesIsNeverTheBaseline(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		filled, moved, insert, now bool
	}{
		{name: "Engine analysed it"},
		{name: "edited before the first pass", now: true},
		{name: "another deck", moved: true},
		{name: "another deck, row filled in between", filled: true, moved: true},
		{name: "another deck, with an insert", filled: true, moved: true, insert: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mount, tracks := storedWithoutCues(t, 1, tc.filled, tc.moved)
			if tc.moved {
				t.Setenv(rbstate.StageEnv, t.TempDir())
			}
			if tc.insert {
				mountNow(t, mount, MountOptions{OnDemand: true})
			}
			if !tc.now {
				passNow(t, mount)
			}
			for i, slot := range []int{1, 2} {
				rules8Edit(t, mount, tracks[0].id, slot, 1000+300*float64(i), 1700001000+int64(i))
				if passNow(t, mount); !extHasPad(t, mount, 1, 1) {
					t.Fatalf("rekordbox's hot cue A is gone after the DJ's cue %d", i+1)
				}
			}
		})
	}
}

// are written.
func TestWholeRowOfAnotherDeckIsStillTheBaseline(t *testing.T) {
	tracks := []rules8Track{{file: rules8File{"lame", 2257, 2257}}}
	mount := rules8Stick(t, tracks, []rekordbox.Cue{rules8A}, true)
	t.Setenv(rbstate.StageEnv, t.TempDir())
	passNow(t, mount)
	rules8Edit(t, mount, tracks[0].id, 1, 1000, 1700001000)
	if passNow(t, mount); !extHasPad(t, mount, 1, 1) || !extHasPad(t, mount, 1, 2) {
		t.Fatal("A and the DJ's B are not both in rekordbox's file")
	}
	if snapshot(t, mount).Header.CuesOwed {
		t.Fatal("a whole row is taken for one without cues")
	}
}

// Engine has eight loop slots. A track with more loops in rekordbox keeps them all when the DJ sets a hot cue.
func TestWriteBackKeepsLoopsEngineHasNoSlotFor(t *testing.T) {
	cues := []rekordbox.Cue{rules8A}
	for i := range uint32(10) {
		cues = append(cues, rekordbox.Cue{Loop: true, TimeMS: 300 + 100*i, EndMS: 350 + 100*i, Name: "L"})
	}
	tracks := []rules8Track{{file: rules8File{"lame", 2257, 2257}}}
	mount := rules8Stick(t, tracks, cues, true)
	passNow(t, mount)
	rules8Edit(t, mount, tracks[0].id, 1, 1000, 1700001000)
	passNow(t, mount)
	loops := 0
	for _, c := range readSingleANLZCues(t, mount, issue381ANLZRel(1, "EXT")) {
		if c.Loop && c.HotCue == 0 {
			loops++
		}
	}
	if loops != 10 || !extHasPad(t, mount, 1, 2) {
		t.Fatalf("%d of rekordbox's 10 loops left, the DJ's hot cue B written: %v", loops, extHasPad(t, mount, 1, 2))
	}
	// Eight are Engine's to keep in step: deleted on the deck, one goes from rekordbox's files too.
	eight := cues[1:9]
	deck := enginedb.DeckCues{SampleRate: 44100}
	for i, c := range eight[1:] {
		deck.Loops[i] = &enginedb.DeckLoop{StartSamples: float64(c.TimeMS) * 44.1, EndSamples: float64(c.EndMS) * 44.1}
	}
	if left := mergeEngineCues(eight, deck, 0, false); len(left) != 7 {
		t.Fatalf("%d loops left of eight after one was deleted, want 7", len(left))
	}
}
