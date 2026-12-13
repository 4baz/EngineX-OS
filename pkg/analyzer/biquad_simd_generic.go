//go:build !arm && !arm64

package analyzer

const hasMonoPeakSIMD = false

func monoPeakNEON(p *[4]float32, s *peakMonoState, samples []float32) {
	monoPeakScalar(p, s, samples)
}
