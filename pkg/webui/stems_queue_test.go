package webui

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// crashRun runs fn with a hook that "kills the process" at the nth time the named
// durable step is reached, and reports whether it did.
func crashRun(point string, nth int, fn func()) (crashed bool) {
	count := 0
	stemsCrashHook = func(p string) bool {
		if p != point {
			return false
		}
		count++
		return count == nth
	}
	defer func() {
		stemsCrashHook = nil
		if r := recover(); r != nil {
			if _, ok := r.(stemsCrashSignal); ok {
				crashed = true
				return
			}
			panic(r)
		}
	}()
	fn()
	return false
}

func (f *r3Fixture) restart(t *testing.T) {
	t.Helper()
	f.s = f.newServer(t)
	seedIdleShadow(f.s)
}

func (f *r3Fixture) diskCommands(t *testing.T) []stemsDeckCommand {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.stateDir, stemsCommandsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []stemsDeckCommand
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("queue file unreadable after a crash: %v", err)
	}
	return out
}

// invariant: the original stem file exists or a runnable command persists.
func (f *r3Fixture) assertNeverNeither(t *testing.T, stemPath, stage string) {
	t.Helper()
	if _, err := os.Stat(stemPath); err == nil {
		return
	}
	for _, c := range f.diskCommands(t) {
		if c.Filename == filepath.Base(stemPath) {
			return
		}
	}
	t.Fatalf("%s: the stem is gone and no command persists (neither)", stage)
}

