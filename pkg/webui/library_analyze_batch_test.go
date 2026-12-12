package webui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
)

func TestAnalyzeBatchSelectedPath(t *testing.T) {
	h := newAnalyzerHarness(t)
	parents := []string{"Merged Library", "Device Library", "OneLibrary"}
	for i, parent := range parents {
		id := 2*i + 2
		rel := fmt.Sprintf("Music/%d.wav", id)
		writeBarredWAV(t, filepath.Join(h.root, rel), 6)
		if _, err := h.db.Exec(`INSERT INTO Playlist(id,title,parentListId) VALUES(?,?,0),(?,'Shared / 128',?)`, id-1, parent, id, id-1); err != nil {
			t.Fatal(err)
		}
		if _, err := h.db.Exec("INSERT INTO Track(id,path,bpm,isAnalyzed) VALUES(?,?,120,0)", id, "../"+rel); err != nil {
			t.Fatal(err)
		}
		if _, err := h.db.Exec("INSERT INTO PlaylistEntity(listId,trackId,databaseUuid) VALUES(?,?,'test-library-uuid')", id, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, parent := range []string{"Missing", "device library"} {
		if st := h.run(map[string]any{"path": h.root, "playlist_path": []string{parent, "Shared / 128"}}); st.State != "error" {
			t.Fatalf("unexpected match %+v", st)
		}
	}
	for _, id := range []int{4, 6, 2} {
		st := h.run(map[string]any{"path": h.root, "playlist_path": []string{parents[id/2-1], "Shared / 128"}, "force": true})
		var analyzed int
		if err := h.db.QueryRow("SELECT isAnalyzed FROM Track WHERE id=?", id).Scan(&analyzed); err != nil || analyzed != 1 || st.Analyzed != 1 || st.State != "done" {
			t.Fatalf("selected %d: analyzed=%d err=%v job=%+v", id, analyzed, err, st)
		}
	}
}

func TestAnalyzeBatchEligibility(t *testing.T) {
	for _, kind := range []string{"playlist", "folder"} {
		t.Run(kind, func(t *testing.T) {
			h := newAnalyzerHarness(t)
			title := strings.Repeat("Long playlist ", 10) + "end"
			for _, name := range []string{"engine", "rb", "locked", "edited", "new"} {
				h.importTrack("Music/"+name+".wav", title)
			}
			if _, err := h.db.Exec(`
UPDATE Track SET isAnalyzed=0 WHERE path!='../Music/engine.wav';
UPDATE Track SET pdbImportKey=12 WHERE path='../Music/rb.wav';
UPDATE Track SET isBeatGridLocked=1 WHERE path='../Music/locked.wav';
UPDATE PerformanceData SET thirdPartySourceId=1 WHERE trackId=(SELECT id FROM Track WHERE path='../Music/edited.wav');
UPDATE Track SET path='Music/rb.wav' WHERE path='../Music/rb.wav';
UPDATE Track SET path='Music/new.wav' WHERE path='../Music/new.wav';
INSERT INTO Playlist(title) VALUES('Empty');`); err != nil {
				t.Fatal(err)
			}
			keep := map[string]string{}
			for _, path := range []string{"../Music/engine.wav", "Music/rb.wav", "../Music/locked.wav", "../Music/edited.wav"} {
				keep[path] = h.rowDigest(path)
			}
			empty := filepath.Join(h.root, "Empty")
			if err := os.Mkdir(empty, 0755); err != nil {
				t.Fatal(err)
			}
			noWork := map[string]any{"path": empty}
			body := map[string]any{"path": filepath.Join(h.root, "Music")}
			if kind == "playlist" {
				noWork = map[string]any{"path": h.root, "playlist": "Empty"}
				body = map[string]any{"path": h.root, "playlist": title}
			}
			if st := h.run(noWork); st.State != "done" || st.Total != 0 || st.Analyzed != 0 {
				t.Fatalf("empty: %+v", st)
			}
			if st := h.run(body); st.State != "done" || st.Analyzed != 1 || st.Skipped != 4 || st.Unreachable != 0 {
				t.Errorf("mixed: %+v", st)
			}
			if st := h.run(body); st.State != "done" || st.Analyzed != 0 || st.Skipped != 5 {
				t.Errorf("repeat: %+v", st)
			}
			for path, digest := range keep {
				if h.rowDigest(path) != digest {
					t.Errorf("modified %s", path)
				}
			}
			var count, fresh int
			if err := h.db.QueryRow("SELECT COUNT(*), SUM(path='Music/new.wav' AND isAnalyzed=1) FROM Track").Scan(&count, &fresh); err != nil || count != 5 || fresh != 1 {
				t.Fatalf("rows=%d updated=%d err=%v", count, fresh, err)
			}
		})
	}
}

func TestAnalyzeBatchLateLock(t *testing.T) {
	h := newAnalyzerHarness(t)
	path := h.importTrack("Music/late.wav", "Late")
	if _, err := h.db.Exec("UPDATE Track SET isAnalyzed=0"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := h.lib.PrepareExisting(ctx, path, analyzer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec("UPDATE Track SET isBeatGridLocked=1"); err != nil {
		t.Fatal(err)
	}
	before := h.rowDigest("../Music/late.wav")
	if _, _, skipped, err := h.lib.CommitExisting(ctx, p, analyzer.Options{}); err != nil || !skipped || before != h.rowDigest("../Music/late.wav") {
		t.Fatalf("late lock: skipped=%t err=%v", skipped, err)
	}
}
