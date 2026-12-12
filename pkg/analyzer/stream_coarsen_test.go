package analyzer

import (
	"math"
	"testing"
)

// When a long track reaches the waveform entry cap, the entries are halved 2:1. The bin in progress at that moment
// used to be stored as a whole entry of the new, twice as wide size, half full, and the next entry then took one and a
// half entries' worth of audio: on a steady signal two entries per halving stood out from the rest.
func TestStreamWaveformCoarseningKeepsEntriesEvenlyFilled(t *testing.T) {
	old := maxStreamWaveformEntries
	maxStreamWaveformEntries = 64
	t.Cleanup(func() { maxStreamWaveformEntries = old })

	const sr = 44100
	samples := make([]float32, sr*9/2) // 4.5 s: halved three times at 64 entries
	for i := range samples {
		samples[i] = 0.5 // steady: every full entry has the same low-band level once the filters settle
	}
	res, _, err := AnalyzeStream(newMemStream(&Audio{Samples: samples, SampleRate: sr, Channels: 1, BitsPerSample: 16, Format: "wav"}), StreamAnalyzeOptions{SkipKey: true})
	if err != nil {
		t.Fatal(err)
	}
	full := int(float64(len(samples)) / res.WaveformSamplesPerEntry) // the last entry may be the track's partial end
	if full < 16 || res.WaveformSamplesPerEntry != sr/float64(WaveformEntriesPerSecond)*8 {
		t.Fatalf("%d entries of %.1f samples: the test expects three halvings", len(res.Waveform), res.WaveformSamplesPerEntry)
	}
	for i := 2; i < full; i++ { // the first entries hold the filters' settling
		p := res.Waveform[i]
		if math.Abs(float64(p.LowOpacity)-float64(res.Waveform[2].LowOpacity)) > 2 || math.Abs(float64(p.LowValue)-float64(res.Waveform[2].LowValue)) > 2 {
			t.Fatalf("entry %d of %d: low level %d/%d, entry 2 has %d/%d", i, full, p.LowValue, p.LowOpacity, res.Waveform[2].LowValue, res.Waveform[2].LowOpacity)
		}
	}
}
