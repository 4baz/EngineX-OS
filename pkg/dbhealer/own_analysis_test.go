package dbhealer

import (
	"context"
	"encoding/hex"
	"math"
	"testing"

	"github.com/Cd1s/EngineX-OS/internal/testlibrary"
	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
	"github.com/Cd1s/EngineX-OS/pkg/beatgrid"
)

// engineBeats is beatData as the stock Engine 5.4.0 stored it for a 90 s track at 128 BPM (sandbox, 2026-12-22):
// zlib's own ending, nine bytes after the grids, uninitialised padding in the last marker.
const engineBeats = "0000008a789c7378dad1c000048e7eee5f40342303043081881ffa5f0efcf90f01471810e08bbb9fe301243ec39cc25a0af5313000006237234d"

// The grid data our analyzer makes for a 40 s track at 128 BPM with its first beat at sample 5000, as each compressor
// writes it. Released versions were built with different ones.
const (
	ownBeatsGo124 = "00000082789c7278dad1c0c0c0c0e068f56a018866648000261051f1fdd3813fff21209a010e14f6b6583b86336005a4eb03040000ffffdab71f82"
	ownBeatsGo127 = "00000082789c7278dad1c0c0c0c0e068f56a01886604110c0c0c4c20b2e2fba7037ffe4340345482818141616f8bb563388c870a48d7071800dab71f82"
	ownBeatsZlib  = "00000082789c7378dad1c000048e56af16806846060860021115df3f1df8f31f02a219e040616f8bb56338035640ba3e00dab71f82"
)

