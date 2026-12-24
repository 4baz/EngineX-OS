package webui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type oldRig struct {
	*smRig
	t         *testing.T
	lib, ours string
}

func newOldRig(t *testing.T) *oldRig {
	stemsAgainPath = filepath.Join(t.TempDir(), "enginex", "stems-again")
	g := newSMRig(t)
	lib := filepath.Dir(g.usb)
	return &oldRig{g, t, lib, filepath.Join(lib, ".enginex", "stems")}
}
func (g *oldRig) recalc(action string, ids ...int) {
	g.t.Helper()
	var items []string
	for _, id := range ids {
		items = append(items, fmt.Sprintf(`{"libraryUuid":"%s","trackId":%d}`, smUSBUUID, id))
	}
	g.post(g.t, `{"action":"`+action+`","items":[`+strings.Join(items, ",")+`]}`)
}

// next asks as the deck does, with so many tracks left in Engine's queue; "" for none.
func (g *oldRig) next(left string) *smQueued {
	g.t.Helper()
	w := g.do(smReq("GET", "/v1/enginex/stems/requests/next"+left, "", ""))
	var resp struct {
		Request *smQueued `json:"request"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &resp) != nil {
		g.t.Fatalf("next = %d %s", w.Code, w.Body.String())
	}
	return resp.Request
}
func (g *oldRig) report(q *smQueued, status, reason string) {
	g.t.Helper()
	if w := g.do(smReq("POST", "/v1/enginex/stems/requests/result", fmt.Sprintf(`{"id":%q,"status":%q,"reason":%q}`, q.ID, status, reason), "")); w.Code != 200 {
		g.t.Fatalf("result = %d %s", w.Code, w.Body.String())
	}
}

// engineDeletes is what Engine does, with the hook before it: a file on the list is moved, every other one is gone.
func (g *oldRig) engineDeletes(name string) {
	g.t.Helper()
	list, _ := os.ReadFile(stemsAgainPath)
	path := filepath.Join(g.usb, name)
	from, to := path, filepath.Join(g.lib, filepath.FromSlash(stemsOldDir), name)
	if _, err := os.Lstat(from); err != nil {
		from, to = filepath.Join(g.ours, name), to+stemsOldOurs
	}
	if !slices.Contains(strings.Split(string(list), "\n"), path) {
		if err := os.Remove(from); err != nil {
			g.t.Fatal(err)
		}
		return
	}
	if os.MkdirAll(filepath.Dir(to), 0o755) != nil || os.Rename(from, to) != nil {
		g.t.Fatalf("%s could not be moved", name)
	}
}
func (g *oldRig) stands(where, name, text string) {
	g.t.Helper()
	dir := map[string]string{"library": g.usb, "ours": g.ours, "waiting": filepath.Join(g.lib, filepath.FromSlash(stemsOldDir))}[where]
	b, err := os.ReadFile(filepath.Join(dir, name))
	if text == "" && err == nil {
		g.t.Fatalf("%s: %s should not be there (%q)", where, name, b)
	}
	if text != "" && string(b) != text {
		g.t.Fatalf("%s: %s = %q %v, want %q", where, name, b, err, text)
	}
}
func (g *oldRig) made(name string) {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.usb, name), []byte("new"), 0o644); err != nil {
		g.t.Fatal(err)
	}
}

// Many tracks checked, all of them handed over at once: every old file was gone long before the new ones were made (#549).
func TestRecalculateOneAfterTheOther_549(t *testing.T) {
	g := newOldRig(t)
	g.recalc("recalculate", 1, 2, 3)
	a := g.next("?left=0")
	if a == nil || a.TrackID != 1 {
		t.Fatalf("first = %+v", a)
	}
	if b, _ := os.ReadFile(stemsAgainPath); string(b) != filepath.Join(g.usb, smDeckStem)+"\n" {
		t.Fatalf("the hook is told %q", b)
	}
	g.engineDeletes(smDeckStem)
	g.report(a, "done", "render_started")
	if _, err := os.Stat(stemsAgainPath); err == nil {
		t.Fatal("the list stays after the removal: a Delete of the DJ's would be undone")
	}
	b := g.next("?left=1") // the first is being made: the next one may wait behind it
	if b == nil || b.TrackID != 2 {
		t.Fatalf("second = %+v", b)
	}
	g.engineDeletes(smOwnStem)
	g.report(b, "done", "render_started")
	for range 3 {
		if q := g.next("?left=2"); q != nil {
			t.Fatalf("handed over while two are waiting: %+v", q)
		}
	}
	g.stands("library", smDeskStem, "stem-"+smDeskStem) // the third keeps its Stems all the while
	g.stands("waiting", smDeckStem, "stem-"+smDeckStem)
	if g.s.stemsMgr.deckPolled.IsZero() {
		t.Fatal("the page takes the deck for one that does not ask")
	}
	g.recalc("delete", 3) // one that waits cannot be deleted as well, but a delete of another track need not wait for the queue
	if w := g.do(smReq("GET", "/api/stems/requests", "", "")); strings.Count(w.Body.String(), `"pending"`) != 1 {
		t.Fatalf("requests = %s", w.Body.String())
	}
	sd := g.smWithTokens(t, `{"action":"delete","items":[{"libraryUuid":"`+smSDUUID+`","trackId":1}]}`)
	if w := g.do(smReq("POST", "/api/stems/requests", sd, "")); w.Code != 200 {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}
	d := g.next("?left=2")
	if d == nil || d.Action != "delete" {
		t.Fatalf("a delete does not wait for Engine's queue: %+v", d)
	}
	if _, err := os.Stat(stemsAgainPath); err == nil {
		t.Fatal("a delete is on the list of files to keep")
	}
	g.report(d, "done", "")
	g.made(smDeckStem) // the first is ready
	if c := g.next("?left=1"); c == nil || c.TrackID != 3 {
		t.Fatalf("third = %+v", c)
	}
	g.stands("waiting", smDeckStem, "")
	g.stands("waiting", smOwnStem, "stem-"+smOwnStem) // still in the queue
}

// An older screen that does not say how many are left gets its requests as before.
func TestNextWithoutTheQueue_549(t *testing.T) {
	g := newOldRig(t)
	g.recalc("recalculate", 1, 2)
	a := g.next("")
	g.engineDeletes(smDeckStem)
	g.report(a, "done", "render_started")
	for _, left := range []string{"", "?left=", "?left=-1", "?left=x"} {
		if q := g.next(left); q == nil || q.TrackID != 2 {
			t.Fatalf("%q: %+v", left, q)
		}
		g.s.stemsMgr.mu.Lock()
		g.s.stemsMgr.reqs[1].Status = "pending"
		g.s.stemsMgr.mu.Unlock()
	}
	g.stands("waiting", smDeckStem, "stem-"+smDeckStem) // nobody knows whether Engine is through
}

// New Stems that never come: the old ones go back to where they were.
func TestOldStemsComeBack_549(t *testing.T) {
	g := newOldRig(t)
	if os.MkdirAll(g.ours, 0o755) != nil || os.Rename(filepath.Join(g.usb, smOwnStem), filepath.Join(g.ours, smOwnStem)) != nil {
		t.Fatal("setup")
	}
	g.recalc("recalculate", 1, 2, 3)
	for i, name := range []string{smDeckStem, smOwnStem, smDeskStem} {
		q := g.next(fmt.Sprintf("?left=%d", min(i, 1)))
		if q == nil || q.TrackID != int64(i+1) {
			t.Fatalf("%s: %+v", name, q)
		}
		g.engineDeletes(name)
		g.report(q, "done", "render_started")
		if i == 1 { // the first one's render has failed: Engine is at the second
			g.next("?left=1")
			g.stands("library", smDeckStem, "stem-"+smDeckStem)
			g.stands("waiting", smOwnStem+stemsOldOurs, "stem-"+smOwnStem)
			g.s.stemsMgr.mu.Lock()
			g.s.stemsMgr.reqs[2].Status = "pending"
			g.s.stemsMgr.mu.Unlock()
		}
	}
	g.made(smDeskStem)
	g.next("?left=0")
	if l := g.statusList(t); l[0].Status != "failed" || l[0].Reason != stemsWhyNotMade || l[1].Reason != stemsWhyNotMade || l[2].Status != "done" {
		t.Fatalf("what the page says: %+v", l)
	}
	g.stands("ours", smOwnStem, "stem-"+smOwnStem) // the computer's sync leaves it alone there
	g.stands("library", smOwnStem, "")
	g.stands("library", smDeskStem, "new")
	if left, _ := os.ReadDir(filepath.Join(g.lib, filepath.FromSlash(stemsOldDir))); len(left) != 0 {
		t.Fatalf("still waiting: %v", left)
	}
}

// The deck could not start the render after the removal, or Engine deletes only after the deck has given up.
func TestOldStemsAfterAFailure_549(t *testing.T) {
	g := newOldRig(t)
	g.recalc("recalculate", 1, 2)
	a := g.next("?left=0")
	g.engineDeletes(smDeckStem)
	g.report(a, "failed", "render_not_started")
	g.stands("library", smDeckStem, "stem-"+smDeckStem)
	b := g.next("?left=0")
	g.report(b, "failed", "no_answer")
	g.engineDeletes(smOwnStem) // too late for the deck
	g.stands("library", smOwnStem, "")
	g.next("?left=0")
	g.stands("library", smOwnStem, "stem-"+smOwnStem)
	g.s.settleWaiting(0, time.Now().Add(stemsLateRemoval+time.Second))
	if _, err := os.Stat(stemsAgainPath); err == nil || len(g.s.stemsMgr.waiting) != 0 {
		t.Fatalf("still on the list after %s: %v", stemsLateRemoval, g.s.stemsMgr.waiting)
	}
	// A deck that never answers: the request ends by itself, and the file comes back when Engine has nothing more to do.
	g.recalc("recalculate", 1)
	g.next("?left=0")
	g.engineDeletes(smDeckStem)
	g.s.stemsMgr.mu.Lock()
	g.s.stemsMgr.reqs[len(g.s.stemsMgr.reqs)-1].At = time.Now().Add(-time.Hour).Unix()
	g.s.stemsMgr.mu.Unlock()
	g.next("?left=1")
	g.stands("waiting", smDeckStem, "stem-"+smDeckStem)
	g.next("?left=0")
	g.stands("library", smDeckStem, "stem-"+smDeckStem)
}

// A unit that went off in the middle: what waits on its drives comes back with the first empty queue. A drive that is read-only is left alone.
func TestOldStemsOfAnEarlierRun_549(t *testing.T) {
	g := newOldRig(t)
	at := filepath.Join(g.lib, filepath.FromSlash(stemsOldDir))
	put := func(name string) {
		if os.MkdirAll(at, 0o755) != nil || os.WriteFile(filepath.Join(at, name), []byte("old"), 0o644) != nil {
			t.Fatal("setup")
		}
	}
	put("7 " + smUSBUUID + ".stems")
	put("8 " + smUSBUUID + ".stems" + stemsOldOurs)
	put(smDeckStem)
	g.next("?left=1")
	g.stands("waiting", smDeckStem, "old")
	g.s.stemsMgr.readOnly = func(string) bool { return true }
	g.next("?left=0")
	g.stands("waiting", smDeckStem, "old")
	g.s.stemsMgr.readOnly, g.s.stemsMgr.sweptMounts = nil, nil
	g.next("?left=0")
	g.stands("library", "7 "+smUSBUUID+".stems", "old")
	g.stands("ours", "8 "+smUSBUUID+".stems", "old")
	g.stands("library", smDeckStem, "stem-"+smDeckStem) // it has new ones
	g.stands("waiting", smDeckStem, "")
}
