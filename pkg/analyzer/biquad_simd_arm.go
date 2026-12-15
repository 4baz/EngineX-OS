package analyzer

import "golang.org/x/sys/cpu"

var hasMonoPeakSIMD = cpu.ARM.HasNEON

//go:noescape
func monoPeakNEON(p *[4]float32, s *peakMonoState, samples []float32)

// 32-bit NEON has no float64 lanes. Use VFP64 bit-exact scalar register-pinned path instead.
const hasBandPair64SIMD = false

var hasOverview3BandVFP64 = cpu.ARM.HasNEON

func wavePairASIMD(*[4]float32, *bandPair64, *bandPair64, []float32) {
	panic("wavePairASIMD called without float64 ASIMD")
}

func overviewPairASIMD(*[4]float64, *bandPair64, []float32) {
	panic("overviewPairASIMD called without float64 ASIMD")
}

func overviewAll3BandsASIMD(*[4]float64, *bandPair64, *biquadFast, *biquadFast, []float32) {
	panic("overviewAll3BandsASIMD called without float64 ASIMD")
}

//go:noescape
func overviewAll3BandsVFP64(stats *[4]float64, low, midHP, midLP, high *biquadFast, samples []float32)