// clicks analyzes a synthetic track with our DSP analyzer, as Analyze Playlist did.
func clicks(t *testing.T, bpm float64) *analyzer.Result {
	t.Helper()
	const sr = 44100
	x := make([]float32, sr*40)
	period := 60 / bpm * sr
	for b := 0; ; b++ {
		at := int(9000 + float64(b)*period)
		if at+400 > len(x) {
			break
		}
		for i := 0; i < 400; i++ {
			x[at+i] = float32(0.8 * math.Sin(2*math.Pi*1800*float64(i)/sr) * math.Exp(-float64(i)/90))
		}
	}
	res, err := analyzer.Analyze(&analyzer.Audio{Samples: x, SampleRate: sr, Channels: 1}, analyzer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func blobs(t *testing.T, r *analyzer.Result) (track, overview, beats []byte) {
	t.Helper()
	track, overview, beats, err := analyzer.PerformanceBlobs(r)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestOwnDSPAnalysisMark(t *testing.T) {
	for _, bpm := range []float64{87, 118.4, 128, 174} {
		r := clicks(t, bpm)
		track, overview, beats := blobs(t, r)
		if !ownDSPAnalysis(track, overview, beats, r.BPM) {
			t.Fatalf("%.1f BPM: our own analysis is not recognized (%+v)", bpm, r.Beatgrid)
		}
		if ownDSPAnalysis(track, overview, beats, r.BPM+0.5) {
			t.Fatal("a grid that is not the BPM's")
		}
		stock, _ := hex.DecodeString(engineBeats)
		if ownDSPAnalysis(track, overview, stock, 128) {
			t.Fatal("Engine's grid taken for ours")
		}
		if raw, err := DecodeQCompress(stock); err != nil || len(raw) != 138 || ownDSPAnalysis(track, overview, EncodeQCompress(raw), 128) {
			t.Fatalf("Engine's grid re-encoded by one of our repairs taken for ours (%v)", err)
		}
		// The same track analyzed by BeatGridX: a choice of the DJ's, not a wrong grid.
		sr := float64(r.SampleRate)
		g := beatgrid.Grid{Mode: "constant", BPM: r.BPM}
		p := 60 / r.BPM
		first := math.Floor((0-r.FirstBeat)/p) - 4
		last := math.Ceil((r.Duration-r.FirstBeat)/p) + 1
		g.Markers = []beatgrid.Marker{{Time: r.FirstBeat + first*p, Beat: int64(first)}, {Time: r.FirstBeat + last*p, Beat: int64(last)}}
		bgx := *r
		bgx.Beatgrid = g.BeatMarkers(int(sr))
		if track, overview, beats := blobs(t, &bgx); ownDSPAnalysis(track, overview, beats, r.BPM) {
			t.Fatal("a BeatGridX grid taken for the DSP analyzer's")
		}
	}
}

// The mark does not depend on the Go version of the build that wrote the row.
func TestOwnDSPAnalysisMarkAcrossGoVersions(t *testing.T) {
	track, overview, _ := blobs(t, clicks(t, 128))
	for name, want := range map[string]bool{ownBeatsGo124: true, ownBeatsGo127: true, ownBeatsZlib: false} {
		b, err := hex.DecodeString(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := ownDSPAnalysis(track, overview, b, 128); got != want {
			t.Errorf("%s...: %v, want %v", name[:24], got, want)
		}
	}
	raw, err := DecodeQCompress(track)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{EncodeQCompress(raw), EncodeQCompress(raw[:44])} {
		if !goDeflated(b) {
			t.Errorf("this Go version ends its streams differently: %x", b)
		}
	}
}

// A mount gives the tracks we spoiled back to Engine, once, and touches no other.
func TestMountGivesOwnAnalysesBack(t *testing.T) {
	_, mount, db := testlibrary.Create(t)
	r := clicks(t, 118.4)
	track, overview, beats := blobs(t, r)
	stock, _ := hex.DecodeString(engineBeats)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("DELETE FROM Track")
	noCues := quickCuesBlobs(-1, false)
	freeLoops := append([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0}, make([]byte, 22)...)
	setLoops := append([]byte(nil), freeLoops...)
	setLoops[8+1+16], setLoops[8+1+17] = 1, 1
	type row struct {
		name  string
		track string // more columns of Track
		perf  string // and of PerformanceData
		cues  []byte
		loops []byte
		beats []byte
		back  bool
	}
	rows := []row{
		{name: "ours", back: true},
		{name: "ours, loaded once", cues: noCues, loops: freeLoops, back: true},
		{name: "ours, import key 0", track: ",pdbImportKey=0", back: true},
		{name: "ours, tagged key", track: ",key=(key+5)%24", back: true},
		{name: "engine", beats: stock},
		{name: "rekordbox", track: ",pdbImportKey=77"},
		{name: "locked grid", track: ",isBeatGridLocked=1"},
		{name: "third party", perf: ",thirdPartySourceId=3"},
		{name: "load loop", perf: ",activeOnLoadLoops=1"},
		{name: "hot cue", cues: quickCuesBlobs(44100, false)},
		{name: "moved main cue", cues: quickCuesBlobs(-1, true)},
		{name: "saved loop", loops: setLoops},
		{name: "damaged cues", cues: []byte{0, 0, 0, 9, 1}},
		{name: "download", track: ",comment='[FLAC] 16-bit/44100 Hz'"},
		{name: "download mp3", track: ",comment='320 MP3 44100 Hz; FLAC unavailable'"},
		{name: "never analyzed", track: ",isAnalyzed=0"},
	}
	for i, c := range rows {
		id := i + 1
		if c.beats == nil {
			c.beats = beats
		}
		exec("INSERT INTO Track(id,path,title,isAnalyzed,bpm,bpmAnalyzed,key,length) VALUES(?,?,?,1,118,?,?,40)", id, "../"+c.name+".wav", c.name, r.BPM, int64(r.Key.EngineID))
		exec("INSERT INTO PerformanceData(trackId,trackData,overviewWaveFormData,beatData,quickCues,loops) VALUES(?,?,?,?,?,?) ON CONFLICT(trackId) DO UPDATE SET trackData=excluded.trackData,overviewWaveFormData=excluded.overviewWaveFormData,beatData=excluded.beatData,quickCues=excluded.quickCues,loops=excluded.loops",
			id, track, overview, c.beats, c.cues, c.loops)
		exec("UPDATE Track SET title=title"+c.track+" WHERE id=?", id)
		exec("UPDATE PerformanceData SET trackId=trackId"+c.perf+" WHERE trackId=?", id)
	}
	want := 0
	for _, c := range rows {
		if c.back {
			want++
		}
	}
	for pass := 0; pass < 2; pass++ {
		rep, err := HealMountDataOnlyContext(context.Background(), mount, 0)
		if err != nil {
			t.Fatal(err)
		}
		if rep.OwnAnalyses != want {
			t.Fatalf("pass %d gave back %d tracks, want %d", pass, rep.OwnAnalyses, want)
		}
		want = 0 // nothing is left for the next mount
	}
	for i, c := range rows {
		var analyzed, blobs int
		var bpm, key any
		if err := db.QueryRow("SELECT COALESCE(t.isAnalyzed,0),t.bpmAnalyzed,t.key,(p.trackData IS NOT NULL)+(p.overviewWaveFormData IS NOT NULL)+(p.beatData IS NOT NULL) FROM Track t JOIN PerformanceData p ON p.trackId=t.id WHERE t.id=?", i+1).Scan(&analyzed, &bpm, &key, &blobs); err != nil {
			t.Fatal(err)
		}
		if c.back {
			if analyzed != 0 || bpm != nil || blobs != 0 {
				t.Errorf("%s: not given back: analyzed=%d bpm=%v blobs=%d", c.name, analyzed, bpm, blobs)
			}
			if tagged := c.name == "ours, tagged key"; tagged != (key != nil) {
				t.Errorf("%s: key=%v", c.name, key)
			}
		} else if blobs != 3 || bpm == nil {
			t.Errorf("%s: touched: analyzed=%d bpm=%v blobs=%d", c.name, analyzed, bpm, blobs)
		}
	}
}

// quickCuesBlobs is quickCues with eight pads, the first at pos (-1: unset), and the main cue.
func quickCuesBlobs(pos float64, moved bool) []byte {
	raw := []byte{0, 0, 0, 0, 0, 0, 0, 8}
	for i := 0; i < 8; i++ {
		b := make([]byte, 13)
		putBEFloat(b[1:9], map[bool]float64{true: pos, false: -1}[i == 0])
		raw = append(raw, b...)
	}
	tail := make([]byte, 17)
	putBEFloat(tail[:8], 1000)
	putBEFloat(tail[9:], 1000)
	if moved {
		tail[8] = 1
	}
	return EncodeQCompress(append(raw, tail...))
}