func (f *r3Fixture) poll(t *testing.T) []stemsDeckCommand {
	t.Helper()
	w := f.gateway("GET", "/v1/enginex/stems/commands", "")
	if w.Code != http.StatusOK {
		t.Fatalf("poll = %d: %s", w.Code, w.Body.String())
	}
	var r struct {
		Commands []stemsDeckCommand `json:"commands"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return r.Commands
}

func (f *r3Fixture) verify(t *testing.T, id string, ok bool, uid string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"id": id, "ok": ok, "universalId": uid})
	return f.gateway("POST", "/v1/enginex/stems/commands/verify", string(b))
}

func (f *r3Fixture) recalcA(t *testing.T) *httptest.ResponseRecorder {
	return f.do("POST", "/api/stems/recalculate", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, r3SameStem))
}

func (f *r3Fixture) deleteA(t *testing.T) *httptest.ResponseRecorder {
	return f.do("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, r3SameStem))
}

// settle drives the deck's side until the queue is quiet: verify every intent,
// poll to resume unlinks. It returns the deck-visible commands.
func (f *r3Fixture) settle(t *testing.T) []stemsDeckCommand {
	t.Helper()
	for i := 0; i < 4; i++ {
		cmds := f.poll(t)
		again := false
		for _, c := range cmds {
			if c.Phase == stemPhaseIntent {
				if w := f.verify(t, c.ID, true, "1"); w.Code != http.StatusOK {
					t.Fatalf("verify = %d: %s", w.Code, w.Body.String())
				}
				again = true
			}
		}
		if !again {
			return cmds
		}
	}
	t.Fatal("queue did not settle")
	return nil
}

// P1.1: a crash between ANY two durable steps leaves the original or a runnable
// command, and a restart finishes the work.
func TestStemsQueueCrashPointsRecalculate(t *testing.T) {
	// {point, nth, where}: where=request means during POST recalculate, verify during the deck's verify.
	cases := []struct {
		point string
		nth   int
		phase string
	}{
		{"write-before-rename", 1, "request"},
		{"staged", 1, "request"},
		{"write-before-rename", 1, "verify"},
		{"verified", 1, "verify"},
		{"before-unlink", 1, "verify"},
		{"after-unlink", 1, "verify"},
		{"write-before-rename", 2, "verify"}, // the commit write after the unlink
		{"after-commit", 1, "verify"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s#%d_%s", tc.point, tc.nth, tc.phase), func(t *testing.T) {
			f := newR3Fixture(t)
			stem := filepath.Join(f.stemsA, r3SameStem)
			crashed := false
			if tc.phase == "request" {
				crashed = crashRun(tc.point, tc.nth, func() { f.recalcA(t) })
			} else {
				if w := f.recalcA(t); w.Code != http.StatusOK {
					t.Fatalf("recalculate = %d: %s", w.Code, w.Body.String())
				}
				cmds := f.poll(t)
				if len(cmds) != 1 {
					t.Fatalf("want one intent command, got %+v", cmds)
				}
				crashed = crashRun(tc.point, tc.nth, func() { f.verify(t, cmds[0].ID, true, "1") })
			}
			if !crashed {
				t.Fatalf("the crash point %s#%d was never reached", tc.point, tc.nth)
			}
			f.assertNeverNeither(t, stem, "after the crash")
			f.restart(t)
			f.assertNeverNeither(t, stem, "after the restart")
			// The deck's next polls finish whatever the crash left; recalc may need a re-request
			// when the crash came before the intent was durable.
			cmds := f.settle(t)
			if len(f.diskCommands(t)) == 0 {
				if _, err := os.Stat(stem); err != nil {
					t.Fatalf("no command and no file after recovery")
				}
				if w := f.recalcA(t); w.Code != http.StatusOK {
					t.Fatalf("re-request = %d: %s", w.Code, w.Body.String())
				}
				cmds = f.settle(t)
			}
			mustNotExist(t, stem)
			if len(cmds) != 1 || cmds[0].Phase != stemPhaseReady || cmds[0].UniversalID != "1" || cmds[0].Action != "recalculate" || cmds[0].TrackID != 1 || cmds[0].DatabaseUUID != r3UUIDA {
				t.Fatalf("want one ready recalculation (library A, track 1, universal 1), got %+v", cmds)
			}
			mustExist(t, filepath.Join(f.stemsB, r3SameStem))
		})
	}
}

func TestStemsQueueCrashPointsDelete(t *testing.T) {
	cases := []struct {
		point string
		nth   int
	}{
		{"write-before-rename", 1}, // the intent write
		{"staged", 1},
		{"before-unlink", 1},
		{"after-unlink", 1},
		{"write-before-rename", 2}, // the commit write
		{"after-commit", 1},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s#%d", tc.point, tc.nth), func(t *testing.T) {
			f := newR3Fixture(t)
			stem := filepath.Join(f.stemsA, r3SameStem)
			if !crashRun(tc.point, tc.nth, func() { f.deleteA(t) }) {
				t.Fatalf("the crash point %s#%d was never reached", tc.point, tc.nth)
			}
			f.assertNeverNeither(t, stem, "after the crash")
			f.restart(t)
			f.assertNeverNeither(t, stem, "after the restart")
			cmds := f.settle(t)
			if len(f.diskCommands(t)) == 0 {
				// The crash came before the intent was durable: the file is intact, so redo the delete.
				mustExist(t, stem)
				if w := f.deleteA(t); w.Code != http.StatusOK {
					t.Fatalf("redo = %d: %s", w.Code, w.Body.String())
				}
				cmds = f.settle(t)
			}
			mustNotExist(t, stem)
			if len(cmds) != 1 || cmds[0].Phase != stemPhaseReady || cmds[0].Action != "delete" {
				t.Fatalf("want one ready delete hint, got %+v", cmds)
			}
			mustExist(t, filepath.Join(f.stemsB, r3SameStem))
		})
	}
}

// P1.2: the cap counts every persisted item, refuses before any side effect and
// never truncates on load.
func TestStemsQueueCapacity(t *testing.T) {
	fill := func(t *testing.T, f *r3Fixture, n int) {
		t.Helper()
		f.s.stemsMgr.mu.Lock()
		f.s.stemsMgr.loaded = true
		for i := 0; i < n; i++ {
			f.s.stemsMgr.commands = append(f.s.stemsMgr.commands, stemsDeckCommand{
				ID: fmt.Sprintf("seed-%02d", i), Action: "recalculate", Phase: stemPhaseReady, Drive: "USB_Z", Filename: fmt.Sprintf("z%d.stems", i), QueuedAt: time.Now().Unix(),
			})
		}
		err := f.s.saveStemsCommandsLocked()
		f.s.stemsMgr.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Run("full_queue_refuses_delete_and_recalc_without_side_effects", func(t *testing.T) {
		f := newR3Fixture(t)
		fill(t, f, maxStemsCommands)
		for _, w := range []*httptest.ResponseRecorder{f.deleteA(t), f.recalcA(t)} {
			if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "max 64") {
				t.Fatalf("over-cap request = %d: %s, want 409 max 64", w.Code, w.Body.String())
			}
		}
		mustExist(t, filepath.Join(f.stemsA, r3SameStem))
		if got := len(f.diskCommands(t)); got != maxStemsCommands {
			t.Fatalf("queue changed: %d commands on disk", got)
		}
		f.restart(t)
		if got := len(f.poll(t)); got != maxStemsCommands {
			t.Fatalf("restart kept %d of %d", got, maxStemsCommands)
		}
	})
	t.Run("batch_is_reserved_atomically", func(t *testing.T) {
		f := newR3Fixture(t)
		fill(t, f, maxStemsCommands-1)
		body := fmt.Sprintf(`{"items":[{"drive":"USB_A","filename":%q},{"drive":"USB_B","filename":%q}]}`, r3SameStem, r3SameStem)
		w := f.do("DELETE", "/api/stems/files", body)
		if w.Code != http.StatusConflict {
			t.Fatalf("batch over the cap = %d: %s, want 409", w.Code, w.Body.String())
		}
		mustExist(t, filepath.Join(f.stemsA, r3SameStem))
		mustExist(t, filepath.Join(f.stemsB, r3SameStem))
		if got := len(f.diskCommands(t)); got != maxStemsCommands-1 {
			t.Fatalf("a partial batch was persisted: %d commands", got)
		}
	})
	t.Run("an_oversized_queue_on_disk_is_not_truncated", func(t *testing.T) {
		f := newR3Fixture(t)
		var seed []stemsDeckCommand
		for i := 0; i < maxStemsCommands+6; i++ {
			seed = append(seed, stemsDeckCommand{ID: fmt.Sprintf("old-%02d", i), Action: "recalculate", Phase: stemPhaseReady, QueuedAt: time.Now().Unix()})
		}
		b, _ := json.Marshal(seed)
		if err := os.WriteFile(filepath.Join(f.stateDir, stemsCommandsFile), b, 0o644); err != nil {
			t.Fatal(err)
		}
		f.restart(t)
		if got := len(f.poll(t)); got != maxStemsCommands+6 {
			t.Fatalf("load kept %d of %d", got, maxStemsCommands+6)
		}
		if w := f.deleteA(t); w.Code != http.StatusConflict {
			t.Fatalf("new work on an over-full queue = %d: %s, want 409", w.Code, w.Body.String())
		}
	})
}

func TestStemsQueueUnreadableStateIsNotAnEmptyQueue(t *testing.T) {
	f := newR3Fixture(t)
	qp := filepath.Join(f.stateDir, stemsCommandsFile)
	if err := os.WriteFile(qp, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.restart(t)
	for _, w := range []*httptest.ResponseRecorder{f.deleteA(t), f.recalcA(t)} {
		if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "unreadable") {
			t.Fatalf("request on an unreadable queue = %d: %s, want 500 unreadable", w.Code, w.Body.String())
		}
	}
	mustExist(t, filepath.Join(f.stemsA, r3SameStem))
	if b, _ := os.ReadFile(qp); string(b) != "{not json" {
		t.Fatalf("the unreadable queue file was overwritten: %q", b)
	}
	// Once the file is fixed the very next request works: the load is retried.
	if err := os.WriteFile(qp, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := f.recalcA(t); w.Code != http.StatusOK {
		t.Fatalf("after the fix = %d: %s", w.Code, w.Body.String())
	}
}

// P1.3 server side: an ACK is success only once it is on disk, and only for ready commands.
func TestStemsQueueAckIsDurableAndOnlyForReadyCommands(t *testing.T) {
	f := newR3Fixture(t)
	if w := f.deleteA(t); w.Code != http.StatusOK {
		t.Fatalf("delete = %d: %s", w.Code, w.Body.String())
	}
	cmds := f.poll(t)
	if len(cmds) != 1 || cmds[0].Phase != stemPhaseReady {
		t.Fatalf("want one ready hint: %+v", cmds)
	}
	ack := func() *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"ids": []string{cmds[0].ID}})
		return f.gateway("POST", "/v1/enginex/stems/commands/ack", string(b))
	}
	stemsWriteFail = func() error { return errors.New("disk full") }
	w := ack()
	stemsWriteFail = nil
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("ack with a failed write = %d: %s, want 500", w.Code, w.Body.String())
	}
	if got := f.poll(t); len(got) != 1 {
		t.Fatalf("a failed ACK write dropped the command: %+v", got)
	}
	f.restart(t)
	if got := f.poll(t); len(got) != 1 {
		t.Fatalf("restart after a failed ACK lost the command: %+v", got)
	}
	if w := ack(); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"acked":1`) {
		t.Fatalf("ack = %d: %s", w.Code, w.Body.String())
	}
	f.restart(t)
	if got := f.poll(t); len(got) != 0 {
		t.Fatalf("an acknowledged command came back after a restart: %+v", got)
	}
	// A recalculation that is still waiting for verification cannot be acknowledged.
	if w := f.do("POST", "/api/stems/recalculate", fmt.Sprintf(`{"drive":"USB_B","filename":%q}`, r3SameStem)); w.Code != http.StatusOK {
		t.Fatalf("recalc = %d: %s", w.Code, w.Body.String())
	}
	intent := f.poll(t)
	if len(intent) != 1 || intent[0].Phase != stemPhaseIntent {
		t.Fatalf("want one intent: %+v", intent)
	}
	b, _ := json.Marshal(map[string]any{"ids": []string{intent[0].ID}})
	if w := f.gateway("POST", "/v1/enginex/stems/commands/ack", string(b)); !strings.Contains(w.Body.String(), `"acked":0`) {
		t.Fatalf("an intent command was acknowledged: %s", w.Body.String())
	}
	if len(f.poll(t)) != 1 {
		t.Fatalf("the intent command vanished")
	}
}

