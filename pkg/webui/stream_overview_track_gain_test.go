package webui

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
)

// writeStreamGainWAV writes a 20 s 16-bit stereo club loop: kick, bass, hats and chords at drive dB, through a
// clipper at -0.2 dBFS (the "loud" master) or untouched (moderate and quiet), scaled by gain. Deterministic.
func writeStreamGainWAV(t *testing.T, path string, drive, gain float64) {
	t.Helper()
	const sr, seconds = 44100, 20
	n := sr * seconds
	b := make([]byte, 44+n*4)
	copy(b[0:4], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n*4))
	copy(b[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], sr)
	binary.LittleEndian.PutUint32(b[28:], sr*4)
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:40], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n*4))
	drv := math.Pow(10, drive/20)
	beat := 60.0 / 135
	for i := 0; i < n; i++ {
		ts := float64(i) / sr
		inBeat, inSixteenth := math.Mod(ts, beat), math.Mod(ts, beat/4)
		breakdown := ts >= 8 && ts < 12
		x := 0.0
		if !breakdown {
			x += math.Sin(2*math.Pi*(45*inBeat+4.2*(1-math.Exp(-inBeat/0.04)))) * math.Exp(-inBeat/0.18)
			x += 0.6 * math.Sin(2*math.Pi*55*ts) * (1 - math.Exp(-inBeat/0.12))
		}
		x += 0.25 * math.Exp(-inSixteenth/0.02) * (math.Sin(2*math.Pi*7300*ts) + math.Sin(2*math.Pi*9100*ts+1))
		for k, r := range []float64{1, 1.189, 1.498} {
			x += 0.15 * math.Sin(2*math.Pi*880*r*ts+float64(k))
		}
		y := x * drv
		if drive > 0 {
			y = math.Max(-0.977, math.Min(0.977, math.Tanh(1.5*y)/math.Tanh(1.5)))
		}
		v := int16(math.Round(math.Max(-1, math.Min(1, y*gain)) * 32767))
		binary.LittleEndian.PutUint16(b[44+i*4:], uint16(v))
		binary.LittleEndian.PutUint16(b[46+i*4:], uint16(v))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// streamGainRig is a Server with a data root (Engine's stream downloads) and a media root (drives whose libraries
// hold streamed rows), its own stream-overview directory and Track Gain sidecar directory.
type streamGainRig struct {
	s                  *Server
	dataRoot, media    string
	ovDir, loudnessDir string
}

func newStreamGainRig(t *testing.T) *streamGainRig {
	tmp := t.TempDir()
	r := &streamGainRig{dataRoot: filepath.Join(tmp, "data"), media: filepath.Join(tmp, "media"), ovDir: filepath.Join(tmp, "ov"), loudnessDir: filepath.Join(tmp, "loudness")}
	oldOv, oldLoud := streamOverviewDir, analyzer.LoudnessDir
	streamOverviewDir, analyzer.LoudnessDir = r.ovDir, r.loudnessDir
	t.Cleanup(func() { streamOverviewDir, analyzer.LoudnessDir = oldOv, oldLoud })
	r.s = New(Config{StateDir: filepath.Join(tmp, "state")}, nil)
	t.Cleanup(r.s.Close)
	r.s.shadow.dataRoot, r.s.shadow.mediaRoot = r.dataRoot, r.media
	return r
}

// streamTrack puts a streamed track where a deck has it: Engine's download /data/downloads/TIDAL/<sha>.wav and
// the row of the selected drive's library (its own uuid), whose overview column holds overview (nil: the
// stream-sync overview of the audio, as the OfflineAnalyzer swap or the stored-row fill leave it).
func (r *streamGainRig) streamTrack(t *testing.T, drive, uuid, sha string, id int64, drv, gain float64) (audio, lib string) {
	t.Helper()
	dl := filepath.Join(r.dataRoot, "downloads", "TIDAL")
	if err := os.MkdirAll(dl, 0o755); err != nil {
		t.Fatal(err)
	}
	audio = filepath.Join(dl, sha+".wav")
	writeStreamGainWAV(t, audio, drv, gain)
	lib = filepath.Join(r.media, drive, "Engine Library", "Database2", "m.db")
	writeStreamLib(t, lib, sha, fmt.Sprintf("streaming://TIDAL/Track/%d", id), 250, 2000)
	execLib(t, lib, `UPDATE Information SET uuid = ?`, uuid)
	return audio, lib
}

// runPass runs the stream-overview pass as stream-sync does for a load and waits for it to end.
func (r *streamGainRig) runPass(t *testing.T, id int64, audio string) *analyzer.OverviewPeaks {
	t.Helper()
	fp, err := analyzer.OverviewFileFingerprint(audio)
	if err != nil {
		t.Fatal(err)
	}
	r.s.enqueueStreamOverviewStep(id, "netease", audio, fmt.Sprintf("streaming://TIDAL/Track/%d", id), "stream")
	r.s.streamOvMu.Lock()
	q := r.s.streamOv
	r.s.streamOvMu.Unlock()
	deadline := time.Now().Add(60 * time.Second)
	for {
		q.mu.Lock()
		busy := q.running || len(q.pending) > 0
		q.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stream-overview pass did not end")
		}
		time.Sleep(20 * time.Millisecond)
	}
	ov, err := analyzer.ComputeOverviewPeaks(context.Background(), audio, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.ovDir, fp+".ov")); err != nil {
		t.Fatalf("no sidecar after the pass: %v", err)
	}
	return ov
}

