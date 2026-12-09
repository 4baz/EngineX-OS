package webui

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

func setupTestStemDrive(t *testing.T, mediaRoot, driveName, dbUUID string) (driveRoot, libRoot, stemsDir string, db *sql.DB) {
	t.Helper()
	driveRoot = filepath.Join(mediaRoot, driveName)
	libRoot = filepath.Join(driveRoot, "Engine Library")
	stemsDir = filepath.Join(libRoot, "Stems")
	dbDir := filepath.Join(libRoot, "Database2")
	if err := os.MkdirAll(stemsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdb := filepath.Join(dbDir, "m.db")
	var err error
	db, err = sql.Open("sqlite", mdb)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE Information (id INTEGER PRIMARY KEY, uuid TEXT);
		CREATE TABLE Track (
			id INTEGER PRIMARY KEY,
			path TEXT,
			filename TEXT,
			title TEXT,
			artist TEXT,
			album TEXT,
			originTrackId INTEGER,
			originDatabaseUuid TEXT
		);
	`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO Information(id, uuid) VALUES(1, ?)`, dbUUID); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return driveRoot, libRoot, stemsDir, db
}

func authedReq(method, path, body, token string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:41234"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func TestStemsManagerListFilterDeleteBulkAndRecalculate(t *testing.T) {
	prevOpen := stemOpenElsewhere
	stemOpenElsewhere = func(files ...string) int { return 0 }
	defer func() { stemOpenElsewhere = prevOpen }()

	mediaRoot := t.TempDir()
	stateDir := t.TempDir()
	uiDir := t.TempDir()
	const token = "stems-mgr-token"

	const usbUUID = "11111111-aaaa-bbbb-cccc-222222222222"
	_, libRoot, stemsDir, db := setupTestStemDrive(t, mediaRoot, "USB_DJ", usbUUID)
	if _, err := db.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES
		(1, '../Music/TrackOne.flac', 'TrackOne.flac', 'One More Time', 'Daft Punk', 'Discovery', 1, ?),
		(2, '../Music/TrackTwo.mp3', 'TrackTwo.mp3', 'Levels', 'Avicii', '', 2, ?),
		(3, '../Music/TrackThree.wav', 'TrackThree.wav', 'Strobe', 'deadmau5', '', 88, 'desktop-uuid-9999')
	`, usbUUID, usbUUID); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	now := time.Now().UTC().Truncate(time.Second)
	f1 := "1 " + usbUUID + ".stems"
	f2 := "2 " + usbUUID + ".stems"
	f3 := "88 desktop-uuid-9999.stems"
	writeAt := func(name, content string, mt time.Time) string {
		p := filepath.Join(stemsDir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p1 := writeAt(f1, "hpss-stem-bytes-111", now.Add(-120*time.Second))
	p2 := writeAt(f2, "htdemucs-stem-bytes-2222", now)
	p3 := writeAt(f3, "stock-desktop-stem-33333", now.Add(-24*time.Hour))

	// Write receipts matching f1 (hpss) and f2 (htdemucs); f3 stays stock/unknown.
	if err := stems.AppendRenderReceipt(stateDir, stems.RenderReceipt{
		Engine:      stems.EngineHPSS,
		Backend:     stems.EngineHPSS,
		Model:       "local-stft",
		Target:      "local",
		Host:        "deck",
		StartedAt:   now.Add(-125 * time.Second).Unix(),
		CompletedAt: now.Add(-120 * time.Second).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := stems.AppendRenderReceipt(stateDir, stems.RenderReceipt{
		Engine:      stems.EngineHTDemucs,
		Backend:     stems.EngineHTDemucs,
		Model:       "htdemucs",
		Target:      "lan",
		Host:        "macbook.local",
		StartedAt:   now.Add(-5 * time.Second).Unix(),
		CompletedAt: now.Unix(),
	}); err != nil {
		t.Fatal(err)
	}

	s := New(Config{AccessToken: token, MediaRoot: mediaRoot, StateDir: stateDir, UIDir: uiDir}, nil)
	defer s.Close()

	// Unauthenticated request rejected.
	w := httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("GET", "/api/stems/files", "", ""))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauth GET /api/stems/files = %d, want 401", w.Code)
	}

	// Authenticated list returns all 3 files with resolved titles, engines, and writes map file.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("GET", "/api/stems/files", "", token))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/stems/files = %d: %s", w.Code, w.Body.String())
	}
	var listResp struct {
		Files []stems.StemFileInfo `json:"files"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Files) != 3 {
		t.Fatalf("got %d files, want 3: %+v", len(listResp.Files), listResp.Files)
	}
	gotByName := map[string]stems.StemFileInfo{}
	for _, f := range listResp.Files {
		gotByName[f.Filename] = f
	}
	if gotByName[f1].Engine != stems.EngineHPSS || gotByName[f1].Title != "One More Time" {
		t.Fatalf("f1 mismatch: %+v", gotByName[f1])
	}
	if gotByName[f2].Engine != stems.EngineHTDemucs || gotByName[f2].Title != "Levels" {
		t.Fatalf("f2 mismatch: %+v", gotByName[f2])
	}
	if gotByName[f3].Engine != stems.EngineStock || gotByName[f3].Title != "Strobe" {
		t.Fatalf("f3 mismatch: %+v", gotByName[f3])
	}

	// Verify human-readable map written outside Stems/.
	mapBytes, err := os.ReadFile(filepath.Join(libRoot, stems.MapFilename))
	if err != nil {
		t.Fatalf("missing map file: %v", err)
	}
	if !strings.Contains(string(mapBytes), "Daft Punk - One More Time") || !strings.Contains(string(mapBytes), "deadmau5 - Strobe") {
		t.Fatalf("map missing expected tracks:\n%s", string(mapBytes))
	}

	// Filter by engine=hpss returns only f1.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("GET", "/api/stems/files?engine=hpss", "", token))
	var hpssResp struct {
		Files []stems.StemFileInfo `json:"files"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &hpssResp)
	if len(hpssResp.Files) != 1 || hpssResp.Files[0].Filename != f1 {
		t.Fatalf("engine=hpss filter got %+v", hpssResp.Files)
	}

	// Bulk delete by engine=hpss removes ONLY f1, leaves f2 and f3 intact, and refreshes map.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", `{"engine":"hpss"}`, token))
	if w.Code != http.StatusOK {
		t.Fatalf("bulk delete hpss = %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("expected %s deleted, stat err=%v", p1, err)
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("expected %s kept: %v", p2, err)
	}
	if _, err := os.Stat(p3); err != nil {
		t.Fatalf("expected %s kept: %v", p3, err)
	}
	mapAfterDel, _ := os.ReadFile(filepath.Join(libRoot, stems.MapFilename))
	if strings.Contains(string(mapAfterDel), f1) {
		t.Fatalf("deleted file %s still present in map:\n%s", f1, string(mapAfterDel))
	}

	// Set stemsTarget=lan, then POST /api/stems/recalculate on f3 (stock) deletes f3 and queues recalculate command.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/api/ui?stemsTarget=lan", "", token))
	if w.Code != http.StatusOK {
		t.Fatalf("set stemsTarget=lan failed: %d %s", w.Code, w.Body.String())
	}

	recalcBody, _ := json.Marshal(map[string]string{"drive": "USB_DJ", "filename": f3})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/api/stems/recalculate", string(recalcBody), token))
	if w.Code != http.StatusOK {
		t.Fatalf("recalculate = %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(p3); !os.IsNotExist(err) {
		t.Fatalf("recalculate did not remove old stem %s", p3)
	}

	// On-deck gateway fetches & acknowledges queued recalculate command.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("GET", "/v1/enginex/stems/commands", "", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /v1/enginex/stems/commands = %d: %s", w.Code, w.Body.String())
	}
	var cmdResp struct {
		Commands []stemsDeckCommand `json:"commands"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &cmdResp); err != nil {
		t.Fatal(err)
	}
	var recalcCmd *stemsDeckCommand
	for i := range cmdResp.Commands {
		if cmdResp.Commands[i].Action == "recalculate" && cmdResp.Commands[i].Filename == f3 {
			recalcCmd = &cmdResp.Commands[i]
		}
	}
	if recalcCmd == nil || recalcCmd.TargetEngine != "lan" || recalcCmd.OriginTrackID != 88 {
		t.Fatalf("missing/invalid recalculate command: %+v", cmdResp.Commands)
	}
	ackBody, _ := json.Marshal(map[string]string{"id": recalcCmd.ID})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/v1/enginex/stems/commands/ack", string(ackBody), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("ack failed: %d %s", w.Code, w.Body.String())
	}
}