func TestStemsQueueVerifyEndpoint(t *testing.T) {
	f := newR3Fixture(t)
	if w := f.recalcA(t); w.Code != http.StatusOK {
		t.Fatalf("recalc = %d: %s", w.Code, w.Body.String())
	}
	id := f.poll(t)[0].ID
	if w := f.verify(t, id, true, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("verify without a universalId = %d, want 400", w.Code)
	}
	if w := f.verify(t, "no-such", true, "1"); w.Code != http.StatusConflict {
		t.Fatalf("verify of an unknown id = %d, want 409", w.Code)
	}
	b, _ := json.Marshal(map[string]any{"id": id, "ok": true, "universalId": "1"})
	r := httptest.NewRequest("POST", "/v1/enginex/stems/commands/verify", strings.NewReader(string(b)))
	r.RemoteAddr = "127.0.0.1:41234"
	r.Header.Set("Origin", "http://evil.example")
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin verify = %d, want 403", w.Code)
	}
	mustExist(t, filepath.Join(f.stemsA, r3SameStem))
	// The deck could not map the track: the command is dropped and the original stays.
	if w := f.verify(t, id, false, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"dropped":true`) {
		t.Fatalf("failed mapping = %d: %s", w.Code, w.Body.String())
	}
	mustExist(t, filepath.Join(f.stemsA, r3SameStem))
	if got := f.diskCommands(t); len(got) != 0 {
		t.Fatalf("the dropped command persists: %+v", got)
	}
	// Verifying twice is refused.
	if w := f.verify(t, id, true, "1"); w.Code != http.StatusConflict {
		t.Fatalf("verify of a dropped command = %d, want 409", w.Code)
	}
}

func (f *r3Fixture) setLibraryUUID(t *testing.T, lib, uuid string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(lib, "Database2", "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE Information SET uuid=?`, uuid); err != nil {
		t.Fatal(err)
	}
}

