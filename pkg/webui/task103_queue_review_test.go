package webui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTask103QueueReview(t *testing.T) {
	t.Run("recover_intent_after_unlink", func(t *testing.T) {
		state := t.TempDir()
		s := &Server{cfg: Config{StateDir: state}}
		p := filepath.Join(t.TempDir(), "test.stems")
		if err := os.WriteFile(p, []byte("fixture-only"), 0600); err != nil {
			t.Fatal(err)
		}
		cmd, err := s.stageStemsCommand(stemsDeckCommand{Action: "recalculate", Filename: filepath.Base(p), LibraryRoot: filepath.Dir(p), TrackID: 1})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		// Simulate restart between remove and queue commit, with no deck or live service.
		fresh := &Server{cfg: Config{StateDir: state}}
		fresh.stemsMgr.mu.Lock()
		fresh.ensureStemsCommandsLoadedLocked()
		n := len(fresh.stemsMgr.commands)
		fresh.stemsMgr.mu.Unlock()
		if n != 1 {
			t.Fatalf("restarted with target gone; recovery kept %d records, want durable intent %s", n, cmd.ID)
		}
	})
	t.Run("delete_hint_never_evicts_recalc_after_reload", func(t *testing.T) {
		state := t.TempDir()
		s := &Server{cfg: Config{StateDir: state}}
		for i := 0; i < maxStemsCommands; i++ {
			s.stemsMgr.commands = append(s.stemsMgr.commands, stemsDeckCommand{Action: "recalculate", ID: fmt.Sprintf("recalc-%02d", i)})
		}
		s.stemsMgr.loaded = true
		if err := s.saveStemsCommandsLocked(); err != nil {
			t.Fatal(err)
		}
		// Skipping/rejecting a cache-only delete hint when full is safe.
		hint, err := s.stageStemsCommand(stemsDeckCommand{Action: "delete", Filename: "hint.stems"})
		if err == nil {
			if _, err = s.commitStemsCommand(hint.ID); err != nil {
				t.Fatal(err)
			}
		}
		fresh := &Server{cfg: Config{StateDir: state}}
		var recalc int
		for _, c := range fresh.listStemsCommands() {
			if c.Action == "recalculate" {
				recalc++
			}
		}
		if recalc != maxStemsCommands {
			t.Fatalf("reload kept %d recalcs out of %d after one cache-drop hint", recalc, maxStemsCommands)
		}
	})
}
