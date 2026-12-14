package analyzer

import (
	"math"
)

// ITU-R BS.1770-4 integrated loudness (K-weighting, 400 ms blocks with 75 % overlap, absolute gate at
// -70 LUFS, relative gate 10 LU below the ungated mean) and the sample peak, for the "Track Gain on Load"
// setting (docs/manual/01-feature-inventory-and-ui-spec.md).
//
// The analyzer's own input is its mono mix (every decoder here averages the channels), so its meter treats it as
// "dual mono": the same signal on L and R, channel weights 1.0 each (power factor 2). That is exact for a mono
// or centre-panned track and reads the loudness of a wide stereo mix up to about 1 LU low (the mix has less
// power than the two channels it came from), and its sample peak can be lower than the peak of one channel.
// A consumer that must not clip keeps a margin (the Track Gain headroom cap does).
//
// The loudness-only measurement of a file (loudness_file.go) does better: NewStereoLoudnessMeter takes the real
// left and right channels, sums their K-weighted powers with weight 1.0 each, and reports max(|L|,|R|) as the
// sample peak, as BS.1770-4 says for a stereo programme.
//
// The K filter's coefficients are computed from the analogue prototype (the parameters pyloudnorm and
// libebur128 use), so any sample rate works; at 48 kHz they equal the tables of BS.1770-4 (checked in
// loudness_test.go).
const (
	loudnessBlockSeconds = 0.4
	loudnessHopSeconds   = 0.1
	loudnessAbsGate      = -70.0 // LUFS
	loudnessRelGate      = -10.0 // LU
	loudnessOffset       = -0.691
)

// LoudnessMeter measures the integrated loudness of one sample stream, a chunk at a time, in O(blocks) memory
// (8 bytes per 100 ms).
type LoudnessMeter struct {
	hop         int     // samples per 100 ms
	power       float64 // channel power factor: 2 for dual mono, 1 for a single channel or a real stereo pair
	shelf, hp   kBiquad
	shelfR, hpR kBiquad // the right channel's filters, used by WriteStereo only
	sum         float64 // K-weighted squares of the hop being filled (both channels of a stereo meter)
	n           int     // samples (frames) in that hop
	hops        []float64
	peak        float64
}

