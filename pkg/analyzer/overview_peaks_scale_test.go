package analyzer

import (
	"math"
	"testing"
)

// Scaling each band to its own loudest bin keeps the bytes of a band that never reached the old clamp in the
// ratio the deck drew before (the old byte over the old trailer), and a band without signal stays empty.
func TestPeakBandScaleKeepsRatiosAndSilence(t *testing.T) {
	var pk [OverviewEntries]float32
	for i := range pk {
		pk[i] = float32(i%100) / 400 // 0 .. 0.2475, far below the old clamp
	}
	var got [OverviewEntries]byte
	peakBandBytes(&pk, &got)
	oldTop := peakQuantum(0.2475)
	for i, v := range pk {
		old := float64(peakQuantum(v)) / float64(oldTop)
		if math.Abs(float64(got[i])/127-old) > 0.5/127+1e-9 {
			t.Fatalf("bin %d: draws %.4f, before %.4f", i, float64(got[i])/127, old)
		}
	}
	// A loud band: peaks past full scale keep their differences instead of all reading 127.
	var loud [OverviewEntries]float32
	for i := range loud {
		loud[i] = 1.0 + float32(i%4)*0.1 // 1.0 .. 1.3
	}
	peakBandBytes(&loud, &got)
	if got[0] == got[3] || got[3] != 127 || got[0] > 100 {
		t.Fatalf("loud band bytes %d..%d, want the 1.0 bins well under the 1.3 bins at 127", got[0], got[3])
	}
	var silent [OverviewEntries]float32
	silent[3] = float32(math.Inf(1))
	silent[4] = float32(math.NaN())
	silent[5] = -1
	peakBandBytes(&silent, &got)
	for i, v := range got {
		if v != 0 {
			t.Fatalf("silent band bin %d = %d, want 0 (Inf, NaN and negative peaks count as no peak)", i, v)
		}
	}
}
