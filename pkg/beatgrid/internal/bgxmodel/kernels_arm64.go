//go:build arm64

package bgxmodel

//go:noescape
func sgemmMicro4x8NEON64(a, w, c *float32, kPad, ldaBytes, ldcBytes int)

//go:noescape
func sgemmMicro1x8NEON64(a, w, c *float32, kPad int)

//go:noescape
func diagSSMPassNEON64(x, buf, params, state *float32, T, hVec4, deltaRowBytes, addToBuf int)

//go:noescape
func geluInplaceNEON64(x, coeffs *float32, n4 int)

//go:noescape
func addBiasGeluRowsNEON64(data, bias, coeffs *float32, rows, cols4, deltaRowBytes int)

//go:noescape
func gluResidualNEON64(x, oA, oG, bA, bG, coeffs *float32, n4 int)

// Keep the ARMv7 coefficients and packing from kernels_arm.go in sync.
var actNEONCoeffs = [16]float32{
	1.0000020265579224,
	0.6931144595146179,
	0.240193173289299,
	0.055955175310373306,
	0.009760084562003613,
	1.4426950408889634,
	1.0,
	-86.0,
	86.0,
	127.5,
	127.0,
	1.5957691216,
	0.0713548163,
	0, 0, 0,
}

func sgemmPackedFast(a []float32, m, lda int, wPacked []float32, nPad, kPad int, c []float32, ldc int) {
	if m <= 0 || nPad == 0 || kPad == 0 {
		return
	}
	nPanels := nPad / 8
	ldaBytes := lda * 4
	ldcBytes := ldc * 4
	for p := 0; p < nPanels; p++ {
		nOff := p * 8
		wPtr := &wPacked[p*kPad*8]
		row := 0
		for ; row+3 < m; row += 4 {
			sgemmMicro4x8NEON64(&a[row*lda], wPtr, &c[row*ldc+nOff], kPad, ldaBytes, ldcBytes)
		}
		for ; row < m; row++ {
			sgemmMicro1x8NEON64(&a[row*lda], wPtr, &c[row*ldc+nOff], kPad)
		}
	}
}

func diagSSMPassFast(x, buf, params, state []float32, T, hPad int, backward bool) {
	if T <= 0 || hPad <= 0 {
		return
	}
	if hPad%4 != 0 {
		diagSSMPassScalar(x, buf, params, state, T, hPad, backward)
		return
	}
	hVec4 := hPad / 4
	if !backward {
		diagSSMPassNEON64(&x[0], &buf[0], &params[0], &state[0], T, hVec4, 0, 0)
	} else {
		off := (T - 1) * hPad
		diagSSMPassNEON64(&x[off], &buf[off], &params[0], &state[0], T, hVec4, -2*hPad*4, 1)
	}
}

func geluInplaceFast(x []float32, n int) {
	if n <= 0 {
		return
	}
	end := n &^ 3
	if end > 0 {
		_ = x[n-1]
		geluInplaceNEON64(&x[0], &actNEONCoeffs[0], end/4)
	}
	if end < n {
		geluInplaceScalar(x[end:], n-end)
	}
}

func addBiasGeluRowsFast(data, bias []float32, rows, cols, stride int) {
	if rows <= 0 || cols <= 0 {
		return
	}
	// As on ARMv7, use scalar rows for widths not divisible by four.
	// Check the last row fits without overflowing a rows*stride product.
	if cols%4 != 0 || stride < cols || cols > len(data) || rows-1 > (len(data)-cols)/stride {
		addBiasGeluRowsScalar(data, bias, rows, cols, stride)
		return
	}
	_ = bias[cols-1]
	addBiasGeluRowsNEON64(&data[0], &bias[0], &actNEONCoeffs[0], rows, cols/4, (stride-cols)*4)
}

func gluResidualRowFast(x, oA, oG, bA, bG []float32, h int) {
	if h <= 0 {
		return
	}
	n := h &^ 3
	if n > 0 {
		_ = x[h-1]
		_ = oA[h-1]
		_ = oG[h-1]
		_ = bA[h-1]
		_ = bG[h-1]
		gluResidualNEON64(&x[0], &oA[0], &oG[0], &bA[0], &bG[0], &actNEONCoeffs[0], n/4)
	}
	if n < h {
		gluResidualRowScalar(x[n:], oA[n:], oG[n:], bA[n:], bG[n:], h-n)
	}
}
