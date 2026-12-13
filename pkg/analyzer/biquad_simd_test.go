package analyzer

import (
	"bytes"
	"math"
	"testing"
)

func TestBiquadSIMDMonoOverviewMatchesLegacyBins(t *testing.T) {
	t.Logf("architecture-specific kernel: %t", hasMonoPeakSIMD)
	for _, rate := range []int{44100, 48000, 96000, 192000} {
		// Long enough to force repeated adaptive bucket merges; non-bin-
		// aligned chunks exercise persistence of filter state.
		pcm := make([]float32, 70013)
		for i := range pcm {
			x := float64(i) / float64(rate)
			pcm[i] = float32(.4*math.Sin(2*math.Pi*150*x) +
				.25*math.Sin(2*math.Pi*900*x) + .2*math.Sin(2*math.Pi*5823*x))
		}
		pcm[0], pcm[32767], pcm[len(pcm)-1] = 1, -1, .8
		for _, total := range []int64{0, int64(len(pcm)), int64(len(pcm) - 900)} {
			old, err := newPeakFilterBank(rate, 1, 32, total)
			if err != nil {
				t.Fatal(err)
			}
			block, err := newPeakFilterBank(rate, 1, 32, total)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range pcm {
				old.pushFloatSample(x, 0, false)
			}
			for at := 0; at < len(pcm); at += 997 {
				block.feedFloat32Mono(pcm[at:min(at+997, len(pcm))])
			}
			want, err := old.finish("pcm")
			if err != nil {
				t.Fatal(err)
			}
			got, err := block.finish("pcm")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want.Raw[:], got.Raw[:]) {
				for i := range want.Raw {
					if want.Raw[i] != got.Raw[i] {
						t.Fatalf("rate=%d total=%d byte=%d want=%d got=%d", rate, total, i, want.Raw[i], got.Raw[i])
					}
				}
			}
		}
	}
}
