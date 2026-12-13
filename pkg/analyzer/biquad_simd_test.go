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

func TestBiquadSIMDStereoOverviewMatchesLegacyBins(t *testing.T) {
	for _, rate := range []int{44100, 48000, 96000, 192000} {
		left, right := make([]float32, 82017), make([]float32, 82017)
		for i := range left {
			x := float64(i) / float64(rate)
			left[i] = float32(.45 * math.Sin(2*math.Pi*161*x))
			right[i] = float32(.35*math.Sin(2*math.Pi*917*x) + .28*math.Sin(2*math.Pi*6319*x))
		}
		left[3], right[257], right[len(right)-1] = .95, -.85, 1
		for _, total := range []int64{0, int64(len(left)), int64(len(left) - 15)} {
			old, err := newPeakFilterBank(rate, 2, 32, total)
			if err != nil {
				t.Fatal(err)
			}
			block, err := newPeakFilterBank(rate, 2, 32, total)
			if err != nil {
				t.Fatal(err)
			}
			for i, x := range left {
				old.pushFloatSample(x, right[i], true)
			}
			for i := 0; i < len(left); i += 733 {
				j := min(i+733, len(left))
				block.feedFloat32Stereo(left[i:j], right[i:j])
			}
			w, err := old.finish("pcm")
			if err != nil {
				t.Fatal(err)
			}
			g, err := block.finish("pcm")
			if err != nil {
				t.Fatal(err)
			}
			for i, v := range w.Raw {
				if g.Raw[i] != v {
					t.Fatalf("NEON=%v rate=%d total=%d byte=%d expected %d got %d", hasMonoPeakSIMD, rate, total, i, v, g.Raw[i])
				}
			}
		}
	}
}