type kBiquad struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (f *kBiquad) tick(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

// kWeighting returns BS.1770's two stages for sampleRate: the high-shelf (+4 dB above ~1.7 kHz) and the
// RLB high-pass (~38 Hz).
func kWeighting(sampleRate float64) (shelf, hp kBiquad) {
	const (
		shelfF0 = 1681.974450955533
		shelfG  = 3.999843853973347
		shelfQ  = 0.7071752369554196
		hpF0    = 38.13547087602444
		hpQ     = 0.5003270373238773
	)
	k := math.Tan(math.Pi * shelfF0 / sampleRate)
	vh := math.Pow(10, shelfG/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/shelfQ + k*k
	shelf = kBiquad{
		b0: (vh + vb*k/shelfQ + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/shelfQ + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/shelfQ + k*k) / a0,
	}
	k = math.Tan(math.Pi * hpF0 / sampleRate)
	a0 = 1 + k/hpQ + k*k
	hp = kBiquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a0, a2: (1 - k/hpQ + k*k) / a0}
	return
}

// NewLoudnessMeter returns a meter for a stream at sampleRate. dualMono says the stream stands for both
// channels of a stereo pair (its power counts twice); false measures it as one channel.
func NewLoudnessMeter(sampleRate int, dualMono bool) *LoudnessMeter {
	m := &LoudnessMeter{hop: max(1, int(math.Round(float64(sampleRate)*loudnessHopSeconds))), power: 1}
	if dualMono {
		m.power = 2
	}
	m.shelf, m.hp = kWeighting(float64(sampleRate))
	return m
}

// NewStereoLoudnessMeter returns a meter for a real stereo pair: feed it with WriteStereo.
func NewStereoLoudnessMeter(sampleRate int) *LoudnessMeter {
	m := NewLoudnessMeter(sampleRate, false)
	m.shelfR, m.hpR = m.shelf, m.hp
	return m
}

func finiteSample(v float32) float64 {
	s := float64(v)
	if math.IsNaN(s) || math.IsInf(s, 0) {
		return 0
	}
	return s
}

// frame adds the K-weighted power of one frame to the hop being filled.
func (m *LoudnessMeter) frame(sq float64) {
	m.sum += sq
	m.n++
	if m.n == m.hop {
		m.hops = append(m.hops, m.sum)
		m.sum, m.n = 0, 0
	}
}

// Write feeds the next samples. NaN and infinite samples count as silence.
func (m *LoudnessMeter) Write(x []float32) {
	for _, v := range x {
		s := finiteSample(v)
		if a := math.Abs(s); a > m.peak {
			m.peak = a
		}
		y := m.hp.tick(m.shelf.tick(s))
		m.frame(y * y)
	}
}

// WriteStereo feeds the next frames of a stereo meter: l[i] and r[i] are one frame. The channels are filtered
// apart and their powers added (weight 1.0 each); the sample peak is the larger of the two channels'. A meter
// from NewLoudnessMeter must not be fed with it.
func (m *LoudnessMeter) WriteStereo(l, r []float32) {
	for i := 0; i < min(len(l), len(r)); i++ {
		a, b := finiteSample(l[i]), finiteSample(r[i])
		if p := max(math.Abs(a), math.Abs(b)); p > m.peak {
			m.peak = p
		}
		ya := m.hp.tick(m.shelf.tick(a))
		yb := m.hpR.tick(m.shelfR.tick(b))
		m.frame(ya*ya + yb*yb)
	}
}

// Loudness is the result of a measurement.
type Loudness struct {
	LUFS float64 // integrated loudness
	// Peak is the sample peak, linear (1.0 = full scale).
	Peak float64
}

// PeakDBFS returns the sample peak in dBFS (-Inf for silence).
func (l Loudness) PeakDBFS() float64 {
	if l.Peak <= 0 {
		return math.Inf(-1)
	}
	return 20 * math.Log10(l.Peak)
}

func lufsOf(meanSquare float64) float64 { return loudnessOffset + 10*math.Log10(meanSquare) }

// Result returns the integrated loudness. ok is false when no 400 ms block passed the gates (a track
// shorter than 400 ms, or silence below -70 LUFS), then nothing is known about the level.
func (m *LoudnessMeter) Result() (Loudness, bool) {
	const blockHops = 4
	n := len(m.hops) - blockHops + 1
	if n < 1 {
		return Loudness{Peak: m.peak}, false
	}
	// The mean square of a block: the K-weighted squares of its four hops over its samples, times the channel power.
	scale := m.power / float64(blockHops*m.hop)
	blocks := make([]float64, n)
	var run float64
	for i := 0; i < blockHops-1; i++ {
		run += m.hops[i]
	}
	for i := range blocks {
		run += m.hops[i+blockHops-1]
		blocks[i] = run * scale
		run -= m.hops[i]
	}
	gated := func(floor float64) (mean float64, count int) {
		for _, z := range blocks {
			if z > 0 && lufsOf(z) > floor {
				mean += z
				count++
			}
		}
		if count > 0 {
			mean /= float64(count)
		}
		return
	}
	abs, count := gated(loudnessAbsGate)
	if count == 0 {
		return Loudness{Peak: m.peak}, false
	}
	rel, count := gated(lufsOf(abs) + loudnessRelGate)
	if count == 0 {
		return Loudness{Peak: m.peak}, false
	}
	return Loudness{LUFS: lufsOf(rel), Peak: m.peak}, true
}

// MeasureLoudness measures a whole mono mix as dual mono.
func MeasureLoudness(x []float32, sampleRate int) (Loudness, bool) {
	m := NewLoudnessMeter(sampleRate, true)
	m.Write(x)
	return m.Result()
}