func TestStemsManagerPathTraversalAndInUseGuards(t *testing.T) {
	prevOpen := stemOpenElsewhere
	defer func() { stemOpenElsewhere = prevOpen }()

	mediaRoot := t.TempDir()
	stateDir := t.TempDir()
	uiDir := t.TempDir()
	const token = "guard-token"

	const usbUUID = "33333333-4444-5555-6666-777777777777"
	driveRoot, libRoot, stemsDir, db := setupTestStemDrive(t, mediaRoot, "USB_SAFE", usbUUID)
	if _, err := db.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES
		(10, '../Music/LiveSet.flac', 'LiveSet.flac', 'Live Anthem', 'DJ Safe', '', 10, ?),
		(11, '../Music/IdleTrack.flac', 'IdleTrack.flac', 'Idle Track', 'DJ Safe', '', 11, ?)
	`, usbUUID, usbUUID); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	liveStem := "10 " + usbUUID + ".stems"
	idleStem := "11 " + usbUUID + ".stems"
	livePath := filepath.Join(stemsDir, liveStem)
	idlePath := filepath.Join(stemsDir, idleStem)
	outsideFile := filepath.Join(driveRoot, "secret.stems")
	symlinkStem := filepath.Join(stemsDir, "99 symlink.stems")

	for _, p := range []string{livePath, idlePath, outsideFile} {
		if err := os.WriteFile(p, []byte("stem-data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outsideFile, symlinkStem); err != nil {
		t.Fatal(err)
	}

	s := New(Config{AccessToken: token, MediaRoot: mediaRoot, StateDir: stateDir, UIDir: uiDir}, nil)
	defer s.Close()

	// 1. Path traversal, non-.stems, and symlink escape MUST be rejected.
	badBodies := []string{
		`{"drive":"USB_SAFE","filename":"../../secret.stems"}`,
		`{"drive":"USB_SAFE","filename":"../Database2/m.db"}`,
		`{"drive":"USB_SAFE","filename":"99 symlink.stems"}`,
		`{"drive":"../etc","filename":"10 ` + usbUUID + `.stems"}`,
		`{"drive":"USB_SAFE","filename":"10 ` + usbUUID + `.stems_temp"}`,
		`{}`,
	}
	for _, body := range badBodies {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", body, token))
		if w.Code != http.StatusBadRequest && w.Code != http.StatusNotFound {
			t.Fatalf("DELETE %s = %d (want 400/404): %s", body, w.Code, w.Body.String())
		}
	}
	if _, err := os.Stat(outsideFile); err != nil {
		t.Fatalf("outside file damaged by traversal attempt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(libRoot, "Database2", "m.db")); err != nil {
		t.Fatalf("m.db damaged by traversal attempt: %v", err)
	}

	// 2. Open FD safety guard: Engine holds livePath open -> single delete & recalculate MUST return 409!
	stemOpenElsewhere = func(files ...string) int {
		for _, f := range files {
			if f == livePath {
				return 4242
			}
		}
		return 0
	}
	delLive, _ := json.Marshal(map[string]string{"drive": "USB_SAFE", "filename": liveStem})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", string(delLive), token))
	if w.Code != http.StatusConflict {
		t.Fatalf("DELETE open stem = %d, want 409: %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/api/stems/recalculate", string(delLive), token))
	if w.Code != http.StatusConflict {
		t.Fatalf("POST recalculate open stem = %d, want 409: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(livePath); err != nil {
		t.Fatalf("open stem was deleted despite 409 guard: %v", err)
	}

	// 3. Active playing deck guard (even when FD mock returns 0): playing track refused with 409!
	stemOpenElsewhere = func(files ...string) int { return 0 }
	s.shadow.mu.Lock()
	s.shadow.ownAt = time.Now()
	s.shadow.own = []deckState{{
		Deck:    1,
		Path:    filepath.Join(driveRoot, "Music", "LiveSet.flac"),
		Title:   "Live Anthem",
		Artist:  "DJ Safe",
		Playing: true,
	}}
	s.shadow.mu.Unlock()

	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", string(delLive), token))
	if w.Code != http.StatusConflict {
		t.Fatalf("DELETE playing track stem = %d, want 409: %s", w.Code, w.Body.String())
	}

	// Bulk delete across drive skips playing liveStem and deletes only idleStem.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", `{"drive":"USB_SAFE"}`, token))
	if w.Code != http.StatusOK {
		t.Fatalf("bulk delete drive = %d: %s", w.Code, w.Body.String())
	}
	var bulkResp struct {
		Deleted      []stemsDeletedItem `json:"deleted"`
		SkippedInUse []stemsSkippedItem `json:"skippedInUse"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &bulkResp); err != nil {
		t.Fatal(err)
	}
	if len(bulkResp.Deleted) != 1 || bulkResp.Deleted[0].Filename != idleStem {
		t.Fatalf("bulk deleted = %+v, want only %s", bulkResp.Deleted, idleStem)
	}
	if len(bulkResp.SkippedInUse) != 1 || bulkResp.SkippedInUse[0].Filename != liveStem {
		t.Fatalf("bulk skippedInUse = %+v, want only %s", bulkResp.SkippedInUse, liveStem)
	}
	if _, err := os.Stat(livePath); err != nil {
		t.Fatalf("playing stem deleted during bulk op: %v", err)
	}
}

