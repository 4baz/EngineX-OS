package webui

import (
	"bytes"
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

	"github.com/Cd1s/EngineX-OS/internal/stems"
	"github.com/Cd1s/EngineX-OS/pkg/providers"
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
	seedIdleShadow(s)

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
	s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", `{"all":true,"engine":"hpss"}`, token))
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
	// Write-ahead: the old stem stays until the deck verifies its track mapping.
	if _, err := os.Stat(p3); err != nil {
		t.Fatalf("recalculate removed %s before the deck verified the mapping: %v", p3, err)
	}
	var pre struct {
		Commands []stemsDeckCommand `json:"commands"`
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("GET", "/v1/enginex/stems/commands", "", ""))
	_ = json.Unmarshal(w.Body.Bytes(), &pre)
	var intents []stemsDeckCommand
	for _, c := range pre.Commands {
		if c.Action == "recalculate" {
			intents = append(intents, c)
		}
	}
	if len(intents) != 1 || intents[0].Phase != stemPhaseIntent || intents[0].TrackID != 3 || intents[0].DatabaseUUID != usbUUID {
		t.Fatalf("expected one intent command for local track 3 in library %s: %+v", usbUUID, pre.Commands)
	}
	vb, _ := json.Marshal(map[string]any{"id": intents[0].ID, "ok": true, "universalId": "3"})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, authedReq("POST", "/v1/enginex/stems/commands/verify", string(vb), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("verify = %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(p3); !os.IsNotExist(err) {
		t.Fatalf("verified recalculate did not remove old stem %s", p3)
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
	seedIdleShadow(s)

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
	s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", `{"all":true,"drive":"USB_SAFE"}`, token))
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
	seedIdleShadow(s)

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
		`stemsMgrConfirmStockWarn:[`,
		`ensureStemsLoaded`,
		`reportStemMutation`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("pkg/webui/index.html missing %q", want)
		}
	}
	if strings.Contains(html, `await showStemsFiles().catch(()=>{});await showXruns()`) {
		t.Errorf("pkg/webui/index.html must lazy-load showStemsFiles instead of blocking initial boot")
	}
	if strings.Contains(html, `const body={engine};if(drive)body.drive=drive;`) {
		t.Errorf("deleteFilteredEngineStems must send explicit items matching filteredStems(), not bare {engine}")
	}
}

