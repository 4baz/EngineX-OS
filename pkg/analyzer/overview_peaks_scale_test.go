package analyzer

import (
	"math"
	"testing"
)

// A band within the fixed grid keeps its bytes exactly (they are the levels Track Gain reads); a band past
// 127 is scaled so its loudest bin is 127 and keeps its peak differences, its levels kept in abs (clamped
// grid); a band without signal stays empty.
func TestPeakBandScaleKeepsRatiosAndSilence(t *testing.T) {
	var pk [OverviewEntries]float32
	for i := range pk {
		pk[i] = float32(i%100) / 400 // 0 .. 0.2475, far below the old clamp
	}
	var got, abs [OverviewEntries]byte
	peakBandBytes(&pk, &got, &abs)
	for i, v := range pk {
		if want := byte(peakQuantum(v)); got[i] != want || abs[i] != want {
			t.Fatalf("bin %d: drawn %d, levels %d, want %d for both (a band within the grid is unchanged)", i, got[i], abs[i], want)
		}
	}
	// A loud band: peaks past full scale keep their differences instead of all reading 127.
	var loud [OverviewEntries]float32
	for i := range loud {
		loud[i] = 1.0 + float32(i%4)*0.1 // 1.0 .. 1.3
	}
	peakBandBytes(&loud, &got, &abs)
	if got[0] == got[3] || got[3] != 127 || got[0] > 100 {
		t.Fatalf("loud band bytes %d..%d, want the 1.0 bins well under the 1.3 bins at 127", got[0], got[3])
	}
	for i := range abs {
		if abs[i] != 127 {
			t.Fatalf("loud band levels bin %d = %d, want the clamped grid value 127", i, abs[i])
		}
	}
	var silent [OverviewEntries]float32
	silent[3] = float32(math.Inf(1))
	silent[4] = float32(math.NaN())
	silent[5] = -1
	peakBandBytes(&silent, &got, &abs)
	for i := range got {
		if got[i] != 0 || abs[i] != 0 {
			t.Fatalf("silent band bin %d = %d/%d, want 0 (Inf, NaN and negative peaks count as no peak)", i, got[i], abs[i])
		}
	}
}
