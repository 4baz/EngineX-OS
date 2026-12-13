package analyzer

import "golang.org/x/sys/cpu"

var hasMonoPeakSIMD = cpu.ARM.HasNEON

//go:noescape
func monoPeakNEON(p *[4]float32, s *peakMonoState, samples []float32)

// 32-bit NEON has no float64 lanes. Use the unchanged scalar analysis path.
const hasBandPair64SIMD = false

func wavePairASIMD(*[4]float32, *bandPair64, *bandPair64, []float32) {
	panic("wavePairASIMD called without float64 ASIMD")
}

func overviewPairASIMD(*[4]float64, *bandPair64, []float32) {
	panic("overviewPairASIMD called without float64 ASIMD")
}
