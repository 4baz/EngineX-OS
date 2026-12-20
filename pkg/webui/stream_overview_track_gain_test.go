package webui

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
)

// writeStreamGainWAV writes a 20 s 16-bit stereo club loop: kick, bass, hats and chords at drive dB, through a
// clipper at -0.2 dBFS (the "loud" master) or untouched (moderate and quiet). Deterministic: no random source.
func writeStreamGainWAV(t *testing.T, path string, drive float64) {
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
	gain := math.Pow(10, drive/20)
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
		y := x * gain
		if drive > 0 {
			y = math.Max(-0.977, math.Min(0.977, math.Tanh(1.5*y)/math.Tanh(1.5)))
		}
		v := int16(math.Round(math.Max(-1, math.Min(1, y)) * 32767))
		binary.LittleEndian.PutUint16(b[44+i*4:], uint16(v))
		binary.LittleEndian.PutUint16(b[46+i*4:], uint16(v))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Track Gain on Load estimates a streamed track's level from the overview in Engine's row when no measurement is
// there yet, and that row gets the stream-sync overview (OfflineAnalyzer swap, live replay, stored-row fill).
// The overview's drawing fix (loud bands keep their shape) must not move that estimate: review of 7c5087cc2,
// whose per-band scaling moved a moderate track from -30.8 to -1.2 LUFS. The values are what 45920f89a
// (= v5.4.0.4 for this code) gives for the same audio, and the drawn bytes of the moderate and quiet tracks are
// byte for byte those of 45920f89a.
func TestStreamOverviewKeepsTheTrackGainEstimate(t *testing.T) {
	oldDir := analyzer.LoudnessDir
	analyzer.LoudnessDir = t.TempDir()
	t.Cleanup(func() { analyzer.LoudnessDir = oldDir })
	sidecars := t.TempDir()
	for _, tc := range []struct {
		name     string
		drive    float64
		wantLUFS float64 // the estimate 45920f89a gives
		wantRaw  string  // sha256 of 45920f89a's drawn raw overview, "" where the drawing changes on purpose
	}{
		{"moderate", -9, streamGainWantModerate, streamGainRawModerate},
		{"quiet", -30, streamGainWantQuiet, streamGainRawQuiet},
		{"loud", 14, streamGainWantLoud, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audio := filepath.Join(t.TempDir(), tc.name+".wav")
			writeStreamGainWAV(t, audio, tc.drive)
			ov, err := analyzer.ComputeOverviewPeaks(context.Background(), audio, nil)
			if err != nil {
				t.Fatal(err)
			}
			fp, err := analyzer.OverviewFileFingerprint(audio)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := analyzer.WriteOverviewSidecar(sidecars, fp, ov, 64); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(ov.Raw[:])
			raw := hex.EncodeToString(sum[:])
			db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "m.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(`CREATE TABLE PerformanceData(trackId INTEGER PRIMARY KEY, overviewWaveFormData BLOB)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO PerformanceData VALUES(1,?)`, ov.Compressed); err != nil {
				t.Fatal(err)
			}
			l := overviewLoudness(context.Background(), db, 1)
			if l == nil {
				t.Fatalf("no estimate (raw %s)", raw)
			}
			t.Logf("%s: lufs=%.6f raw=%s trailer=%v", tc.name, l.LUFS, raw, ov.Trailer)
			if math.Abs(l.LUFS-tc.wantLUFS) > 1e-6 {
				t.Errorf("%s: Track Gain estimate %.6f LUFS, 45920f89a gives %.6f", tc.name, l.LUFS, tc.wantLUFS)
			}
			if tc.wantRaw != "" && raw != tc.wantRaw {
				t.Errorf("%s: drawn overview %s, 45920f89a wrote %s (a track within the grid must keep its bytes)", tc.name, raw, tc.wantRaw)
			}
		})
	}
}
