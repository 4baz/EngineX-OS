package webui

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
)

// writeSilentWAV writes a 16-bit mono 44.1 kHz WAV of digital silence: no beat for BeatGridX to find.
func writeSilentWAV(t *testing.T, path string, seconds int) {
	t.Helper()
	n := 44100 * seconds
	b := make([]byte, 44+2*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 44100)
	binary.LittleEndian.PutUint32(b[28:], 88200)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// When BeatGridX finds no grid, the whole-track DSP analyzer is tried only for a track it can hold: one the stream
// pass measured as longer than the DSP's PCM limit used to be decoded a second time, into memory, up to that limit
// (about 128 MB on a long mix) only to fail and leave the neutral grid anyway.
func TestBeatGridXNoGridFallbackSkipsTheWholeTrackDecodeBeyondItsLimit(t *testing.T) {
	h := newAnalyzerHarness(t)
	file := filepath.Join(h.root, "Music", "silence.wav")
	writeSilentWAV(t, file, 24)

	var calls atomic.Int32
	oldDSP, oldMax := analyzeLocalFileDSP, dspFallbackMaxSamples
	t.Cleanup(func() { analyzeLocalFileDSP, dspFallbackMaxSamples = oldDSP, oldMax })
	analyzeLocalFileDSP = func(path string, opts analyzer.Options) (*analyzer.Audio, *analyzer.Result, error) {
		calls.Add(1)
		return oldDSP(path, opts)
	}

	// Within the limit the fallback still asks the DSP analyzer, as before.
	if _, _, err := h.jobs.analyzeLocalFile(file, nil, true); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("a track within the PCM limit: the DSP fallback ran %d times, want 1", calls.Load())
	}

	// Beyond it, it is not decoded again, and the result is the neutral grid with the stream pass's waveform.
	calls.Store(0)
	dspFallbackMaxSamples = 44100 * 10
	_, res, err := h.jobs.analyzeLocalFile(file, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatalf("a track beyond the PCM limit was decoded whole %d time(s) by the DSP fallback", calls.Load())
	}
	if res.BPM != 120 || len(res.Beatgrid) != 2 || res.TotalSamples != 44100*24 || len(res.Overview) != analyzer.OverviewEntries {
		t.Fatalf("neutral result: bpm %.2f, %d markers, %d samples, %d overview bins", res.BPM, len(res.Beatgrid), res.TotalSamples, len(res.Overview))
	}
}
