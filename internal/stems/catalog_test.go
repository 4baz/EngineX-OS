package stems

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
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
