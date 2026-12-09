package webui

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Round-3 regression tests that use only HTTP routes and shadow state, so they
// also compile against the round-2 tip and show the fail-before behavior there.

const (
	r3Token      = "R3-TOKEN"
	r3UUIDA      = "aaaaaaaa-0000-0000-0000-00000000000a"
	r3UUIDB      = "bbbbbbbb-0000-0000-0000-00000000000b"
	r3OriginUUID = "0a0a0a0a-1111-2222-3333-444444444444"
	r3SameStem   = "1 " + r3OriginUUID + ".stems"
	r3OrphanStem = "99 " + r3OriginUUID + ".stems"
)

// seedIdleShadow makes the shadow report a fresh own-deck feed with no deck
// loaded: the observed, idle state in which destructive operations are allowed.
func seedIdleShadow(s *Server) {
	s.shadow.mu.Lock()
	s.shadow.ownAt = time.Now()
	s.shadow.own = []deckState{}
	s.shadow.mu.Unlock()
}

type r3Fixture struct {
	mediaRoot, stateDir, uiDir string
	usbA, usbB                 string
	libA, libB                 string
	stemsA, stemsB             string
	s                          *Server
}

func (f *r3Fixture) newServer(t *testing.T) *Server {
	t.Helper()
	s := New(Config{AccessToken: r3Token, MediaRoot: f.mediaRoot, StateDir: f.stateDir, UIDir: f.uiDir}, nil)
	t.Cleanup(func() { s.Close() })
	return s
}

// newR3Fixture builds two USB sticks that are copies of one origin library: the
// same origin track (1, r3OriginUUID), the same relative track path and stem file
// name, but different library UUIDs and different local track ids (1 and 7).
// Stick A also holds a stem with no track row (#99).
func newR3Fixture(t *testing.T) *r3Fixture {
	t.Helper()
	prev := stemOpenElsewhere
	stemOpenElsewhere = func(...string) int { return 0 }
	t.Cleanup(func() { stemOpenElsewhere = prev })
	f := &r3Fixture{mediaRoot: t.TempDir(), stateDir: t.TempDir(), uiDir: t.TempDir()}
	var dbA, dbB *sql.DB
	f.usbA, f.libA, f.stemsA, dbA = setupTestStemDrive(t, f.mediaRoot, "USB_A", r3UUIDA)
	f.usbB, f.libB, f.stemsB, dbB = setupTestStemDrive(t, f.mediaRoot, "USB_B", r3UUIDB)
	const ins = `INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(?, '../Music/Same.mp3', 'Same.mp3', 'Same Song', 'Same Artist', '', 1, ?)`
	if _, err := dbA.Exec(ins, 1, r3OriginUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := dbB.Exec(ins, 7, r3OriginUUID); err != nil {
		t.Fatal(err)
	}
	_ = dbA.Close()
	_ = dbB.Close()
	for name, dir := range map[string]string{"A": f.stemsA, "B": f.stemsB} {
		if err := os.WriteFile(filepath.Join(dir, r3SameStem), []byte("stem-"+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.stemsA, r3OrphanStem), []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.s = f.newServer(t)
	seedIdleShadow(f.s)
	return f
}

func (f *r3Fixture) do(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, authedReq(method, path, body, r3Token))
	return w
}

func (f *r3Fixture) gateway(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, authedReq(method, path, body, ""))
	return w
}

func mustExist(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("%s must still exist: %v", p, err)
	}
}

func mustNotExist(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("%s must be gone (stat err=%v)", p, err)
	}
}

