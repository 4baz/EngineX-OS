package webui

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
)

const partsKey = "k-0123456789ab" // a load of file k

// partsSource is a player whose worker is still at the detail waveform of deck 1's track, 100 s long.
func partsSource(t *testing.T) (*Server, *shadowSourceEntry, *httptest.Server) {
	t.Helper()
	a := New(Config{UIDir: filepath.Join(t.TempDir(), "ui"), StateDir: t.TempDir()}, nil)
	t.Cleanup(func() { a.Close() })
	asset := testDisplayAsset()
	asset.Key, asset.DurationMS, asset.DetailPending = partsKey, 100000, true
	asset.Overview = enginedb.DisplayWave{Bands: bytes.Repeat([]byte{90, 60, 30}, 1000), SamplesPerBin: 4410}
	e := &shadowSourceEntry{asset: asset, path: "/p.m4a", key: "k", req: partsKey, working: true, at: time.Now()}
	a.shadow.sourceDisplay.entries = map[string]*shadowSourceEntry{"k": e}
	a.shadow.own = []deckState{{Deck: 1, Key: partsKey, Path: "/p.m4a"}}
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	return a, e, srv
}

// A linked unit that draws the source's waveform itself (a console's Line In view, All CDJ Mode) shows it picture by
// picture while the source is still reading the file (#433: minutes of "Waiting for source analysis").
func TestShadowDetailWaveformComesPictureByPicture(t *testing.T) {
	a, e, srv := partsSource(t)
	b := New(Config{UIDir: filepath.Join(t.TempDir(), "ui"), StateDir: t.TempDir()}, nil)
	defer b.Close()
	u, _ := url.Parse(srv.URL)
	b.shadow.peerPort, _ = strconv.Atoi(u.Port())
	p := peerDeck{deckState: deckState{Deck: 1, Key: partsKey, DurationMS: 100000}, ip: "127.0.0.1", at: time.Now()}
	look := func(what string, ok func(deckState, *shadowDisplayEntry) bool) (deckState, *shadowDisplayEntry) {
		t.Helper()
		for deadline := time.Now().Add(6 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			p.at = time.Now()
			d, en := b.peerDisplayDeck(p, 1, time.Now())
			if ok(d, en) {
				return d, en
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: never; deck %+v", what, d)
			}
		}
	}
	d, en := look("the overview", func(_ deckState, en *shadowDisplayEntry) bool { return en != nil })
	if d.DisplayTiles != 0 || d.DisplayDetail || en.asset.Waveform != nil {
		t.Fatalf("before the first picture: %+v", d)
	}
	ticker := &shadowSourceTicker{s: a, job: e, key: "k"}
	full := bytes.Repeat([]byte{200, 100, 50}, 10500) // 105 a second
	ticker.Part(44100, 420, full[:3*2048])
	b.shadow.mu.Lock()
	ver := b.shadow.ver
	b.shadow.mu.Unlock()
	d, en = look("the first picture", func(d deckState, _ *shadowDisplayEntry) bool { return d.DisplayTiles == 1 })
	if d.DisplayDetail || en.asset.Waveform == nil || len(en.tiles) != 6 || len(en.asset.Waveform.Bands) != len(full) {
		t.Fatalf("one picture of the track: %+v, %d tiles", d, len(en.tiles))
	}
	b.shadow.mu.Lock()
	woke := b.shadow.ver != ver
	b.shadow.mu.Unlock()
	if !woke {
		t.Fatal("the receiving screen is not told of the picture")
	}
	ticker.Part(44100, 420, full[:3*3*2048])
	look("three pictures", func(d deckState, _ *shadowDisplayEntry) bool { return d.DisplayTiles == 3 })
	a.shadow.sourceDisplay.mu.Lock()
	done := *e.asset
	done.DetailPending, done.Detail, done.DetailSource = false, true, "source-envelope"
	done.Waveform = &enginedb.DisplayWave{Bands: full, SamplesPerBin: 420}
	e.asset, e.part, e.working = &done, nil, false
	a.shadow.sourceDisplay.mu.Unlock()
	d, en = look("the whole waveform", func(d deckState, _ *shadowDisplayEntry) bool { return d.DisplayDetail })
	if d.DisplayTiles != 0 || en.tilesReady != 6 {
		t.Fatalf("finished: %+v, %d ready", d, en.tilesReady)
	}
}

// A receiver of an older build never asks again for a picture it has: it gets none before all are there.
func TestShadowDetailPartsOnlyForThoseWhoAsk(t *testing.T) {
	a, e, _ := partsSource(t)
	(&shadowSourceTicker{s: a, job: e, key: "k"}).Part(44100, 420, bytes.Repeat([]byte{200, 100, 50}, 2048))
	get := func(q string) (v shadowDisplayAsset) {
		t.Helper()
		r := httptest.NewRequest("GET", "/peer/decks/1/display?key="+partsKey+q, nil)
		r.SetPathValue("n", "1")
		w := httptest.NewRecorder()
		a.peerDisplayGet(w, r)
		if w.Code != 200 {
			t.Fatalf("display%s: %d %s", q, w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := get(""); v.Part != nil || v.Waveform != nil || !v.DetailPending {
		t.Fatalf("an older receiver: %+v", v)
	}
	if v := get("&part=1"); v.Part == nil || len(v.Part.Bands) != 3*2048 || math.Abs(v.Part.SamplesPerBin-420) > 1e-6 {
		t.Fatalf("a receiver that asks: %v", v.Part != nil)
	}
}

// The worker takes a quarter of its core beside a deck that plays, a tenth beside one that loads its track, and four
// fifths while none does.
func TestShadowSourceWorksFasterWhileNoDeckPlays(t *testing.T) {
	a, _, _ := partsSource(t)
	share := func(set func(*deckState)) float64 {
		a.shadow.mu.Lock()
		a.shadow.own = []deckState{{Deck: 1, Key: partsKey, Path: "/p.m4a"}, {Deck: 3}}
		set(&a.shadow.own[1])
		a.shadow.mu.Unlock()
		burst, rest := a.shadow.sourcePace()
		return float64(burst) / float64(burst+rest)
	}
	idle, playing, loading := share(func(*deckState) {}), share(func(d *deckState) { d.Playing = true }), share(func(d *deckState) { d.SongLoading = true })
	if idle < 0.75 || playing > 0.25 || loading > 0.1 {
		t.Fatalf("the worker's share of its core: %.2f with resting decks, %.2f beside a playing one, %.2f beside a loading one", idle, playing, loading)
	}
}