func TestStemsManagerR2CapacityPersistenceCSFRGuardsAndMatching(t *testing.T) {
	origOpen := stemOpenElsewhere
	defer func() { stemOpenElsewhere = origOpen }()
	stemOpenElsewhere = func(...string) int { return 0 }

	mediaRoot := t.TempDir()
	dataRoot := t.TempDir()
	stateDir := t.TempDir()
	uiDir := t.TempDir()
	const token = "TEST-STEMS-R2"

	// Setup USB_A and USB_B with identical relative TrackPath for P2-7 test.
	const uuidA = "1111aaaa-2222-3333-4444-555566667777"
	const uuidB = "9999aaaa-2222-3333-4444-555566667777"
	usbA, libA, stemsA, dbA := setupTestStemDrive(t, mediaRoot, "USB_A", uuidA)
	_, _ = dbA.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES
		(1, '../Music/Same.mp3', 'Same.mp3', 'Shared Title', 'Shared Artist', 'Alb', 1, ?),
		(2, '../Music/Two.mp3', 'Two.mp3', 'Second Song', 'Second Artist', 'Alb', 2, ?)`, uuidA, uuidA)
	// Every bulk stem except #50 (kept unresolved for the fail-closed test) has a
	// track row, so 65 of them are renderable and exceed the queue cap.
	for i := 3; i <= 66; i++ {
		if i == 50 {
			continue
		}
		_, _ = dbA.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(?, ?, ?, ?, 'Bulk', '', ?, ?)`,
			i, fmt.Sprintf("../Music/Bulk%d.mp3", i), fmt.Sprintf("Bulk%d.mp3", i), fmt.Sprintf("Bulk %d", i), i, uuidA)
	}
	_ = dbA.Close()

	// Create 66 stem files on USB_A for the P1-1 capacity overflow test.
	bulkItems := make([]stemsFileTarget, 0, 66)
	for i := 1; i <= 66; i++ {
		fn := fmt.Sprintf("%d %s.stems", i, uuidA)
		_ = os.WriteFile(filepath.Join(stemsA, fn), []byte("stem-bytes"), 0o644)
		bulkItems = append(bulkItems, stemsFileTarget{Drive: "USB_A", Filename: fn})
	}
	usbB, libB, stemsB, dbB := setupTestStemDrive(t, mediaRoot, "USB_B", uuidB)
	_, _ = dbB.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES
		(1, '../Music/Same.mp3', 'Same.mp3', 'Shared Title', 'Shared Artist', 'Alb', 1, ?)`, uuidB)
	_ = dbB.Close()
	fB := "1 " + uuidB + ".stems"
	_ = os.WriteFile(filepath.Join(stemsB, fB), []byte("stem-b"), 0o644)

	// Setup symlinked Stems/ drive USB_SYM (P2-1).
	symLib := filepath.Join(mediaRoot, "USB_SYM", "Engine Library")
	outsideDir := t.TempDir()
	_ = os.MkdirAll(symLib, 0o755)
	symFile := "1 " + uuidA + ".stems"
	_ = os.WriteFile(filepath.Join(outsideDir, symFile), []byte("do-not-delete"), 0o644)
	if err := os.Symlink(outsideDir, filepath.Join(symLib, "Stems")); err != nil {
		t.Fatal(err)
	}

	// Setup Internal streaming library + streaming-stems.json (P2-6).
	intLib := filepath.Join(dataRoot, "AppDataUser", "AIR Music Technology", "Engine", "Engine Library")
	intStems := filepath.Join(intLib, "Stems")
	_ = os.MkdirAll(intStems, 0o755)
	streamAudio := filepath.Join(dataRoot, "enginex", "stems", "stream-track.flac")
	_ = os.MkdirAll(filepath.Dir(streamAudio), 0o755)
	_ = os.WriteFile(streamAudio, []byte("audio"), 0o644)
	const uuidInt = "7777aaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	fInt := "10 " + uuidInt + ".stems"
	_ = os.WriteFile(filepath.Join(intStems, fInt), []byte("stream-stem"), 0o644)
	intDBDir := filepath.Join(intLib, "Database2")
	_ = os.MkdirAll(intDBDir, 0o755)
	intDB, err := sql.Open("sqlite", filepath.Join(intDBDir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = intDB.Exec(`
		CREATE TABLE Information (id INTEGER PRIMARY KEY, uuid TEXT);
		CREATE TABLE Track (id INTEGER PRIMARY KEY, path TEXT, filename TEXT, title TEXT, artist TEXT, album TEXT, originTrackId INTEGER, originDatabaseUuid TEXT);
	`)
	_, _ = intDB.Exec(`INSERT INTO Information(id, uuid) VALUES(1, ?)`, uuidInt)
	_, _ = intDB.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(10, '../../../../enginex/stems/stream-track.flac', 'stream-track.flac', '', '', '', 10, ?)`, uuidInt)
	_ = intDB.Close()

	s := New(Config{
		AccessToken: token,
		MediaRoot:   mediaRoot,
		DataRoot:    dataRoot,
		StateDir:    stateDir,
		UIDir:       uiDir,
	}, nil)
	defer s.Close()
	seedIdleShadow(s)

	// Seed streaming-stems.json for P2-6 fallback + cleanup test.
	s.stemsMu.Lock()
	_ = saveState(s.stemsFile(), map[string][]stemmedTrack{
		"deezer": {{Path: streamAudio, Track: providers.Track{ID: "dz-1", Title: "Stream Hit", Artist: "Stream Artist"}}},
	})
	s.stemsMu.Unlock()

	var w *httptest.ResponseRecorder
	f1A := "1 " + uuidA + ".stems"
	f2A := "2 " + uuidA + ".stems"
	f3A := "3 " + uuidA + ".stems"
	gw := newTidalGateway(s)
	// restore re-creates the fixture stems so each subtest is independent of
	// what an earlier (possibly failing) subtest deleted.
	restore := func() {
		for _, n := range []int{1, 2, 3, 4, 50} {
			fn := fmt.Sprintf("%d %s.stems", n, uuidA)
			if _, err := os.Lstat(filepath.Join(stemsA, fn)); err != nil {
				_ = os.WriteFile(filepath.Join(stemsA, fn), []byte("stem-bytes"), 0o644)
			}
		}
	}
	t.Run("P2.6_internal_fallback_and_streaming_cleanup", func(t *testing.T) {
		// --- P2-6: Internal library TrackPath normalized to abs path, FallbackTrackMeta populates title/artist ---
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("GET", "/api/stems/files?drive="+internalDriveName, "", token))
		if w.Code != http.StatusOK {
			t.Fatalf("GET Internal stems = %d: %s", w.Code, w.Body.String())
		}
		var intList struct{ Files []stems.StemFileInfo }
		_ = json.Unmarshal(w.Body.Bytes(), &intList)
		if len(intList.Files) != 1 || intList.Files[0].Title != "Stream Hit" || intList.Files[0].TrackPath != filepath.ToSlash(streamAudio) {
			t.Fatalf("P2-6 internal fallback/path normalization failed: %+v", intList.Files)
		}
		// Deleting internal stem must remove entry from streaming-stems.json!
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":%q,"filename":%q}`, internalDriveName, fInt), token))
		if w.Code != http.StatusOK {
			t.Fatalf("DELETE internal stem = %d: %s", w.Code, w.Body.String())
		}
		s.stemsMu.Lock()
		remainingStemmed := s.loadStemmed()
		s.stemsMu.Unlock()
		if len(remainingStemmed["deezer"]) != 0 {
			t.Fatalf("P2-6 expected streaming-stems.json entry removed, got %+v", remainingStemmed["deezer"])
		}
		// Ack the delete command so command queue starts clean for P1-1.
		for _, c := range s.listStemsCommands() {
			s.ackStemsCommands([]string{c.ID})
		}
	})

	t.Run("P1.1_over_cap_recalc_deletes_nothing", func(t *testing.T) {
		// --- P1-1: Bulk recalculate > 64 MUST fail BEFORE deleting ANY file ---
		req65, _ := json.Marshal(map[string]any{"items": bulkItems})
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("POST", "/api/stems/recalculate", string(req65), token))
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "max 64 queued recalculations") {
			t.Fatalf("P1-1 overflow recalc = %d %s, want 409 max 64", w.Code, w.Body.String())
		}
		for _, it := range bulkItems {
			if _, err := os.Stat(filepath.Join(stemsA, it.Filename)); err != nil {
				t.Fatalf("P1-1 file %s was deleted despite capacity overflow: %v", it.Filename, err)
			}
		}
	})

	t.Run("P1.1_P2.5_commands_persist_with_database_uuid", func(t *testing.T) {
		restore()
		// --- P1-1 + P2-5: Recalculate persists commands in StateDir with databaseUuid across restart ---
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("POST", "/api/stems/recalculate", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, f1A), token))
		if w.Code != http.StatusOK {
			t.Fatalf("single recalc = %d: %s", w.Code, w.Body.String())
		}
		// Restart a fresh Server pointing at the same StateDir -> persisted command MUST reload!
		s2 := New(Config{AccessToken: token, MediaRoot: mediaRoot, DataRoot: dataRoot, StateDir: stateDir, UIDir: uiDir}, nil)
		defer s2.Close()
		cmds := s2.listStemsCommands()
		if len(cmds) != 1 || cmds[0].Action != "recalculate" || cmds[0].DatabaseUUID != uuidA {
			t.Fatalf("P1-1/P2-5 persisted command mismatch after restart: %+v", cmds)
		}
		// The recalculation still waits for the deck to verify it: drop the intent so
		// later subtests start with a clean queue (the original stem was never touched).
		if dropped, err := s.verifyStemsCommand(cmds[0].ID, false, ""); err != nil || !dropped {
			t.Fatalf("drop intent: dropped=%v err=%v", dropped, err)
		}
	})

	t.Run("P1.1_persist_failure_keeps_file", func(t *testing.T) {
		restore()
		// --- P1-1: Persistence failure must NOT delete .stems file ---
		// Create a file where StateDir expects a directory to force atomic persistence failure.
		badState := filepath.Join(t.TempDir(), "not-a-dir")
		_ = os.WriteFile(badState, []byte("blocker"), 0o644)
		sBad := New(Config{AccessToken: token, MediaRoot: mediaRoot, StateDir: badState, UIDir: uiDir}, nil)
		defer sBad.Close()
		w = httptest.NewRecorder()
		sBad.ServeHTTP(w, authedReq("POST", "/api/stems/recalculate", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, f2A), token))
		if w.Code == http.StatusOK {
			t.Fatalf("P1-1 expected failure when StateDir persistence fails, got 200: %s", w.Body.String())
		}
		if _, err := os.Stat(filepath.Join(stemsA, f2A)); err != nil {
			t.Fatalf("P1-1 file %s was deleted despite persistence error: %v", f2A, err)
		}
	})

	t.Run("P3_destructive_selectors_need_explicit_body", func(t *testing.T) {
		// --- P1-2: Reject bare query-string DELETE and bulk engine delete without all:true ---
		for _, tc := range []struct {
			url  string
			body string
		}{
			{"/api/stems/files?drive=USB_A", ""},
			{"/api/stems/files?drive=USB_A&engine=stock", ""},
			{"/api/stems/files", `{"engine":"stock"}`},
			{"/api/stems/files", `{"drive":"USB_A"}`},
		} {
			w = httptest.NewRecorder()
			s.ServeHTTP(w, authedReq("DELETE", tc.url, tc.body, token))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("P1-2 DELETE %s body=%s = %d, want 400", tc.url, tc.body, w.Code)
			}
		}
		if _, err := os.Stat(filepath.Join(stemsA, f2A)); err != nil {
			t.Fatalf("P1-2 file should remain intact after rejected requests: %v", err)
		}
	})

	t.Run("P2.1_symlinked_Stems_dir_refused", func(t *testing.T) {
		restore()
		// --- P2-1: Symlinked Stems/ directory MUST be refused ---
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_SYM","filename":%q}`, symFile), token))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("P2-1 symlinked Stems/ DELETE = %d, want 400: %s", w.Code, w.Body.String())
		}
		if _, err := os.Stat(filepath.Join(outsideDir, symFile)); err != nil {
			t.Fatalf("P2-1 outside file must remain untouched: %v", err)
		}
	})

	t.Run("P1.3_deck_delete_does_not_enqueue", func(t *testing.T) {
		restore()
		// --- P1-3: Deck-initiated POST /v1/enginex/stems/delete MUST NOT enqueue a command ---
		w = httptest.NewRecorder()
		reqDeckDel := httptest.NewRequest("POST", "/v1/enginex/stems/delete", strings.NewReader(fmt.Sprintf(`{"drive":"USB_A","filename":%q,"recalculate":true}`, f3A)))
		reqDeckDel.RemoteAddr = "127.0.0.1:41234"
		reqDeckDel.Header.Set("Content-Type", "application/json")
		gw.ServeHTTP(w, reqDeckDel)
		if w.Code != http.StatusOK {
			t.Fatalf("P1-3 deck delete = %d: %s", w.Code, w.Body.String())
		}
		if got := s.listStemsCommands(); len(got) != 0 {
			t.Fatalf("P1-3 deck delete must leave PendingStemCommands == 0, got %+v", got)
		}
	})

	t.Run("P2.9_cross_origin_gateway_posts_rejected", func(t *testing.T) {
		restore()
		// --- P2-9: CSRF Origin guard rejects cross-origin POSTs on loopback /v1/enginex/stems/* ---
		for _, ep := range []struct {
			path string
			body string
		}{
			{"/v1/enginex/stems/delete", `{"drive":"USB_A","filename":"4 ` + uuidA + `.stems"}`},
			{"/v1/enginex/stems/render-event", `{"event":"removed"}`},
			{"/v1/enginex/stems/commands/ack", `{"ids":["x"]}`},
		} {
			w = httptest.NewRecorder()
			r := httptest.NewRequest("POST", ep.path, strings.NewReader(ep.body))
			r.RemoteAddr = "127.0.0.1:41234"
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", "http://evil.example")
			gw.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "cross-origin") {
				t.Fatalf("P2-9 Origin guard on %s = %d %s, want 403 cross-origin", ep.path, w.Code, w.Body.String())
			}
		}
	})

	t.Run("P2.2_playback_guard_fails_closed", func(t *testing.T) {
		restore()
		// --- P2-2: Fail-closed guards (paused/loaded deck, stale shadow, nil shadow, unresolved while loaded) ---
		// 2a. Loaded & paused deck protects track.
		s.shadow.mu.Lock()
		s.shadow.ownAt = time.Now()
		s.shadow.own = []deckState{{Deck: 1, Path: filepath.Join(usbA, "Music", "Two.mp3"), Title: "Second Song", Playing: false}}
		s.shadow.mu.Unlock()
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, f2A), token))
		if w.Code != http.StatusConflict {
			t.Fatalf("P2-2 paused loaded deck DELETE = %d, want 409: %s", w.Code, w.Body.String())
		}
		// 2b. Unresolved stem while ANY deck is loaded fails closed!
		fUnres := "50 " + uuidA + ".stems"
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, fUnres), token))
		if w.Code != http.StatusConflict {
			t.Fatalf("P2-2 unresolved stem while deck loaded = %d, want 409: %s", w.Code, w.Body.String())
		}
		// 2c. Stale shadow fails closed!
		s.shadow.mu.Lock()
		s.shadow.ownAt = time.Now().Add(-30 * time.Second)
		s.shadow.mu.Unlock()
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, f2A), token))
		if w.Code != http.StatusConflict {
			t.Fatalf("P2-2 stale shadow DELETE = %d, want 409: %s", w.Code, w.Body.String())
		}
		// 2d. Nil shadow fails closed!
		saveShadow := s.shadow
		s.shadow = nil
		w = httptest.NewRecorder()
		s.ServeHTTP(w, authedReq("DELETE", "/api/stems/files", fmt.Sprintf(`{"drive":"USB_A","filename":%q}`, f2A), token))
		s.shadow = saveShadow
		if w.Code != http.StatusConflict {
			t.Fatalf("P2-2 nil shadow DELETE = %d, want 409: %s", w.Code, w.Body.String())
		}
	})

	t.Run("P2.7_exact_path_beats_ambiguous_suffix", func(t *testing.T) {
		// --- P2-7: findMatchingStemInfo prefers exact abs path and refuses ambiguous suffix across drives ---
		allMock := []stems.StemFileInfo{
			{Drive: "USB_A", LibraryRoot: libA, Filename: "1.stems", TrackPath: "Music/Same.mp3"},
			{Drive: "USB_B", LibraryRoot: libB, Filename: "2.stems", TrackPath: "Music/Same.mp3"},
		}
		driveRoots := map[string]string{libA: usbA, libB: usbB}
		// Exact absolute path to USB_B MUST pick USB_B (not USB_A!).
		hitB := findMatchingStemInfo(allMock, driveRoots, normalizeDeckComparePath(filepath.Join(usbB, "Music", "Same.mp3")), 0, 0, "", "", "")
		if hitB == nil || hitB.Drive != "USB_B" {
			t.Fatalf("P2-7 exact abs path got %+v, want USB_B", hitB)
		}
		// Ambiguous relative suffix across both drives MUST return nil (never blindly pick first drive!).
		hitAmb := findMatchingStemInfo(allMock, driveRoots, "Music/Same.mp3", 0, 0, "", "", "")
		if hitAmb != nil {
			t.Fatalf("P2-7 ambiguous relative path should return nil, got %+v", hitAmb)
		}
	})

}
