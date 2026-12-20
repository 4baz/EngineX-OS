package analyzer

import (
	"math"
	"testing"
)

// Mapping each band to its own loudest bin keeps the ratio of every bin, so a quiet or moderate track (the old
// scale never clamped it) draws as before, and a band without signal stays empty.
func TestPeakBandScaleKeepsRatiosAndSilence(t *testing.T) {
	var pk [OverviewEntries]float32
	for i := range pk {
		pk[i] = float32(i%100) / 400 // 0 .. 0.2475, far below the old clamp
	}
	s := peakBandScale(&pk)
	for i, v := range pk {
		got := clampPeakByte(v * s)
		old := float64(clampPeakByte(v)) / float64(clampPeakByte(0.2475)) // the old byte over the old trailer
		if math.Abs(float64(got)/127-old) > 0.05 {
			t.Fatalf("bin %d: draws %.3f, before %.3f", i, float64(got)/127, old)
		}
	}
	var silent [OverviewEntries]float32
	if s := peakBandScale(&silent); s != 0 {
		t.Fatalf("silent band scale %v, want 0", s)
	}
	silent[3] = float32(math.Inf(1))
	if s := peakBandScale(&silent); s != 0 || clampPeakByte(silent[3]*s) != 0 {
		t.Fatalf("an infinite peak must not scale the band")
	}
	if clampPeakByte(float32(math.NaN())) != 0 {
		t.Fatal("NaN peak must give 0")
	}
}
