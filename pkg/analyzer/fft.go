package analyzer

import (
	"math"
	"math/cmplx"
)

// fft 是一个原地、迭代的 radix-2 复数 FFT，len(x) 必须是 2 的幂。
type fft struct {
	n       int
	twiddle []complex128
	rev     []int
}

func newFFT(n int) *fft {
	if n&(n-1) != 0 || n < 2 {
		panic("analyzer: fft size must be a power of two")
	}
	f := &fft{n: n, twiddle: make([]complex128, n/2), rev: make([]int, n)}
	for i := range f.twiddle {
		f.twiddle[i] = cmplx.Rect(1, -2*math.Pi*float64(i)/float64(n))
	}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range f.rev {
		r := 0
		for b := 0; b < bits; b++ {
			if i&(1<<b) != 0 {
				r |= 1 << (bits - 1 - b)
			}
		}
		f.rev[i] = r
	}
	return f
}

func (f *fft) transform(x []complex128) {
	for i, r := range f.rev {
		if i < r {
			x[i], x[r] = x[r], x[i]
		}
	}
	for size := 2; size <= f.n; size <<= 1 {
		half := size / 2
		step := f.n / size
		for start := 0; start < f.n; start += size {
			for k := 0; k < half; k++ {
				t := f.twiddle[k*step] * x[start+k+half]
				x[start+k+half] = x[start+k] - t
				x[start+k] += t
			}
		}
	}
}

// stft 对实信号做短时傅里叶变换，每帧回调一次幅度谱（长度 n/2+1）。
// 帧 i 覆盖样本 [i*hop, i*hop+n)，越界部分补零。
// When n >= 4, uses a packed N/2-point complex FFT to halve transform work.
type stft struct {
	f      *fft
	half   int
	window []float64
	tw     []complex128
	buf    []complex128
	mag    []float64
	hop    int
}

func newSTFT(n, hop int) *stft {
	win := make([]float64, n)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	if n >= 4 {
		half := n / 2
		tw := make([]complex128, half)
		for k := 0; k < half; k++ {
			tw[k] = cmplx.Rect(1, -2*math.Pi*float64(k)/float64(n))
		}
		return &stft{f: newFFT(half), half: half, window: win, tw: tw, buf: make([]complex128, half), mag: make([]float64, half+1), hop: hop}
	}
	return &stft{f: newFFT(n), window: win, buf: make([]complex128, n), mag: make([]float64, n/2+1), hop: hop}
}

func (s *stft) frames(nsamples int) int {
	if nsamples <= 0 {
		return 0
	}
	return (nsamples + s.hop - 1) / s.hop
}

// frame 计算第 i 帧并返回内部复用的幅度谱切片。
func (s *stft) frame(x []float32, i int) []float64 {
	n := len(s.window)
	off := i * s.hop
	if s.half == 0 {
		for j := 0; j < n; j++ {
			v := 0.0
			if k := off + j; k < len(x) {
				v = float64(x[k])
			}
			s.buf[j] = complex(v*s.window[j], 0)
		}
		s.f.transform(s.buf)
		for j := range s.mag {
			c := s.buf[j]
			s.mag[j] = math.Sqrt(real(c)*real(c) + imag(c)*imag(c))
		}
		return s.mag
	}
	half := s.half
	avail := len(x) - off
	if avail >= n {
		src := x[off : off+n]
		win := s.window
		buf := s.buf
		for k := 0; k < half; k++ {
			j := 2 * k
			buf[k] = complex(float64(src[j])*win[j], float64(src[j+1])*win[j+1])
		}
	} else {
		win := s.window
		buf := s.buf
		for k := 0; k < half; k++ {
			j := 2 * k
			var re, im float64
			if j < avail && j >= 0 {
				re = float64(x[off+j]) * win[j]
			} else if k0 := off + j; k0 >= 0 && k0 < len(x) {
				re = float64(x[k0]) * win[j]
			}
			if j+1 < avail && j+1 >= 0 {
				im = float64(x[off+j+1]) * win[j+1]
			} else if k1 := off + j + 1; k1 >= 0 && k1 < len(x) {
				im = float64(x[k1]) * win[j+1]
			}
			buf[k] = complex(re, im)
		}
	}
	s.f.transform(s.buf)
	z0 := s.buf[0]
	s.mag[0] = math.Abs(real(z0) + imag(z0))
	s.mag[half] = math.Abs(real(z0) - imag(z0))
	for k := 1; k < half; k++ {
		a := s.buf[k]
		b := s.buf[half-k]
		ar, ai := real(a), imag(a)
		br, bi := real(b), -imag(b) // conj(Z[half-k])
		xer, xei := 0.5*(ar+br), 0.5*(ai+bi)
		xor, xoi := 0.5*(ai-bi), -0.5*(ar-br)
		w := s.tw[k]
		wr, wi := real(w), imag(w)
		rx := xer + (wr*xor - wi*xoi)
		ix := xei + (wr*xoi + wi*xor)
		s.mag[k] = math.Sqrt(rx*rx + ix*ix)
	}
	return s.mag
}
