package webui

import (
	"testing"
	"time"
)

// The song's length as its analysis writes it may be another than the deck said while it was new. Engine's waveform is refused then, also the
// one the source keeps: the song is drawn from the file as before, and its title, grid and cues do not go with the picture.
func TestSourcesKeptWaveformOfAnotherLength(t *testing.T) {
	h := newHookDir(t)
	a, d, _ := waveSource(t)
	h.wave(d.Path, songWave(d.Path))
	if v, _ := askSource(t, a, d, "&part=1&engine=1"); v.Engine == nil {
		t.Fatalf("Engine's waveform: %+v", v)
	}
	c := &a.shadow.sourceDisplay
	c.mu.Lock()
	row := c.entries[stableTrackKey(d.Key)]
	analysed := *row.asset
	analysed.provisional, analysed.DetailPending, analysed.DurationMS = false, false, waveSec*1000+400
	analysed.Overview.SamplesPerBin = analysed.DurationMS / 1000 * waveRate / float64(len(analysed.Overview.Bands)/3)
	row.asset = &analysed
	c.mu.Unlock()
	v, _ := askSource(t, a, d, "&part=1&engine=1")
	if v.Engine != nil || v.Title != "New Song" {
		t.Fatalf("a picture of another length: %+v", v)
	}
}

// The player's Engine has a waveform of another length than the library on the drive says: the lane has the picture that the drive's owner
// makes of the file, as before, and does not stay empty.
func TestPlayersWaveformOfAnotherLength(t *testing.T) {
	h := newHookDir(t)
	a, d, srv := waveSource(t)
	a.shadow.own[0].Path, a.shadow.own[0].Key = "", ""
	b := receiverOf(t, srv)
	p := peerDeck{deckState: sent(d), ip: "127.0.0.1", at: time.Now()}
	p.Key, p.local = "local-1", d.Path
	b.shadow.peerDecks = map[int]peerDeck{1: p}
	b.shadow.peerLocal = map[string]peerLocalFile{p.Net: {key: p.Key, file: d.Path}}
	b.shadow.peerDecks[1] = peerDeck{deckState: deckState{Deck: 1, Net: p.Net}, ip: p.ip, at: time.Now()}
	w := songWave("")
	w.blocks += 105
	h.wave(d.Net, w)
	slot := &shadowDisplayEntry{}
	b.shadow.display.entries = map[string]*shadowDisplayEntry{"x": slot}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		b.fetchShadowDisplay(p, "x", slot)
		b.shadow.display.mu.Lock()
		slot = b.shadow.display.entries["x"]
		b.shadow.display.mu.Unlock()
		if slot.asset != nil && slot.asset.Engine != nil {
			t.Fatal("a picture of another length")
		}
		if slot.asset != nil && slot.asset.DetailSource == "source-envelope" && !slot.asset.DetailPending {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the lane stays without a waveform: %+v", slot.asset)
		}
	}
}
