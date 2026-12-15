package analyzer

import "golang.org/x/sys/cpu"

var hasMonoPeakSIMD = cpu.ARM64.HasASIMD

//go:noescape
func monoPeakNEON(p *[4]float32, s *peakMonoState, samples []float32)

var hasBandPair64SIMD = cpu.ARM64.HasASIMD

// stats: low peak, high peak, low square sum, high square sum.
//
const hasOverview3BandVFP64 = false

//go:noescape
func wavePairASIMD(stats *[4]float32, first, second *bandPair64, samples []float32)

// stats: low square sum, high square sum, high absolute sum, padding.
//
//go:noescape
func overviewPairASIMD(stats *[4]float64, pair *bandPair64, samples []float32)

// stats: low square sum, mid square sum, high square sum, high absolute sum.
//
//go:noescape
func overviewAll3BandsASIMD(stats *[4]float64, pair *bandPair64, midHP, midLP *biquadFast, samples []float32)

func overviewAll3BandsVFP64(*[4]float64, *biquadFast, *biquadFast, *biquadFast, *biquadFast, []float32) {
	panic("overviewAll3BandsVFP64 called on arm64")
}
