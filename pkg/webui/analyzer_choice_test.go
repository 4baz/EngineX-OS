package webui

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/testlibrary"
	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
	"github.com/Cd1s/EngineX-OS/pkg/resourceguard"
)

// writeBarredWAV writes a 16-bit mono 44.1 kHz WAV of the barred test track used by the
// BeatGridX tests: 128 BPM, first downbeat at 0.45 s.
func writeBarredWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	a := synthBarredTestTrack(44100, 128.0, 0.45, seconds)
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+2*len(a.Samples)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint32(44100))
	binary.Write(&b, binary.LittleEndian, uint32(44100*2))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(2*len(a.Samples)))
	for _, v := range a.Samples {
		iv := int(math.Round(float64(v) * 32767))
		iv = max(-32768, min(32767, iv))
		binary.Write(&b, binary.LittleEndian, int16(iv))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

type analyzerHarness struct {
	t    *testing.T
	srv  *httptest.Server
	jobs *Jobs
	lib  *analyzer.Library
	db   *sql.DB
	root string
}

func newAnalyzerHarness(t *testing.T) *analyzerHarness {
	t.Helper()
	mdb, root, db := testlibrary.Create(t)
	lib, err := analyzer.OpenLibrary(mdb)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	j := NewJobs(Pipeline{Guard: resourceguard.New(resourceguard.Config{Disabled: true}), Library: lib})
	t.Cleanup(j.Close)
	s := New(Config{AccessToken: "test", UIDir: t.TempDir(), StateDir: t.TempDir()}, j)
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return &analyzerHarness{t: t, srv: srv, jobs: j, lib: lib, db: db, root: root}
}

func (h *analyzerHarness) setAnalyzer(name string) {
	h.t.Helper()
	if code, v := uiPost(h.t, h.srv.URL, "analyzer="+name); code != 200 || v.Analyzer != name {
		h.t.Fatalf("set analyzer %s: %d %+v", name, code, v)
	}
}

func (h *analyzerHarness) run(body map[string]any) libraryAnalyzeStatus {
	h.t.Helper()
	b, _ := json.Marshal(body)
	resp, err := h.srv.Client().Post(h.srv.URL+libraryAnalyzeRoute, "application/json", bytes.NewReader(b))
	if err != nil {
		h.t.Fatal(err)
	}
	var queued libraryAnalyzeStatus
	json.NewDecoder(resp.Body).Decode(&queued)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted || queued.ID == "" {
		h.t.Fatalf("queue response %d %+v", resp.StatusCode, queued)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		resp, err := h.srv.Client().Get(h.srv.URL + libraryAnalyzeRoute + "/" + queued.ID)
		if err != nil {
			h.t.Fatal(err)
		}
		var st libraryAnalyzeStatus
		json.NewDecoder(resp.Body).Decode(&st)
		resp.Body.Close()
		switch st.State {
		case "done", "done-with-errors", "error", "canceled":
			return st
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("job timeout: %+v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// importAnalyzed puts a file into the library as a track that Engine (or rekordbox) already analyzed.
func (h *analyzerHarness) importTrack(rel, playlist string) string {
	h.t.Helper()
	path := filepath.Join(h.root, filepath.FromSlash(rel))
	writeBarredWAV(h.t, path, 12)
	_, res, err := analyzer.AnalyzeFile(path, analyzer.Options{})
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.lib.Import(context.Background(), analyzer.Import{Path: path, Playlist: playlist, Result: res}); err != nil {
		h.t.Fatal(err)
	}
	return path
}

// rowDigest is a digest of every Track and PerformanceData column of one track path.
func (h *analyzerHarness) rowDigest(enginePath string) string {
	h.t.Helper()
	sum := sha256.New()
	for _, q := range []string{`SELECT * FROM Track WHERE path=?`, `SELECT p.* FROM PerformanceData p JOIN Track t ON t.id=p.trackId WHERE t.path=?`} {
		rows, err := h.db.Query(q, enginePath)
		if err != nil {
			h.t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				h.t.Fatal(err)
			}
			fmt.Fprintf(sum, "%q|", vals)
		}
		rows.Close()
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}

func (h *analyzerHarness) blobs(enginePath string) (track, overview, beats []byte, key int, bpm float64) {
	h.t.Helper()
	err := h.db.QueryRow(`SELECT p.trackData,p.overviewWaveFormData,p.beatData,t.key,t.bpmAnalyzed FROM Track t JOIN PerformanceData p ON p.trackId=t.id WHERE t.path=?`, enginePath).Scan(&track, &overview, &beats, &key, &bpm)
	if err != nil {
		h.t.Fatal(err)
	}
	return
}

// The analyzer is one setting: the deck and the Web Console read and write the same value.
func TestAnalyzerSettingDefaultPersistsAndIsShared(t *testing.T) {
	dir := t.TempDir()
	jobs := NewJobs(Pipeline{})
	defer jobs.Close()
	ui := New(Config{AccessToken: "c", UIDir: dir, StateDir: t.TempDir()}, jobs)
	srv := httptest.NewServer(ui)
	defer srv.Close()
	if v := ui.loadUI(); v.Analyzer != "beatgridx" || !jobs.beatGridXSelected() {
		t.Fatalf("default must be BeatGridX: %+v", v)
	}
	code, v := uiPost(t, srv.URL, "analyzer=engine")
	if code != 200 || v.Analyzer != "engine" || v.AIBeatgrid || jobs.beatGridXSelected() {
		t.Fatalf("engine: %d %+v", code, v)
	}
	// The same value the deck reads from settings.conf (ai_beatgrid) carries the choice.
	if b, _ := os.ReadFile(filepath.Join(dir, "settings.conf")); !strings.Contains(string(b), "\nai_beatgrid=0\n") {
		t.Fatalf("settings.conf: %q", b)
	}
	if v := ui.loadUI(); v.Analyzer != "engine" || jobs.beatGridXSelected() {
		t.Fatalf("reload: %+v", v)
	}
	// The older aiBeatgrid parameter writes the same value.
	if code, v := uiPost(t, srv.URL, "aiBeatgrid=1"); code != 200 || v.Analyzer != "beatgridx" || !jobs.beatGridXSelected() {
		t.Fatalf("aiBeatgrid=1: %d %+v", code, v)
	}
	if code, _ := uiPost(t, srv.URL, "analyzer=auto"); code != 400 {
		t.Fatalf("bad value: %d", code)
	}
}

// Four languages for the console strings, and the old two-state switch is gone.
func TestAnalyzerConsoleStringsInFourLanguages(t *testing.T) {
	b, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if strings.Contains(html, `data-toggle="aiBeatgrid"`) || strings.Contains(html, "tAIGrid") {
		t.Fatal("the AI Beatgrid switch must be replaced by the Analysis engine choice")
	}
	if !strings.Contains(html, `id="analyzer"`) || !strings.Contains(html, "analyzer:$('analyzer').value") {
		t.Fatal("console has no analyzer select wired to the shared setting")
	}
	entry := regexp.MustCompile(`(?m)^(\w+):\[((?:'(?:\\'|[^'])*'(?:,)?){4})\],?$`)
	found := map[string][]string{}
	for _, m := range entry.FindAllStringSubmatch(html, -1) {
		found[m[1]] = regexp.MustCompile(`'((?:\\'|[^'])*)'`).FindAllString(m[2], -1)
	}
	for _, k := range []string{"tAnalyzer", "sAnalyzer", "analyzerBGX", "analyzerEngine", "analyzePlaylistHint", "analyzePlaylistPh", "analyzePlaylistStart", "analyzePlaylistRequired", "analyzeSkippedNote"} {
		v := found[k]
		if len(v) != 4 {
			t.Fatalf("%s has %d languages", k, len(v))
		}
		for i, s := range v {
			if len(s) <= 2 {
				t.Fatalf("%s language %d is empty", k, i)
			}
		}
	}
	if found["tAnalyzer"][0] != "'Analysis engine'" || !strings.Contains(found["tAnalyzer"][1], "分析引擎") || !strings.Contains(found["tAnalyzer"][3], "Motor de análisis") {
		t.Fatalf("title strings: %v", found["tAnalyzer"])
	}
}

// #290 with BeatGridX selected: BeatGridX's grid and BPM, the import path's key and waveform.
func TestFolderAnalyzeBeatGridXModeCommitsBeatGridXGrid(t *testing.T) {
	h := newAnalyzerHarness(t)
	path := filepath.Join(h.root, "Crate", "barred.wav")
	writeBarredWAV(t, path, 24)
	st := h.run(map[string]any{"path": filepath.Dir(path)})
	if st.State != "done" || st.Analyzed != 1 || st.Analyzer != "beatgridx" {
		t.Fatalf("job: %+v", st)
	}
	track, overview, beats, _, bpm := h.blobs("../Crate/barred.wav")
	_, bgx, err := h.jobs.analyzeFile(path, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	wt, wo, wb, err := analyzer.PerformanceBlobs(bgx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beats, wb) || !bytes.Equal(track, wt) || !bytes.Equal(overview, wo) {
		t.Fatal("committed blobs differ from the BeatGridX single-pass analysis")
	}
	if math.Abs(bpm-bgx.BPM) > 0.001 || math.Abs(bpm-128) > 0.2 {
		t.Fatalf("bpmAnalyzed=%.3f, BeatGridX=%.3f", bpm, bgx.BPM)
	}
	_, dsp, err := analyzer.AnalyzeFile(path, analyzer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	_, _, engineBeats, err := analyzer.PerformanceBlobs(dsp)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(beats, engineBeats) {
		t.Fatal("BeatGridX mode committed the older analyzer's grid")
	}
}

// With Engine selected #290 behaves exactly as before.
func TestFolderAnalyzeEngineModeKeepsTodaysOutput(t *testing.T) {
	h := newAnalyzerHarness(t)
	h.setAnalyzer("engine")
	path := filepath.Join(h.root, "Crate", "barred.wav")
	writeBarredWAV(t, path, 24)
	st := h.run(map[string]any{"path": filepath.Dir(path)})
	if st.State != "done" || st.Analyzed != 1 || st.Analyzer != "engine" {
		t.Fatalf("job: %+v", st)
	}
	track, overview, beats, _, _ := h.blobs("../Crate/barred.wav")
	_, dsp, err := analyzer.AnalyzeFile(path, analyzer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	wt, wo, wb, _ := analyzer.PerformanceBlobs(dsp)
	if !bytes.Equal(beats, wb) || !bytes.Equal(track, wt) || !bytes.Equal(overview, wo) {
		t.Fatal("Engine mode no longer commits today's analyzer output")
	}
}

// Already-analyzed, rekordbox and locked rows stay byte-identical in both modes, and switching the
// setting re-analyzes nothing.
func TestAnalyzeNeverTouchesAnalyzedRekordboxOrLockedRows(t *testing.T) {
	h := newAnalyzerHarness(t)
	engineRow := h.importTrack("Crate/engine.wav", "Imported")
	rbRow := h.importTrack("Crate/rekordbox.wav", "Imported")
	lockedRow := h.importTrack("Crate/locked.wav", "Imported")
	// rekordbox export: grid and BPM from the export; Engine's isAnalyzed flag is not set.
	if _, err := h.db.Exec(`UPDATE Track SET isAnalyzed=0,pdbImportKey=5 WHERE path='../Crate/rekordbox.wav'`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE Track SET isBeatGridLocked=1,bpm=101,bpmAnalyzed=101.25 WHERE path='../Crate/locked.wav'`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE PerformanceData SET quickCues=?,loops=? WHERE trackId=(SELECT id FROM Track WHERE path='../Crate/locked.wav')`, []byte("cue"), []byte("loop")); err != nil {
		t.Fatal(err)
	}
	paths := []string{"../Crate/engine.wav", "../Crate/rekordbox.wav", "../Crate/locked.wav"}
	before := map[string]string{}
	for _, p := range paths {
		before[p] = h.rowDigest(p)
	}
	for _, mode := range []string{"beatgridx", "engine", "beatgridx"} {
		h.setAnalyzer(mode)
		st := h.run(map[string]any{"path": filepath.Join(h.root, "Crate")})
		if st.State != "done" || st.Analyzed != 0 {
			t.Fatalf("%s job: %+v", mode, st)
		}
		for _, p := range paths {
			if got := h.rowDigest(p); got != before[p] {
				t.Fatalf("%s mode changed %s", mode, p)
			}
		}
	}
	_, _, _ = engineRow, rbRow, lockedRow
}

// One-click playlist Analyze: only the never-analyzed tracks, streaming rows reported, nothing else touched.
func TestPlaylistAnalyzePicksOnlyNeverAnalyzedTracks(t *testing.T) {
	h := newAnalyzerHarness(t)
	h.importTrack("Set/new1.wav", "Friday")
	h.importTrack("Set/new2.wav", "Friday")
	h.importTrack("Set/old.wav", "Friday")
	h.importTrack("Set/stream.wav", "Friday")
	h.importTrack("Set/outside.wav", "Other")
	for _, p := range []string{"new1", "new2", "stream", "outside"} {
		if _, err := h.db.Exec(`UPDATE Track SET isAnalyzed=0 WHERE path=?`, "../Set/"+p+".wav"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.db.Exec(`UPDATE Track SET path='streaming://tidal/9' WHERE path='../Set/stream.wav'`); err != nil {
		t.Fatal(err)
	}
	keepOld, keepOutside := h.rowDigest("../Set/old.wav"), h.rowDigest("../Set/outside.wav")
	keepStream := h.rowDigest("streaming://tidal/9")
	st := h.run(map[string]any{"path": h.root, "playlist": "friday"})
	if st.State != "done" || st.Total != 2 || st.Analyzed != 2 || st.Unreachable != 1 || st.Note == "" || st.Analyzer != "beatgridx" {
		t.Fatalf("playlist job: %+v", st)
	}
	for _, p := range []string{"new1", "new2"} {
		var analyzed int
		var beats []byte
		if err := h.db.QueryRow(`SELECT t.isAnalyzed,p.beatData FROM Track t JOIN PerformanceData p ON p.trackId=t.id WHERE t.path=?`, "../Set/"+p+".wav").Scan(&analyzed, &beats); err != nil || analyzed != 1 || len(beats) == 0 {
			t.Fatalf("%s not analyzed: %d %d %v", p, analyzed, len(beats), err)
		}
	}
	if h.rowDigest("../Set/old.wav") != keepOld || h.rowDigest("../Set/outside.wav") != keepOutside || h.rowDigest("streaming://tidal/9") != keepStream {
		t.Fatal("playlist Analyze touched a row outside the never-analyzed tracks of the playlist")
	}
	if st := h.run(map[string]any{"path": h.root, "playlist": "No such list"}); st.State != "error" {
		t.Fatalf("unknown playlist: %+v", st)
	}
}

func inflateNative(t *testing.T, b []byte) []byte {
	t.Helper()
	r, err := zlib.NewReader(bytes.NewReader(b[4:]))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	if err != nil || uint32(len(raw)) != binary.BigEndian.Uint32(b[:4]) {
		t.Fatalf("qUncompress: %d bytes, header says %d, %v", len(raw), binary.BigEndian.Uint32(b[:4]), err)
	}
	return raw
}

// The single-track service returns blobs in Engine's format, whichever analyzer is selected.
func TestAnalyzeTrackNativeReturnsEngineFormatBlobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "barred.wav")
	writeBarredWAV(t, path, 24)
	j := NewJobs(Pipeline{})
	defer j.Close()
	var grids [2][]byte
	for i, on := range []bool{true, false} {
		j.aiBeatgrid = func() bool { return on }
		a, err := j.AnalyzeTrackNative(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if a.Analyzer != analyzerName(on) || a.SampleRate != 44100 || a.Duration < 23 || a.BPM <= 0 {
			t.Fatalf("scalars: %+v", a)
		}
		tr, ov, bt := inflateNative(t, a.TrackData), inflateNative(t, a.Overview), inflateNative(t, a.BeatData)
		if len(tr) != 68 || len(ov) != 3099 || len(bt) < 130 {
			t.Fatalf("blob lengths %d %d %d", len(tr), len(ov), len(bt))
		}
		if binary.BigEndian.Uint64(ov[:8]) != uint64(analyzer.OverviewEntries) || binary.BigEndian.Uint64(bt[17:25]) < 2 {
			t.Fatal("wrong byte order or entry count")
		}
		if math.Float64frombits(binary.BigEndian.Uint64(tr[:8])) != 44100 || binary.BigEndian.Uint64(tr[8:16]) != uint64(a.TotalSamples) {
			t.Fatal("trackData units")
		}
		grids[i] = a.BeatData
		if on && math.Abs(a.BPM-128) > 0.2 {
			t.Fatalf("BeatGridX BPM %.2f", a.BPM)
		}
	}
	if bytes.Equal(grids[0], grids[1]) {
		t.Fatal("both analyzers returned the same grid")
	}
}
