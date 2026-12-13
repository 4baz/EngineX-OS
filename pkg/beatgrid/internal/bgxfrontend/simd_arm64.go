//go:build arm64

package bgxfrontend

//go:noescape
func dotF32NEON64(a, b *float32, n int) float32

//go:noescape
func resampleDecim2SymNEON64(src, fHalf *float32, fCenter float32, dst *float32, nOut, half int)

//go:noescape
func magScaleF32NEON64(re, im, dst *float32, scale float32, n int)

//go:noescape
func onsetFluxNEON64(re, im, prevLog, coeffs *float32, n, initOnly int) float32

//go:noescape
func fft32Radix4StageNEON64(re, im, stageW *float32, nGroups, q int)

// [c8, c7, c6, c5, c4, c3, c2, ln2] matching fastLog1pf32
var log1pNEONCoeffs = [8]float32{
	-0.10094170272350311,
	0.1645689159631729,
	-0.17350903153419495,
	0.19870620965957642,
	-0.24957844614982605,
	0.3333594501018524,
	-0.5000066757202148,
	0.6931471805599453,
}

func dotF32Fast(a, b []float32) float32 {
	n := len(a)
	if n == 0 {
		return 0
	}
	if n >= 4 {
		return dotF32NEON64(&a[0], &b[0], n)
	}
	return dotF32Scalar(a, b)
}

func resampleDecim2SymFast(src, fHalf []float32, fCenter float32, dst []float32, nOut, half int) {
	if nOut >= 4 && half > 0 {
		n4 := nOut &^ 3
		resampleDecim2SymNEON64(&src[0], &fHalf[0], fCenter, &dst[0], n4, half)
		if n4 < nOut {
			resampleDecim2SymScalar(src[n4*2:], fHalf, fCenter, dst[n4:], nOut-n4, half)
		}
		return
	}
	resampleDecim2SymScalar(src, fHalf, fCenter, dst, nOut, half)
}

func magScaleF32Fast(re, im, dst []float32, scale float32, n int) {
	if n < 4 {
		magScaleF32Scalar(re, im, dst, scale, n)
		return
	}
	_ = re[n-1]
	_ = im[n-1]
	_ = dst[n-1]
	n4 := n &^ 3
	magScaleF32NEON64(&re[0], &im[0], &dst[0], scale, n4)
	if n4 < n {
		magScaleF32Scalar(re[n4:], im[n4:], dst[n4:], scale, n-n4)
	}
}

func onsetFluxFast(re, im, prevLog []float32, n int, initOnly bool) float32 {
	if n < 4 {
		return onsetFluxScalar(re, im, prevLog, n, initOnly)
	}
	_ = re[n-1]
	_ = im[n-1]
	_ = prevLog[n-1]
	n4 := n &^ 3
	flag := 0
	if initOnly {
		flag = 1
	}
	flux := onsetFluxNEON64(&re[0], &im[0], &prevLog[0], &log1pNEONCoeffs[0], n4, flag)
	if n4 < n {
		flux += onsetFluxScalar(re[n4:], im[n4:], prevLog[n4:], n-n4, initOnly)
	}
	return flux
}

func fft32Radix4StageFast(re, im, stageW []float32, n, q int) bool {
	// Each group spans 4*q complex bins and reuses 6*q packed floats.
	if q < 4 || q%4 != 0 || q > n/4 || n%(4*q) != 0 ||
		n > len(re) || n > len(im) || q > len(stageW)/6 {
		return false
	}
	fft32Radix4StageNEON64(&re[0], &im[0], &stageW[0], n/(4*q), q)
	return true
}