// resolve is Track Gain's lookup of the row as a deck load does it.
func (r *streamGainRig) resolve(t *testing.T, lib, uuid string, id int64) trackGainFound {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: lib}).String()+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	return r.s.trackGainResolve(context.Background(), db, lib, trackGainKey{uuid, id}, r.s.trackGainRowFile(context.Background(), db, lib, id))
}

func wantMeasured(t *testing.T, name string, f trackGainFound, audio string) {
	t.Helper()
	want, err := analyzer.MeasureFileLoudness(audio, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.loud == nil || f.loud.Source != analyzer.LoudnessBS1770 || !f.loud.PeakKnown {
		t.Fatalf("%s: Track Gain has %+v, want the measured reading", name, f.loud)
	}
	// The sidecar stores 0.01 steps; the meter is Track Gain's own on the same samples.
	if math.Abs(f.loud.LUFS-want.LUFS) > 0.011 || math.Abs(f.loud.PeakDB-want.PeakDB) > 0.011 {
		t.Fatalf("%s: Track Gain reads %.3f LUFS / %.3f dBTP, its own measurement of the file is %.3f / %.3f", name, f.loud.LUFS, f.loud.PeakDB, want.LUFS, want.PeakDB)
	}
	if f.need {
		t.Fatalf("%s: Track Gain still queues a measurement", name)
	}
}

// Track Gain on Load takes a streamed track's level from Engine's row: from Track Gain's sidecar when it has a
// reading, else as an estimate from the row's overview, which holds the stream-sync overview. The overview's
// drawing fix scales a loud band to its own maximum, so those bytes are no level: reviews of 7c5087cc2 (every
// estimate moved, up to 31 dB) and e4479a8de (a side store keyed by the drawn bytes). The pass now measures the
// loudness of the audio it decodes with Track Gain's own meter and writes it for the row in Track Gain's sidecar:
// every streamed track it handled reads as measured (base values were the estimates -18.72 / -39.38 / -2.30), and
// the drawn bytes of the moderate and quiet tracks stay byte for byte those of 45920f89a (v5.4.0.4).
func TestStreamOverviewKeepsTheTrackGainEstimate(t *testing.T) {
	r := newStreamGainRig(t)
	for i, tc := range []struct {
		name    string
		drive   float64
		wantRaw string
	}{
		{"moderate", -9, streamGainRawModerate},
		{"quiet", -30, streamGainRawQuiet},
		{"loud", 14, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := int64(101 + i)
			uuid := "library-" + tc.name
			sha := fmt.Sprintf("%040x", 0xabc0+i)
			audio, lib := r.streamTrack(t, "USB-"+tc.name, uuid, sha, id, tc.drive, 1)
			ov := r.runPass(t, id, audio)
			execLib(t, lib, `UPDATE PerformanceData SET overviewWaveFormData = ? WHERE trackId = 1`, ov.Compressed)
			sum := sha256.Sum256(ov.Raw[:])
			if tc.wantRaw != "" && hex.EncodeToString(sum[:]) != tc.wantRaw {
				t.Errorf("drawn overview %x, 45920f89a wrote %s (a track within the grid keeps its bytes)", sum, tc.wantRaw)
			}
			wantMeasured(t, tc.name, r.resolve(t, lib, uuid, 1), audio)
		})
	}
}