func TestStemsGatewayInfoRenderEventsAndClickActionSetting(t *testing.T) {
	prevOpen := stemOpenElsewhere
	stemOpenElsewhere = func(files ...string) int { return 0 }
	defer func() { stemOpenElsewhere = prevOpen }()

	mediaRoot := t.TempDir()
	stateDir := t.TempDir()
	uiDir := t.TempDir()
	const token = "gw-token"
	const usbUUID = "55555555-6666-7777-8888-999999999999"

	_, libRoot, stemsDir, db := setupTestStemDrive(t, mediaRoot, "USB_GW", usbUUID)
	if _, err := db.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(7, '../Music/Test.mp3', 'Test.mp3', 'Test Track', 'Test Artist', '', 7, ?)`, usbUUID); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	stemName := "7 " + usbUUID + ".stems"
	if err := os.WriteFile(filepath.Join(stemsDir, stemName), []byte("official-engine-stem"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New(Config{AccessToken: token, MediaRoot: mediaRoot, StateDir: stateDir, UIDir: uiDir}, nil)
	defer s.Close()

	// 1. Non-loopback client cannot hit /v1/enginex/stems/info.
	rRemote := httptest.NewRequest("GET", "/v1/enginex/stems/info?trackId=7", nil)
	rRemote.RemoteAddr = "192.0.2.50:5555"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, rRemote)
	if w.Code != http.StatusForbidden {
		t.Fatalf("remote /v1/enginex/stems/info = %d, want 403", w.Code)
	}

	// 2. Render-event enqueue + complete with target=official stamps Engine (Official).
	ident := filepath.Join(libRoot, "7 "+usbUUID)
	ev1, _ := json.Marshal(stemsRenderEventRequest{Event: "enqueue", Identifier: ident, Target: "official"})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/v1/enginex/stems/render-event", string(ev1), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("enqueue event = %d: %s", w.Code, w.Body.String())
	}
	ev2, _ := json.Marshal(stemsRenderEventRequest{Event: "complete", Identifier: ident, Target: "official"})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/v1/enginex/stems/render-event", string(ev2), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("complete event = %d: %s", w.Code, w.Body.String())
	}

	// 3. /v1/enginex/stems/info reports Engine (Official) provenance cleanly.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("GET", "/v1/enginex/stems/info?originTrackId=7&dbUuid="+usbUUID, "", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("info = %d: %s", w.Code, w.Body.String())
	}
	var infoResp struct {
		Found            bool               `json:"found"`
		File             stems.StemFileInfo `json:"file"`
		StemsClickAction string             `json:"stemsClickAction"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &infoResp); err != nil {
		t.Fatal(err)
	}
	if !infoResp.Found || infoResp.File.Engine != stems.EngineOfficial || infoResp.StemsClickAction != "ask" {
		t.Fatalf("unexpected info response: %+v", infoResp)
	}

	// 4. stemsClickAction setting validates & persists to settings.conf.
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/api/ui?stemsClickAction=bogus", "", token))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bogus stemsClickAction = %d, want 400", w.Code)
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/api/ui?stemsClickAction=recalculate", "", token))
	if w.Code != http.StatusOK {
		t.Fatalf("valid stemsClickAction = %d: %s", w.Code, w.Body.String())
	}
	confBytes, err := os.ReadFile(filepath.Join(uiDir, "settings.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(confBytes, []byte("stems_click_action=recalculate\n")) {
		t.Fatalf("settings.conf missing stems_click_action=recalculate:\n%s", string(confBytes))
	}
}

func TestIndexHTMLIncludesStemsManagerUIAndClickAction(t *testing.T) {
	b, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for _, want := range []string{
		`id="stemsManagerCard"`,
		`id="stemsClickAction"`,
		`id="stemsDriveFilter"`,
		`id="stemsEngineFilter"`,
		`id="stemsRows"`,
		`stems/files`,
		`stems/recalculate`,
		`stemsClickAction:[`,
		`stemsMgrTitle:[`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("pkg/webui/index.html missing %q", want)
		}
	}
}