// A swapped stick, an absent stick, a changed file and a playing deck all keep the
// original; the queue resumes when the situation clears.
func TestStemsQueueIdentityAndGuardsBeforeUnlink(t *testing.T) {
	stem := func(f *r3Fixture) string { return filepath.Join(f.stemsA, r3SameStem) }
	queueVerified := func(t *testing.T, f *r3Fixture) string {
		t.Helper()
		if w := f.recalcA(t); w.Code != http.StatusOK {
			t.Fatalf("recalc = %d: %s", w.Code, w.Body.String())
		}
		return f.poll(t)[0].ID
	}
	t.Run("swapped_stick_keeps_the_original_and_drops_the_command", func(t *testing.T) {
		f := newR3Fixture(t)
		id := queueVerified(t, f)
		f.setLibraryUUID(t, f.libA, "cccccccc-0000-0000-0000-00000000000c")
		if w := f.verify(t, id, true, "1"); w.Code != http.StatusOK {
			t.Fatalf("verify = %d: %s", w.Code, w.Body.String())
		}
		mustExist(t, stem(f))
		if got := f.diskCommands(t); len(got) != 0 {
			t.Fatalf("a command for another library persists: %+v", got)
		}
	})
	t.Run("absent_stick_keeps_the_original_and_resumes_when_it_returns", func(t *testing.T) {
		f := newR3Fixture(t)
		id := queueVerified(t, f)
		away := f.usbA + ".away"
		if err := os.Rename(f.usbA, away); err != nil {
			t.Fatal(err)
		}
		if w := f.verify(t, id, true, "1"); w.Code != http.StatusOK {
			t.Fatalf("verify = %d: %s", w.Code, w.Body.String())
		}
		mustExist(t, filepath.Join(away, "Engine Library", "Stems", r3SameStem))
		got := f.diskCommands(t)
		if len(got) != 1 || got[0].Phase != stemPhaseVerified {
			t.Fatalf("want one verified command waiting: %+v", got)
		}
		if len(f.poll(t)) != 0 {
			t.Fatalf("the deck was handed a command whose file still exists")
		}
		if err := os.Rename(away, f.usbA); err != nil {
			t.Fatal(err)
		}
		cmds := f.poll(t)
		mustNotExist(t, stem(f))
		if len(cmds) != 1 || cmds[0].Phase != stemPhaseReady {
			t.Fatalf("after the stick returned: %+v", cmds)
		}
	})
	t.Run("a_file_replaced_after_the_intent_is_kept", func(t *testing.T) {
		f := newR3Fixture(t)
		id := queueVerified(t, f)
		if err := os.WriteFile(stem(f), []byte("a newer render with different bytes"), 0o644); err != nil {
			t.Fatal(err)
		}
		if w := f.verify(t, id, true, "1"); w.Code != http.StatusOK {
			t.Fatalf("verify = %d: %s", w.Code, w.Body.String())
		}
		mustExist(t, stem(f))
		if got := f.diskCommands(t); len(got) != 0 {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("playing_deck_defers_the_unlink", func(t *testing.T) {
		f := newR3Fixture(t)
		id := queueVerified(t, f)
		f.s.shadow.mu.Lock()
		f.s.shadow.own = []deckState{{Deck: 1, Path: filepath.Join(f.usbA, "Music", "Same.mp3"), Title: "Same Song", Playing: true}}
		f.s.shadow.mu.Unlock()
		if w := f.verify(t, id, true, "1"); w.Code != http.StatusOK {
			t.Fatalf("verify = %d: %s", w.Code, w.Body.String())
		}
		mustExist(t, stem(f))
		if len(f.poll(t)) != 0 {
			t.Fatalf("a command was handed to the deck while its track plays")
		}
		f.s.shadow.mu.Lock()
		f.s.shadow.own = []deckState{}
		f.s.shadow.ownAt = time.Now()
		f.s.shadow.mu.Unlock()
		cmds := f.poll(t)
		mustNotExist(t, stem(f))
		if len(cmds) != 1 || cmds[0].Phase != stemPhaseReady {
			t.Fatalf("after the deck stopped: %+v", cmds)
		}
	})
	t.Run("a_second_command_for_the_same_stem_is_refused", func(t *testing.T) {
		f := newR3Fixture(t)
		queueVerified(t, f)
		w := f.recalcA(t)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "already queued") {
			t.Fatalf("duplicate = %d: %s, want 409 already queued", w.Code, w.Body.String())
		}
	})
}

// P1.6: with only the clock feed fresh a loaded deck's identity is unknown.
func TestStemsQueueClockOnlyFeedFailsClosedForLoadedDecks(t *testing.T) {
	f := newR3Fixture(t)
	setClock := func(decks []deckState) {
		f.s.shadow.mu.Lock()
		f.s.shadow.ownAt = time.Time{}
		f.s.shadow.own = nil
		f.s.shadow.clockAt = time.Now()
		f.s.shadow.clockDecks = decks
		f.s.shadow.mu.Unlock()
	}
	setClock([]deckState{{Deck: 1, Loaded: true}, {Deck: 3}})
	if w := f.deleteA(t); w.Code != http.StatusConflict {
		t.Fatalf("delete while a clock-feed deck has a track loaded = %d: %s, want 409", w.Code, w.Body.String())
	}
	setClock([]deckState{{Deck: 1}, {Deck: 2}, {Deck: 3, Loaded: true}})
	if w := f.deleteA(t); w.Code != http.StatusConflict {
		t.Fatalf("delete while deck 3 has a track loaded = %d: %s, want 409", w.Code, w.Body.String())
	}
	mustExist(t, filepath.Join(f.stemsA, r3SameStem))
	setClock([]deckState{{Deck: 1}, {Deck: 2}, {Deck: 3}, {Deck: 4}})
	if w := f.deleteA(t); w.Code != http.StatusOK {
		t.Fatalf("delete with four known-empty decks = %d: %s", w.Code, w.Body.String())
	}
}

func TestStemsQueueLoadDropsLegacyAndExpiredRecords(t *testing.T) {
	f := newR3Fixture(t)
	old := time.Now().Add(-8 * 24 * time.Hour).Unix()
	seed := []stemsDeckCommand{
		{ID: "legacy-staging", Action: "recalculate", Staging: true},
		{ID: "no-phase-recalc", Action: "recalculate", QueuedAt: old},
		{ID: "old-hint", Action: "delete", Phase: stemPhaseReady, QueuedAt: old},
		{ID: "fresh-hint", Action: "delete", Phase: stemPhaseReady, QueuedAt: time.Now().Unix()},
	}
	b, _ := json.Marshal(seed)
	if err := os.WriteFile(filepath.Join(f.stateDir, stemsCommandsFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	f.restart(t)
	got := f.poll(t)
	ids := map[string]bool{}
	for _, c := range got {
		ids[c.ID] = true
	}
	if len(got) != 2 || !ids["no-phase-recalc"] || !ids["fresh-hint"] {
		t.Fatalf("load kept %+v", got)
	}
}
