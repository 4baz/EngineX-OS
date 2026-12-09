package stems

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func createTestEngineDB(t *testing.T, libRoot, dbUUID string) *sql.DB {
	t.Helper()
	dbDir := filepath.Join(libRoot, "Database2")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdb := filepath.Join(dbDir, "m.db")
	db, err := sql.Open("sqlite", mdb)
	if err != nil {
		t.Fatal(err)
	}
	schema := `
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
	`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO Information(id, uuid) VALUES(1, ?)`, dbUUID); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return db
}

func TestIsSafeStemFilenameAndParse(t *testing.T) {
	good := []struct {
		name   string
		id     int64
		uuid   string
		parsed bool
	}{
		{"42 a1b2c3d4-1111-2222-3333-444455556666.stems", 42, "a1b2c3d4-1111-2222-3333-444455556666", true},
		{"7 UPPER-UUID.STEMS", 7, "UPPER-UUID", true},
		{"opaque-hash.stems", 0, "", false},
	}
	for _, tc := range good {
		if !IsSafeStemFilename(tc.name) {
			t.Errorf("IsSafeStemFilename(%q) = false, want true", tc.name)
		}
		id, u, ok := ParseStemFilename(tc.name)
		if ok != tc.parsed || id != tc.id || u != tc.uuid {
			t.Errorf("ParseStemFilename(%q) = (%d, %q, %v), want (%d, %q, %v)", tc.name, id, u, ok, tc.id, tc.uuid, tc.parsed)
		}
	}

	bad := []string{
		"",
		".",
		"..",
		"../42 uuid.stems",
		"sub/42 uuid.stems",
		`sub\42 uuid.stems`,
		"42 uuid.stems_temp",
		"42 uuid.mp3",
		"._42 uuid.stems",
		"42 uuid\x00.stems",
		"42 uuid\n.stems",
		"m.db",
		"enginex-stems-index.json",
	}
	for _, name := range bad {
		if IsSafeStemFilename(name) {
			t.Errorf("IsSafeStemFilename(%q) = true, want false", name)
		}
	}
}

func TestScanLibraryResolvesMDBProvenanceAndMapOutsideStemsDir(t *testing.T) {
	drive := t.TempDir()
	libRoot := filepath.Join(drive, "Engine Library")
	stemsDir := filepath.Join(libRoot, "Stems")
	if err := os.MkdirAll(stemsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	const (
		usbUUID     = "11111111-2222-3333-4444-555555555555"
		desktopUUID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	)
	db := createTestEngineDB(t, libRoot, usbUUID)
	// Row 1: exported from Engine DJ Desktop (originTrackId/originDatabaseUuid differ from local id/uuid)
	if _, err := db.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(?,?,?,?,?,?,?,?)`,
		10, "../Music/Daft Punk - Around the World.flac", "Daft Punk - Around the World.flac",
		"Around the World", "Daft Punk", "Homework", 99, desktopUUID); err != nil {
		t.Fatal(err)
	}
	// Row 2: rendered locally on deck (origin matches local id & usbUUID)
	if _, err := db.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(?,?,?,?,?,?,?,?)`,
		25, "../Music/House/Stardust.mp3", "Stardust.mp3",
		"Music Sounds Better With You", "Stardust", "", 25, usbUUID); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	mdbPath := filepath.Join(libRoot, "Database2", "m.db")
	mdbBefore, err := os.ReadFile(mdbPath)
	if err != nil {
		t.Fatal(err)
	}

	t0 := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	desktopStem := "99 " + desktopUUID + ".stems"
	deckStem := "25 " + usbUUID + ".stems"
	orphanStem := "777 99999999-0000-0000-0000-000000000000.stems"
	tempStem := "25 " + usbUUID + ".stems_temp"

	writeStem := func(name string, payload string, mt time.Time) {
		p := filepath.Join(stemsDir, name)
		if err := os.WriteFile(p, []byte(payload), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	writeStem(desktopStem, "stock-pre-rendered-bytes", t0.Add(-24*time.Hour))
	writeStem(deckStem, "enginex-htdemucs-rendered-bytes", t0)
	writeStem(orphanStem, "orphan-bytes", t0.Add(-48*time.Hour))
	writeStem(tempStem, "in-progress-temp", t0)

	receipts := []RenderReceipt{{
		Engine:      EngineHTDemucs,
		Backend:     EngineHTDemucs,
		Model:       "htdemucs",
		Target:      "lan",
		Host:        "http://user:secret@studio-mac.local:17890/v1/engine?token=xyz",
		StartedAt:   t0.Add(-5 * time.Second).Unix(),
		CompletedAt: t0.Unix(),
	}}

	files, err := ScanLibrary(context.Background(), ScanOptions{
		LibraryRoot: libRoot,
		DriveName:   "USB_A",
		DriveKind:   "usb",
		DriveRoot:   drive,
		Receipts:    receipts,
		WriteMap:    true,
		Now:         t0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("got %d files, want 3 (.stems_temp must be ignored): %+v", len(files), files)
	}

	byName := map[string]StemFileInfo{}
	for _, f := range files {
		byName[f.Filename] = f
	}

	// 1. Desktop-exported stock stem resolved via (originTrackId, originDatabaseUuid)
	fDesk := byName[desktopStem]
	if !fDesk.Resolved || fDesk.Title != "Around the World" || fDesk.Artist != "Daft Punk" || fDesk.TrackPath != "Music/Daft Punk - Around the World.flac" {
		t.Fatalf("desktop stem resolution mismatch: %+v", fDesk)
	}
	if fDesk.Engine != EngineStock || fDesk.EngineLabel != "Stock / Unknown" {
		t.Fatalf("desktop stem engine = (%q, %q), want stock", fDesk.Engine, fDesk.EngineLabel)
	}

	// 2. Deck-rendered stem matched receipt with host credentials redacted
	fDeck := byName[deckStem]
	if !fDeck.Resolved || fDeck.Title != "Music Sounds Better With You" || fDeck.Artist != "Stardust" {
		t.Fatalf("deck stem resolution mismatch: %+v", fDeck)
	}
	if fDeck.Engine != EngineHTDemucs || fDeck.Host != "studio-mac.local:17890" {
		t.Fatalf("deck stem provenance mismatch: %+v", fDeck)
	}
	if strings.Contains(fDeck.Host, "secret") || strings.Contains(fDeck.Host, "xyz") {
		t.Fatalf("credentials leaked into host: %q", fDeck.Host)
	}

	// 3. Orphan stem still listed cleanly as unresolved
	fOrphan := byName[orphanStem]
	if fOrphan.Resolved || fOrphan.Engine != EngineStock {
		t.Fatalf("orphan stem mismatch: %+v", fOrphan)
	}

	// 4. Verify index & map exist OUTSIDE Engine Library/Stems/
	stemsEntries, err := os.ReadDir(stemsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range stemsEntries {
		if de.Name() == IndexFilename || de.Name() == MapFilename {
			t.Fatalf("metadata file %q placed inside Stems/!", de.Name())
		}
	}
	mapPath := filepath.Join(libRoot, MapFilename)
	idxPath := filepath.Join(libRoot, IndexFilename)
	mapBytes, err := os.ReadFile(mapPath)
	if err != nil {
		t.Fatalf("missing map file: %v", err)
	}
	mapText := string(mapBytes)
	for _, want := range []string{
		desktopStem,
		deckStem,
		orphanStem,
		"Daft Punk - Around the World",
		"Stardust - Music Sounds Better With You",
		"htdemucs (LAN: studio-mac.local:17890)",
		"Stock / Unknown",
		"Music/Daft Punk - Around the World.flac",
	} {
		if !strings.Contains(mapText, want) {
			t.Errorf("map text missing %q:\n%s", want, mapText)
		}
	}
	if strings.Contains(mapText, "secret") || strings.Contains(mapText, "xyz") {
		t.Fatalf("secrets leaked into map file:\n%s", mapText)
	}

	// 5. Verify m.db was NOT modified
	mdbAfter, err := os.ReadFile(mdbPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(mdbBefore) != string(mdbAfter) {
		t.Fatal("m.db bytes changed during read-only scan")
	}

	// 6. Repeated identical scan must NOT rewrite index/map (flash wear protection)
	oldTime := t0.Add(-1 * time.Hour)
	_ = os.Chtimes(idxPath, oldTime, oldTime)
	_ = os.Chtimes(mapPath, oldTime, oldTime)
	if _, err := ScanLibrary(context.Background(), ScanOptions{
		LibraryRoot: libRoot,
		DriveName:   "USB_A",
		DriveRoot:   drive,
		WriteMap:    true,
		Now:         t0.Add(5 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(idxPath); !fi.ModTime().Equal(oldTime) {
		t.Fatalf("index file rewritten on unchanged scan: got %v want %v", fi.ModTime(), oldTime)
	}
	if fi, _ := os.Stat(mapPath); !fi.ModTime().Equal(oldTime) {
		t.Fatalf("map file rewritten on unchanged scan: got %v want %v", fi.ModTime(), oldTime)
	}

	// 7. FAT32 2-second mtime jitter keeps provenance; external overwrite resets to stock
	deckPath := filepath.Join(stemsDir, deckStem)
	fatTime := t0.Add(2 * time.Second)
	_ = os.Chtimes(deckPath, fatTime, fatTime)
	files2, err := ScanLibrary(context.Background(), ScanOptions{LibraryRoot: libRoot, DriveName: "USB_A", DriveRoot: drive})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files2 {
		if f.Filename == deckStem && f.Engine != EngineHTDemucs {
			t.Fatalf("FAT32 2s jitter dropped provenance: %+v", f)
		}
	}
	// External overwrite with different size/mtime clears stale htdemucs provenance
	writeStem(deckStem, "overwritten-externally-by-desktop-app-with-new-size", t0.Add(10*time.Minute))
	files3, err := ScanLibrary(context.Background(), ScanOptions{LibraryRoot: libRoot, DriveName: "USB_A", DriveRoot: drive, WriteMap: true, Now: t0.Add(10 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files3 {
		if f.Filename == deckStem && f.Engine != EngineStock {
			t.Fatalf("external overwrite kept stale engine %q, want stock", f.Engine)
		}
	}

	// 8. RecordProvenance stamps official engine cleanly
	files4, err := RecordProvenance(context.Background(), ScanOptions{
		LibraryRoot: libRoot,
		DriveName:   "USB_A",
		DriveRoot:   drive,
		Now:         t0.Add(11 * time.Minute),
	}, deckStem, RenderReceipt{
		Engine:  EngineOfficial,
		Backend: EngineOfficial,
		Model:   "official",
		Target:  "official",
		Host:    "deck",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files4 {
		if f.Filename == deckStem && (f.Engine != EngineOfficial || f.EngineLabel != "Engine (Official)") {
			t.Fatalf("RecordProvenance failed: %+v", f)
		}
	}
}

func TestAppendRenderReceiptRingAndRedaction(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < maxRenderReceipts+10; i++ {
		if err := AppendRenderReceipt(dir, RenderReceipt{
			Engine:      EngineHTDemucs,
			Target:      "server",
			Host:        "https://admin:pw123@relay.example.com:8443/v1/engine?k=v",
			CompletedAt: int64(1700000000 + i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	got := LoadRenderReceipts(dir)
	if len(got) != maxRenderReceipts {
		t.Fatalf("receipts len = %d, want %d", len(got), maxRenderReceipts)
	}
	last := got[len(got)-1]
	if last.Host != "relay.example.com:8443" {
		t.Fatalf("host not redacted: %q", last.Host)
	}
	if last.CompletedAt != int64(1700000000+maxRenderReceipts+9) {
		t.Fatalf("ring did not keep newest entry: %+v", last)
	}
}

func TestCatalogR2FallbackUpgradeBatchLockSanitizeSymlinkAndChunkedDB(t *testing.T) {
	tmp := t.TempDir()
	driveRoot := filepath.Join(tmp, "USB_R2")
	libRoot := filepath.Join(driveRoot, "Engine Library")
	stemsDir := filepath.Join(libRoot, "Stems")
	if err := os.MkdirAll(stemsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const dbUUID = "aaaa1111-bbbb-cccc-dddd-eeee22223333"
	db := createTestEngineDB(t, libRoot, dbUUID)
	_, _ = db.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES
		(1, '../Music/1.flac', '1.flac', ?, 'Art|ist', 'Alb', 1, ?),
		(2, '../Music/2.flac', '2.flac', 'Track Two', 'Artist Two', 'Alb', 2, ?)`,
		"Control\x1b[31mTitle\tOne\nBad", dbUUID, dbUUID)
	_ = db.Close()

	now := time.Now().UTC().Truncate(time.Second)
	f1 := "1 " + dbUUID + ".stems"
	f2 := "2 " + dbUUID + ".stems"
	for _, fn := range []string{f1, f2} {
		p := filepath.Join(stemsDir, fn)
		if err := os.WriteFile(p, []byte("stem-data-"+fn), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, now, now)
	}

	// Seed a stale temp file (10m old) and a fresh temp file (10s old) outside Stems/.
	staleTmp := filepath.Join(libRoot, ".enginex-stems-old.tmp")
	freshTmp := filepath.Join(libRoot, ".enginex-stems-new.tmp")
	_ = os.WriteFile(staleTmp, []byte("old"), 0o644)
	_ = os.Chtimes(staleTmp, now.Add(-10*time.Minute), now.Add(-10*time.Minute))
	_ = os.WriteFile(freshTmp, []byte("new"), 0o644)
	_ = os.Chtimes(freshTmp, now.Add(-10*time.Second), now.Add(-10*time.Second))

	// 1. Initial scan without receipts writes index with EngineStock and sweeps stale temp.
	files, err := ScanLibrary(context.Background(), ScanOptions{
		LibraryRoot: libRoot,
		DriveName:   "USB_R2",
		DriveRoot:   driveRoot,
		WriteMap:    true,
		Now:         now,
	})
	if err != nil || len(files) != 2 {
		t.Fatalf("initial scan = (%d, %v)", len(files), err)
	}
	if files[0].Engine != EngineStock {
		t.Fatalf("expected stock before receipt, got %q", files[0].Engine)
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatalf("expected stale temp swept, stat err=%v", err)
	}
	if _, err := os.Stat(freshTmp); err != nil {
		t.Fatalf("expected fresh temp preserved, stat err=%v", err)
	}
	mapData, _ := os.ReadFile(filepath.Join(libRoot, MapFilename))
	if strings.Contains(string(mapData), "\x1b") || strings.Contains(string(mapData), "\t") {
		t.Fatalf("map text retained control chars:\n%q", string(mapData))
	}

	// 2. P2-11: Indexed "stock" entry MUST upgrade when a matching receipt arrives within 120s!
	lateReceipt := RenderReceipt{
		Engine:      EngineHTDemucs,
		Backend:     "htdemucs",
		Model:       strings.Repeat("m", 120), // oversized remote model must be capped
		Target:      "lan",
		Host:        "http://user:secret@gpu-box.local:9000/stems",
		CompletedAt: now.Unix() + 90, // inside widened 120s window (outside old 30s window!)
	}
	upgraded, err := ScanLibrary(context.Background(), ScanOptions{
		LibraryRoot: libRoot,
		DriveName:   "USB_R2",
		DriveRoot:   driveRoot,
		Receipts:    []RenderReceipt{lateReceipt},
		WriteMap:    true,
		Now:         now.Add(90 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range upgraded {
		if f.Engine != EngineHTDemucs {
			t.Fatalf("expected stock entry %s upgraded to htdemucs within 120s, got %q", f.Filename, f.Engine)
		}
		if len(f.Model) > maxProvenanceTagLen {
			t.Fatalf("remote model not capped: len=%d", len(f.Model))
		}
		if strings.Contains(f.Host, "secret") {
			t.Fatalf("host leaked credentials: %q", f.Host)
		}
	}

	// 3. P2-11: RecordProvenanceBatch with Fallback=true records local-fallback + RequestedBackend.
	batched, err := RecordProvenanceBatch(context.Background(), ScanOptions{
		LibraryRoot: libRoot,
		DriveName:   "USB_R2",
		DriveRoot:   driveRoot,
		Now:         now.Add(2 * time.Minute),
	}, map[string]RenderReceipt{
		f1: {Engine: EngineHTDemucs, Backend: "htdemucs", Target: "server", Host: "api.example", Fallback: true, CompletedAt: now.Unix()},
		f2: {Engine: EngineOfficial, Backend: EngineOfficial, Model: "official", Target: "official", Host: "deck", CompletedAt: now.Unix()},
	})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]StemFileInfo{}
	for _, f := range batched {
		byName[f.Filename] = f
	}
	if byName[f1].Engine != EngineHPSS || byName[f1].Backend != BackendLocalFallback || byName[f1].RequestedBackend != EngineHTDemucs || !byName[f1].Fallback {
		t.Fatalf("fallback provenance mismatch: %+v", byName[f1])
	}
	if byName[f2].Engine != EngineOfficial {
		t.Fatalf("batch official provenance mismatch: %+v", byName[f2])
	}

	// 4. P2-11: Concurrent AppendRenderReceipt calls under flock never corrupt JSON.
	stateDir := filepath.Join(tmp, "state")
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if err := AppendRenderReceipt(stateDir, RenderReceipt{
					Engine:      EngineHTDemucs,
					Backend:     "htdemucs",
					Target:      "lan",
					CompletedAt: now.Unix() + int64(idx*10+j),
				}); err != nil {
					t.Errorf("AppendRenderReceipt: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()
	if got := LoadRenderReceipts(stateDir); len(got) != 40 {
		t.Fatalf("concurrent AppendRenderReceipt count = %d, want 40", len(got))
	}

	// 5. P2-1: Symlinked Stems/ directory MUST be rejected by ScanLibrary and VerifyStemsDir.
	symLib := filepath.Join(tmp, "USB_SYM", "Engine Library")
	externalDir := filepath.Join(tmp, "outside-stems")
	_ = os.MkdirAll(symLib, 0o755)
	_ = os.MkdirAll(externalDir, 0o755)
	_ = os.WriteFile(filepath.Join(externalDir, f1), []byte("outside"), 0o644)
	if err := os.Symlink(externalDir, filepath.Join(symLib, "Stems")); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(context.Background(), ScanOptions{LibraryRoot: symLib, DriveName: "USB_SYM"}); err == nil {
		t.Fatalf("expected ScanLibrary to refuse symlinked Stems/ directory")
	}

	// 6. P2-8: Chunked IN(...) query resolves >450 tracks cleanly across chunk boundaries.
	bigDrive := filepath.Join(tmp, "USB_BIG")
	bigLib := filepath.Join(bigDrive, "Engine Library")
	bigStems := filepath.Join(bigLib, "Stems")
	_ = os.MkdirAll(bigStems, 0o755)
	const totalTracks = 455
	bigDB := createTestEngineDB(t, bigLib, dbUUID)
	for i := 0; i < totalTracks; i++ {
		id := int64(i + 1)
		_, _ = bigDB.Exec(`INSERT INTO Track(id, path, filename, title, artist, album, originTrackId, originDatabaseUuid) VALUES(?, ?, ?, ?, 'Artist', 'Alb', ?, ?)`,
			id, fmt.Sprintf("../Music/%d.mp3", id), fmt.Sprintf("%d.mp3", id), fmt.Sprintf("Song %d", id), id, dbUUID)
		if i == 0 || i == 400 || i == 454 {
			_ = os.WriteFile(filepath.Join(bigStems, fmt.Sprintf("%d %s.stems", id, dbUUID)), []byte("x"), 0o644)
		}
	}
	_ = bigDB.Close()
	bigFiles, err := ScanLibrary(context.Background(), ScanOptions{LibraryRoot: bigLib, DriveName: "USB_BIG", DriveRoot: bigDrive})
	if err != nil || len(bigFiles) != 3 {
		t.Fatalf("big scan = (%d, %v), want 3", len(bigFiles), err)
	}
	for _, f := range bigFiles {
		if !f.Resolved || !strings.HasPrefix(f.Title, "Song ") {
			t.Fatalf("chunked lookup failed for %+v", f)
		}
	}
}