// Two different loud tracks whose drawn (scaled) overviews are the same bytes each keep their own level: the
// reading is keyed by the library row, not by the drawing (re-check 2 of e4479a8de, finding 1).
func TestStreamOverviewLoudnessOfTwoTracksWithTheSameDrawing(t *testing.T) {
	r := newStreamGainRig(t)
	audioA, libA := r.streamTrack(t, "USB-A", "library-aaaa", fmt.Sprintf("%040x", 0xa1), 201, 14, 1)
	audioB, libB := r.streamTrack(t, "USB-B", "library-bbbb", fmt.Sprintf("%040x", 0xb2), 202, 14, 0.7)
	ovA := r.runPass(t, 201, audioA)
	r.runPass(t, 202, audioB)
	// Both rows hold the same drawn bytes (the collision), whatever B's own drawing is.
	execLib(t, libA, `UPDATE PerformanceData SET overviewWaveFormData = ? WHERE trackId = 1`, ovA.Compressed)
	execLib(t, libB, `UPDATE PerformanceData SET overviewWaveFormData = ? WHERE trackId = 1`, ovA.Compressed)
	fa, fb := r.resolve(t, libA, "library-aaaa", 1), r.resolve(t, libB, "library-bbbb", 1)
	wantMeasured(t, "A", fa, audioA)
	wantMeasured(t, "B", fb, audioB)
	if math.Abs(fa.loud.LUFS-fb.loud.LUFS) < 1 {
		t.Fatalf("A %.2f and B %.2f LUFS: B is 3 dB quieter", fa.loud.LUFS, fb.loud.LUFS)
	}
}

// A persisted row with a scaled overview keeps its level after any amount of churn: thousands of other tracks'
// readings, and the stream-overview directory emptied (a reboot, pruning, a stream-sync update) so the pass's
// cached reading is gone. Nothing is evicted from Track Gain's sidecar (re-check 2 of e4479a8de, finding 2).
func TestStreamOverviewLoudnessOutlivesChurn(t *testing.T) {
	r := newStreamGainRig(t)
	audio, lib := r.streamTrack(t, "USB-C", "library-cccc", fmt.Sprintf("%040x", 0xc3), 301, 14, 1)
	ov := r.runPass(t, 301, audio)
	execLib(t, lib, `UPDATE PerformanceData SET overviewWaveFormData = ? WHERE trackId = 1`, ov.Compressed)
	for i := int64(2); i < 6000; i++ {
		if err := analyzer.RecordFileLoudness("library-cccc", i, analyzer.FileLoudness{LUFS: -5 - float64(i%40), PeakDB: -1}, analyzer.FileStamp{Size: i, MTime: i}); err != nil {
			t.Fatal(err)
		}
	}
	for i := int64(1); i < 2000; i++ {
		if err := analyzer.RecordFileLoudness("library-other", i, analyzer.FileLoudness{LUFS: -9, PeakDB: -1}, analyzer.FileStamp{Size: i, MTime: i}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(r.ovDir); err != nil {
		t.Fatal(err)
	}
	wantMeasured(t, "after churn", r.resolve(t, lib, "library-cccc", 1), audio)
}
