package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

// Review round for the player's Stems source label (lane deck-stems): a restarted server, failed and long scans, two files for
// one track. The tests that need the label memory and incomplete scans are in stems_source_memory_test.go.

type ssFull struct {
	Version   int                          `json:"version"`
	Epoch     string                       `json:"epoch"`
	Ready     bool                         `json:"ready"`
	Libraries map[string]map[string]string `json:"libraries"`
}

// getQuery asks for /v1/enginex/stems/sources<query> (query includes the leading "?").
func (g *ssRig) getQuery(t *testing.T, query string) (int, ssFull) {
	t.Helper()
	w := httptest.NewRecorder()
	g.s.ServeHTTP(w, smReq("GET", "/v1/enginex/stems/sources"+query, "", ""))
	var r ssFull
	if w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatalf("bad json %q: %v", w.Body.String(), err)
		}
	}
	return w.Code, r
}

func TestStemsSourcesAnotherServerProcessIsNotMistakenForTheOldOne(t *testing.T) {
	old := newSSRig(t)
	old.get(t, "")
	old.waitScan(t)
	_, o := old.getQuery(t, "")
	fresh := newSSRig(t)
	fresh.set(func() {
		fresh.files = []stems.StemFileInfo{{LibraryUUID: "AAAA-1", TrackID: 7, Engine: stems.EngineOfficial}}
	})
	fresh.get(t, "")
	fresh.waitScan(t)
	_, f := fresh.getQuery(t, "")
	// The trap: both servers count their changes from 1, so the version number alone cannot tell them apart.
	if o.Version != 1 || f.Version != 1 || o.Libraries["aaaa-1"]["7"] != "htdemucs" || f.Libraries["aaaa-1"]["7"] != "engine" {
		t.Fatalf("setup: old %+v, fresh %+v", o, f)
	}
	if o.Epoch == "" || f.Epoch == "" || o.Epoch == f.Epoch {
		t.Fatalf("epochs must name the process: old %q, fresh %q", o.Epoch, f.Epoch)
	}
	// The deck still holds the old server's version and epoch: it must get the new labels, not "unchanged".
	code, r := fresh.getQuery(t, "?since=1&epoch="+o.Epoch)
	if code != 200 || r.Libraries["aaaa-1"]["7"] != "engine" {
		t.Fatalf("stale deck got %d %+v, want 200 with the new labels", code, r)
	}
	if code, _ := fresh.getQuery(t, "?since=1&epoch="+f.Epoch); code != 204 {
		t.Fatalf("matching version and epoch = %d, want 204", code)
	}
	if code, _ := fresh.getQuery(t, "?since=1&epoch="); code != 200 {
		t.Fatalf("empty epoch = %d, want 200 (a deck that has not heard from the server yet)", code)
	}
	if code, _ := fresh.getQuery(t, "?since=1"); code != 204 {
		t.Fatalf("a caller without an epoch is compared by version alone: %d, want 204", code)
	}
}

func TestStemsSourcesFailedScansBackOff(t *testing.T) {
	g := newSSRig(t)
	g.set(func() { g.err = fmt.Errorf("db busy") })
	g.get(t, "")
	g.waitScan(t)
	// After one failure the gap doubles to 30 s: 16 s later is too early, 31 s is not.
	g.set(func() { g.now = g.now.Add(16 * time.Second) })
	g.get(t, "")
	time.Sleep(20 * time.Millisecond)
	if got := g.calls.Load(); got != 1 {
		t.Fatalf("scans = %d: a failed scan must wait longer than the normal gap", got)
	}
	g.set(func() { g.now = g.now.Add(15 * time.Second) })
	g.get(t, "")
	g.waitScan(t)
	if got := g.calls.Load(); got != 2 {
		t.Fatalf("scans = %d, want 2 after 31 s", got)
	}
}

func TestStemsSourcesGapGrowsWithTheScanDuration(t *testing.T) {
	g := newSSRig(t)
	// This scan takes a minute of the rig's clock.
	g.s.stemsSrc.scan = func(ctx context.Context) ([]stems.StemFileInfo, error) {
		g.calls.Add(1)
		g.set(func() { g.now = g.now.Add(time.Minute) })
		defer func() { g.done <- struct{}{} }()
		return g.files, nil
	}
	g.get(t, "")
	g.waitScan(t)
	// A change comes in: a scan that took 60 s is not started again within 4 x 60 s of its start.
	g.set(func() { g.sig = "b"; g.now = g.now.Add(170 * time.Second) }) // 230 s after the start
	g.get(t, "")
	time.Sleep(20 * time.Millisecond)
	if got := g.calls.Load(); got != 1 {
		t.Fatalf("a 60 s scan was repeated after 230 s (scans = %d)", got)
	}
	g.set(func() { g.now = g.now.Add(11 * time.Second) }) // 241 s
	g.get(t, "")
	g.waitScan(t)
	if got := g.calls.Load(); got != 2 {
		t.Fatalf("scans = %d, want 2", got)
	}
}

func TestStemsSourcesNewestFileOfATrackIsTheOneInUse(t *testing.T) {
	older := stems.StemFileInfo{LibraryUUID: "u", TrackID: 5, Engine: stems.EngineStock, MTimeUnix: 100, Filename: "5 aaa.stems"}
	newer := stems.StemFileInfo{LibraryUUID: "u", TrackID: 5, Engine: stems.EngineHTDemucs, MTimeUnix: 200, Filename: "5 bbb.stems"}
	for _, rows := range [][]stems.StemFileInfo{{older, newer}, {newer, older}} {
		if got := stemsSourcesFromFiles(rows)["u"]["5"]; got != "htdemucs" {
			t.Fatalf("rows %v: tag = %q, want the newest file's htdemucs", rows, got)
		}
	}
	older.Engine, newer.Engine = stems.EngineHTDemucs, stems.EngineStock
	for _, rows := range [][]stems.StemFileInfo{{older, newer}, {newer, older}} {
		if got := stemsSourcesFromFiles(rows)["u"]["5"]; got != "stock" {
			t.Fatalf("rows %v: tag = %q, want the newest file's stock", rows, got)
		}
	}
	// The same time: the file name decides, in any order.
	older.MTimeUnix, newer.MTimeUnix = 300, 300
	older.Engine, newer.Engine = stems.EngineHPSS, stems.EngineOfficial
	for _, rows := range [][]stems.StemFileInfo{{older, newer}, {newer, older}} {
		if got := stemsSourcesFromFiles(rows)["u"]["5"]; got != "hpss" {
			t.Fatalf("rows %v: tag = %q, want hpss (smaller file name)", rows, got)
		}
	}
	// A newest file of an unknown maker hides no older file's label: it says nothing, and so does the track.
	older.MTimeUnix, newer.MTimeUnix = 100, 200
	older.Engine, newer.Engine = stems.EngineHTDemucs, "mystery"
	if got := stemsSourcesFromFiles([]stems.StemFileInfo{older, newer})["u"]["5"]; got != "" {
		t.Fatalf("tag = %q, want none while the file in use has an unknown maker", got)
	}
}
