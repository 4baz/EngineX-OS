package webui

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"math"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/testfixture"
	"github.com/Cd1s/EngineX-OS/pkg/bridge"
	"github.com/Cd1s/EngineX-OS/pkg/bridge/bridgetest"
	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"github.com/Cd1s/EngineX-OS/pkg/prolink"
	"github.com/Cd1s/EngineX-OS/pkg/rbstate"
	"github.com/Cd1s/EngineX-OS/pkg/rekordbox"
)

func TestPort2RekordboxLinkAnalysisMatchesBridge(t *testing.T) {
	for _, format := range []string{"mp3", "mp3 info", "aac"} {
		t.Run(format, func(t *testing.T) { p2AssertLinkMatchesBridge(t, format) })
	}
}

// p2Stick is a stick as rb-bridge leaves it after its background import, with the bridge's own
// direct read (OnDemandBuilder, the path a deck waiting for one track takes) of the same row.
type p2Stick struct {
	root, rel string
	file      []byte
	want      [][]byte // the imported row: trackData, overviewWaveFormData, beatData, quickCues, loops
	analysed  int
	direct    rbstate.Perf
}

func p2Import(t *testing.T, format string) p2Stick {
	t.Helper()
	root := t.TempDir()
	var file []byte
	rel := testfixture.LargeTrackPath(1)
	if format == "aac" {
		rel, file = testfixture.AACExport(t, root), testfixture.AACWithPriming()
	} else {
		testfixture.LargeExport(t, root, 1)
		file = testfixture.MP3WithLAMETag()
		if format == "mp3 info" {
			copy(file[36:], "Info")
		}
		file = append(file, bytes.Repeat(file[417:834], 100)...)
		binary.BigEndian.PutUint32(file[44:], 102)
		binary.BigEndian.PutUint32(file[48:], uint32(len(file)))
		testfixture.Write(t, root, rel, file)
	}
	bridgetest.Import(t, root)

	db, err := sql.Open("sqlite", filepath.Join(root, "Engine Library/Database2", "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	want := make([][]byte, 5)
	var analysed int
	var locked sql.NullBool
	err = db.QueryRow(`SELECT p.trackData,p.overviewWaveFormData,p.beatData,p.quickCues,p.loops,t.isAnalyzed,t.isBeatGridLocked
		FROM Track t JOIN PerformanceData p ON p.trackId=t.id WHERE t.pdbImportKey=1`).
		Scan(&want[0], &want[1], &want[2], &want[3], &want[4], &analysed, &locked)
	if err != nil || analysed != 1 || locked.Bool || len(want[2]) == 0 || len(want[3]) == 0 {
		_ = db.Close()
		t.Fatalf("bridge row: %v analysed=%d locked=%v", err, analysed, locked)
	}
	var id int64
	var enginePath string
	var key, length sql.NullInt64
	var bpm sql.NullFloat64
	err = db.QueryRow(`SELECT id,path,key,bpmAnalyzed,length FROM Track WHERE pdbImportKey=1`).Scan(&id, &enginePath, &key, &bpm, &length)
	_ = db.Close()
	if err != nil {
		t.Fatalf("bridge row facts: %v", err)
	}
	req := bridge.OnDemandRequest{Mount: root, EnginePath: enginePath, EngineID: id, EngineKey: -1, EngineBPM: bpm.Float64, EngineLen: int(length.Int64)}
	if key.Valid {
		req.EngineKey = int(key.Int64)
	}
	res, err := bridge.NewOnDemandBuilder().Build(context.Background(), req)
	if err != nil {
		t.Fatalf("bridge direct read: %v", err)
	}
	direct, err := rbstate.DecodePerf(res.RBXA1)
	if err != nil || len(direct.Beats) == 0 {
		t.Fatalf("bridge direct read: %v, %d beat bytes", err, len(direct.Beats))
	}
	return p2Stick{root: root, rel: rel, file: file, want: want, analysed: analysed, direct: direct}
}

func p2AssertLinkMatchesBridge(t *testing.T, format string) {
	t.Helper()
	s := p2Import(t, format)
	root, rel, file, want, analysed := s.root, s.rel, s.file, s.want, s.analysed

	lib, err := rekordbox.ReadPDB(filepath.Join(root, "PIONEER/rekordbox/export.pdb"))
	if err != nil {
		t.Fatal(err)
	}
	a := &rekordbox.Analysis{}
	for _, raw := range [][]byte{testfixture.DAT(), testfixture.EXT(), testfixture.EX2()} {
		part, err := rekordbox.ParseAnalysis(raw)
		if err != nil {
			t.Fatal(err)
		}
		a.Merge(part)
	}
	var one rekordbox.Track
	for _, tr := range lib.Tracks {
		if tr.ID == 1 {
			one = tr
		}
	}
	paths := map[uint32]string{1: "/" + rel}
	e := newRbxEnv(t, paths)
	nfs := &prolink.NFSServer{Root: root}
	if err := nfs.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nfs.Close)
	oldExport := rbxExport
	t.Cleanup(func() { rbxExport = oldExport })
	rbxExport = "/C/"
	rbxNFS = func(ip net.IP) *prolink.NFSClient {
		return &prolink.NFSClient{IP: ip, Portmap: nfs.PortmapPort(), Timeout: time.Second}
	}
	prefix, audio, err := rbxNFS(net.IPv4(127, 0, 0, 1)).FetchPrefix(t.Context(), rbxExport, paths[1], 32<<10)
	if err != nil || audio.Size != uint32(len(file)) || !bytes.Equal(prefix, file[:32<<10]) {
		t.Fatalf("NFS prefix: %d of %d bytes: %v", len(prefix), len(file), err)
	}
	link := rb7Link{fakeRbxLink{paths}, one, a, map[string][]byte{"DAT": testfixture.DAT(), "EXT": testfixture.EXT(), "2EX": testfixture.EX2()}}
	dialRekordbox = func(context.Context, net.IP, byte) (rbxLink, error) { return link, nil }
	old := rbxAnalysisDir
	rbxAnalysisDir = t.TempDir()
	t.Cleanup(func() { rbxAnalysisDir = old })
	t.Cleanup(rbxAnalysisJobs.Wait)
	ids, _ := e.trackIDs(t, "Tracks")
	b, err := os.ReadFile(rbxAnalysisPath(ids["First"]))
	if err != nil {
		t.Fatalf("analysis not ready: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rbxAnalysisDir, ".loading")); err != nil {
		t.Fatalf("analysis hook not enabled: %v", err)
	}
	if b[len(b)-1] != byte(analysed) {
		t.Errorf("Link analysed flag %d differs from bridge %d", b[len(b)-1], analysed)
	}
	got := rbxBlobs(b)
	if len(got) != 5 {
		t.Fatalf("analysis blobs: %d", len(got))
	}
	for i, name := range []string{"trackData", "overviewWaveFormData", "beatData", "quickCues", "loops"} {
		exp := want[i]
		if i == 2 {
			// The Link answers while the deck waits: the exact source grid, byte for byte what the
			// bridge's own direct read gives. Rules 9 fitting is the background import's
			// (TestPort2BackgroundImportFitsTheGridTheLinkKeepsExact).
			exp = s.direct.Beats
		}
		if !bytes.Equal(got[i], exp) {
			t.Errorf("%s differs: got %d bytes, bridge %d", name, len(got[i]), len(exp))
		}
	}
	replay, err := os.ReadFile(rbxAnalysisPath(ids["First"]) + ".perf")
	if err != nil {
		t.Fatal(err)
	}
	expectedReplay, err := perfFromBlobs(one.BPM, want[0], s.direct.Beats, want[1])
	if err != nil || !bytes.Equal(replay, expectedReplay) {
		t.Fatalf("download replay differs: %v", err)
	}
}

// The same stick's background import still applies Rules 9: its row holds the fitted grid, with
// fewer anchors than the exact grid the direct read (and the Link) gives for the same beats, and
// no beat moved further than the conversion's own tolerance for this fixture.
func TestPort2BackgroundImportFitsTheGridTheLinkKeepsExact(t *testing.T) {
	for _, format := range []string{"mp3", "mp3 info", "aac"} {
		t.Run(format, func(t *testing.T) {
			s := p2Import(t, format)
			sr, fitted := p2Markers(t, s.want[2])
			_, exact := p2Markers(t, s.direct.Beats)
			if len(fitted) < 2 || len(exact) < 2 || len(fitted) >= len(exact) {
				t.Fatalf("background row has %d anchors, the exact grid %d: no Rules 9 fit", len(fitted), len(exact))
			}
			if fitted[0].beat != exact[0].beat || fitted[len(fitted)-1].beat != exact[len(exact)-1].beat {
				t.Fatalf("grids cover different beats: fitted %d..%d, exact %d..%d",
					fitted[0].beat, fitted[len(fitted)-1].beat, exact[0].beat, exact[len(exact)-1].beat)
			}
			worst := 0.0
			for _, m := range exact {
				worst = math.Max(worst, math.Abs(p2Position(fitted, m.beat)-m.position)*1000/sr)
			}
			t.Logf("%s: %d anchors fitted from %d exact, worst beat shift %.4f ms", format, len(fitted), len(exact), worst)
			if worst > p2FitToleranceMS {
				t.Fatalf("a fitted beat moved %.4f ms (> %.1f ms)", worst, p2FitToleranceMS)
			}
		})
	}
}

// p2FitToleranceMS is the PQTZ millisecond-floor tolerance of the constant-grid collapse
// (pkg/enginedb/performance.go); the fixture's grid is constant 4/4.
const p2FitToleranceMS = 0.6

type p2Marker struct {
	position float64
	beat     int64
}

// p2Markers reads the default grid of an Engine beatData blob.
func p2Markers(t *testing.T, blob []byte) (float64, []p2Marker) {
	t.Helper()
	raw, err := enginedb.QUncompress(blob, 1<<20)
	if err != nil || len(raw) < 25 {
		t.Fatalf("beatData: %v, %d bytes", err, len(raw))
	}
	sr := math.Float64frombits(binary.BigEndian.Uint64(raw))
	n := int(binary.BigEndian.Uint64(raw[17:]))
	if sr <= 0 || n < 0 || len(raw) < 25+24*n {
		t.Fatalf("beatData header: rate %v, %d markers in %d bytes", sr, n, len(raw))
	}
	out := make([]p2Marker, n)
	for i := range out {
		o := 25 + 24*i
		out[i] = p2Marker{math.Float64frombits(binary.LittleEndian.Uint64(raw[o:])), int64(binary.LittleEndian.Uint64(raw[o+8:]))}
	}
	return sr, out
}

// p2Position interpolates a beat's sample position between the grid's anchors.
func p2Position(m []p2Marker, beat int64) float64 {
	for i := 0; i+1 < len(m); i++ {
		if beat <= m[i+1].beat {
			return m[i].position + float64(beat-m[i].beat)*(m[i+1].position-m[i].position)/float64(m[i+1].beat-m[i].beat)
		}
	}
	return math.NaN()
}
