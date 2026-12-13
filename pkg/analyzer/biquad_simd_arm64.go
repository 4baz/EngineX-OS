package analyzer

import "golang.org/x/sys/cpu"

var hasMonoPeakSIMD = cpu.ARM64.HasASIMD

//go:noescape
func monoPeakNEON(p *[4]float32, s *peakMonoState, samples []float32)

var hasBandPair64SIMD = cpu.ARM64.HasASIMD

// stats: low peak, high peak, low square sum, high square sum.
//
//go:noescape
func wavePairASIMD(stats *[4]float32, first, second *bandPair64, samples []float32)

// stats: low square sum, high square sum, high absolute sum, padding.
//
//go:noescape
func overviewPairASIMD(stats *[4]float64, pair *bandPair64, samples []float32)
