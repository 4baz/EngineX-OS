package analyzer

import "golang.org/x/sys/cpu"

var hasMonoPeakSIMD = cpu.ARM64.HasASIMD

//go:noescape
func monoPeakNEON(p *[4]float32, s *peakMonoState, samples []float32)