// P1.5: copies of the same origin track on two sticks.
func TestStemsR3SameOriginCopiesOnTwoDrives(t *testing.T) {
	t.Run("deck_delete_by_path_picks_the_stick_the_path_names", func(t *testing.T) {
		f := newR3Fixture(t)
		body := fmt.Sprintf(`{"originTrackId":1,"originDatabaseUuid":%q,"path":%q}`, r3OriginUUID, filepath.Join(f.usbB, "Music", "Same.mp3"))
		w := f.gateway("POST", "/v1/enginex/stems/delete", body)
		if w.Code != http.StatusOK {
			t.Fatalf("deck delete = %d: %s", w.Code, w.Body.String())
		}
		mustExist(t, filepath.Join(f.stemsA, r3SameStem))
		mustNotExist(t, filepath.Join(f.stemsB, r3SameStem))
	})
	t.Run("deck_delete_with_only_the_shared_origin_pair_is_refused_as_ambiguous", func(t *testing.T) {
		f := newR3Fixture(t)
		body := fmt.Sprintf(`{"originTrackId":1,"originDatabaseUuid":%q}`, r3OriginUUID)
		w := f.gateway("POST", "/v1/enginex/stems/delete", body)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "ambiguous") {
			t.Fatalf("ambiguous deck delete = %d: %s, want 409 ambiguous", w.Code, w.Body.String())
		}
		mustExist(t, filepath.Join(f.stemsA, r3SameStem))
		mustExist(t, filepath.Join(f.stemsB, r3SameStem))
	})
	t.Run("conflicting_path_and_ids_delete_nothing", func(t *testing.T) {
		f := newR3Fixture(t)
		// Local track 7 of library B, but a path on stick A: the evidence disagrees.
		body := fmt.Sprintf(`{"trackId":7,"originDatabaseUuid":%q,"path":%q}`, r3UUIDB, filepath.Join(f.usbA, "Music", "Same.mp3"))
		w := f.gateway("POST", "/v1/enginex/stems/delete", body)
		if w.Code == http.StatusOK && strings.Contains(w.Body.String(), `"deleted":[{`) {
			t.Fatalf("conflicting evidence deleted something: %s", w.Body.String())
		}
		mustExist(t, filepath.Join(f.stemsA, r3SameStem))
		mustExist(t, filepath.Join(f.stemsB, r3SameStem))
	})
	t.Run("console_delete_is_bound_to_the_library_it_listed", func(t *testing.T) {
		f := newR3Fixture(t)
		// The console listed stick A's file (library A), but stick B is now mounted
		// under the name USB_A... modeled by asking for B's drive with A's UUID.
		body := fmt.Sprintf(`{"drive":"USB_B","filename":%q,"libraryUuid":%q}`, r3SameStem, r3UUIDA)
		w := f.do("DELETE", "/api/stems/files", body)
		if w.Code != http.StatusConflict {
			t.Fatalf("libraryUuid mismatch = %d: %s, want 409", w.Code, w.Body.String())
		}
		mustExist(t, filepath.Join(f.stemsB, r3SameStem))
		body = fmt.Sprintf(`{"drive":"USB_B","filename":%q,"libraryUuid":%q,"sizeBytes":999}`, r3SameStem, r3UUIDB)
		w = f.do("DELETE", "/api/stems/files", body)
		if w.Code != http.StatusConflict {
			t.Fatalf("stale size = %d: %s, want 409", w.Code, w.Body.String())
		}
		mustExist(t, filepath.Join(f.stemsB, r3SameStem))
		body = fmt.Sprintf(`{"drive":"USB_B","filename":%q,"libraryUuid":%q}`, r3SameStem, r3UUIDB)
		w = f.do("DELETE", "/api/stems/files", body)
		if w.Code != http.StatusOK {
			t.Fatalf("matching identity = %d: %s", w.Code, w.Body.String())
		}
		mustNotExist(t, filepath.Join(f.stemsB, r3SameStem))
		mustExist(t, filepath.Join(f.stemsA, r3SameStem))
	})
}

// P1.4: a recalculation needs one renderable track, before anything is deleted.
func TestStemsR3RecalcRefusesUnresolvedStem(t *testing.T) {
	f := newR3Fixture(t)
	w := f.do("POST", "/api/stems/recalculate", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, r3OrphanStem))
	if w.Code == http.StatusOK {
		t.Fatalf("recalculate of an unresolved stem = 200: %s", w.Body.String())
	}
	mustExist(t, filepath.Join(f.stemsA, r3OrphanStem))
	if got := f.s.listStemsCommands(); len(got) != 0 {
		t.Fatalf("an unresolved stem queued a command: %+v", got)
	}
	// In a bulk request it is skipped with a clear code while the resolvable stem is queued.
	body := fmt.Sprintf(`{"items":[{"drive":"USB_A","filename":%q},{"drive":"USB_A","filename":%q}]}`, r3OrphanStem, r3SameStem)
	w = f.do("POST", "/api/stems/recalculate", body)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":"unresolved"`) {
		t.Fatalf("bulk recalculate = %d: %s, want 200 with an unresolved skip", w.Code, w.Body.String())
	}
	mustExist(t, filepath.Join(f.stemsA, r3OrphanStem))
	var resp struct {
		Commands []stemsDeckCommand `json:"commands"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if len(resp.Commands) != 1 || resp.Commands[0].Filename != r3SameStem || resp.Commands[0].DatabaseUUID != r3UUIDA || resp.Commands[0].TrackID != 1 {
		t.Fatalf("expected one command for (library A, local track 1): %+v", resp.Commands)
	}
}

// P1.6: a shadow that never heard from the deck is the same unknown as no shadow.
func TestStemsR3NeverObservedShadowFailsClosed(t *testing.T) {
	f := newR3Fixture(t)
	f.s.shadow.mu.Lock()
	f.s.shadow.ownAt = time.Time{}
	f.s.shadow.own = nil
	f.s.shadow.clockAt = time.Time{}
	f.s.shadow.clockDecks = nil
	f.s.shadow.mu.Unlock()
	w := f.do("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, r3SameStem))
	if w.Code != http.StatusConflict {
		t.Fatalf("delete with a never-observed shadow = %d: %s, want 409", w.Code, w.Body.String())
	}
	mustExist(t, filepath.Join(f.stemsA, r3SameStem))
	w = f.do("POST", "/api/stems/recalculate", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, r3SameStem))
	if w.Code != http.StatusConflict {
		t.Fatalf("recalculate with a never-observed shadow = %d: %s, want 409", w.Code, w.Body.String())
	}
	mustExist(t, filepath.Join(f.stemsA, r3SameStem))
}
