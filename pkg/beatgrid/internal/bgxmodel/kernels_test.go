package bgxmodel

import (
	"bytes"
	"math"
	"runtime"
	"testing"
)

func TestSGEMMAndDiagSSMKernelsParity(t *testing.T) {
	// 1. Test sgemmPackedFast vs sgemmPackedScalar across aligned and tail row counts
	for _, shape := range [][3]int{{1, 8, 4}, {3, 16, 12}, {4, 32, 192}, {17, 180, 90}, {64, 90, 128}} {
		m, n, k := shape[0], shape[1], shape[2]
		kPad := pad4(k)
		nPad := pad8(n)
		a := make([]float32, m*kPad)
		for r := 0; r < m; r++ {
			for c := 0; c < k; c++ {
				a[r*kPad+c] = float32(math.Sin(float64(r*31+c+1) * 0.13))
			}
		}
		wRaw := make([]float32, n*k)
		for i := range wRaw {
			wRaw[i] = float32(math.Cos(float64(i+3)*0.07)) * 0.5
		}
		pm := packRowMajorF32(wRaw, nil, n, k)
		cFast := make([]float32, m*nPad)
		cRef := make([]float32, m*nPad)
		sgemmPackedFast(a, m, kPad, pm.data, nPad, kPad, cFast, nPad)
		sgemmPackedScalar(a, m, kPad, pm.data, nPad, kPad, cRef, nPad)
		var maxD float64
		for i := range cFast {
			if d := math.Abs(float64(cFast[i] - cRef[i])); d > maxD {
				maxD = d
			}
		}
		if maxD > 1e-4 {
			t.Fatalf("sgemm shape %v: max diff %g > 1e-4", shape, maxD)
		}
	}

	// 2. Test diagSSMPassFast vs diagSSMPassScalar (forward + backward-add)
	T, h := 137, 90
	hPad := pad4(h)
	x := make([]float32, T*hPad)
	for i := range x {
		x[i] = float32(math.Sin(float64(i+1)*0.05)) * 0.3
	}
	mkArr := func(base, amp float64) []float32 {
		out := make([]float32, h)
		for i := range out {
			out[i] = float32(base + amp*math.Sin(float64(i+1)*0.23))
		}
		return out
	}
	fwP := packUniDiagSSM(mkArr(1, 0.1), mkArr(0, 0.1), mkArr(1.0, 2.0), mkArr(0, 1.5), mkArr(0, 0.5), mkArr(0, 0.5), mkArr(0, 0.2), h, hPad)
	bwP := packUniDiagSSM(mkArr(1, 0.1), mkArr(0, 0.1), mkArr(1.0, 2.0), mkArr(0, 1.5), mkArr(0, 0.5), mkArr(0, 0.5), mkArr(0, 0.2), h, hPad)

	bufFast := make([]float32, T*hPad)
	bufRef := make([]float32, T*hPad)
	stFast := make([]float32, hPad*2)
	stRef := make([]float32, hPad*2)

	diagSSMPassFast(x, bufFast, fwP, stFast, T, hPad, false)
	diagSSMPassScalar(x, bufRef, fwP, stRef, T, hPad, false)
	for i := range stFast {
		stFast[i], stRef[i] = 0, 0
	}
	diagSSMPassFast(x, bufFast, bwP, stFast, T, hPad, true)
	diagSSMPassScalar(x, bufRef, bwP, stRef, T, hPad, true)

	var maxSSM float64
	for i := range bufFast {
		if d := math.Abs(float64(bufFast[i] - bufRef[i])); d > maxSSM {
			maxSSM = d
		}
	}
	if maxSSM > 1e-4 {
		t.Fatalf("diagSSMPassFast vs scalar max diff %g > 1e-4", maxSSM)
	}

	// 3. Test geluInplaceFast, addBiasGeluRowsFast, gluResidualRowFast vs scalar
	gn := 128
	gxFast := make([]float32, gn)
	gxRef := make([]float32, gn)
	for i := 0; i < gn; i++ {
		v := float32(-8.0 + 16.0*float64(i)/float64(gn-1))
		gxFast[i], gxRef[i] = v, v
	}
	geluInplaceFast(gxFast, gn)
	geluInplaceScalar(gxRef, gn)
	for i := 0; i < gn; i++ {
		if d := math.Abs(float64(gxFast[i] - gxRef[i])); d > 6e-4 {
			t.Fatalf("geluInplaceFast[%d]: got=%v want=%v diff=%g", i, gxFast[i], gxRef[i], d)
		}
	}

	// addBiasGeluRowsFast
	rows, cols, stride := 5, 16, 20
	abFast := make([]float32, rows*stride)
	abRef := make([]float32, rows*stride)
	bias := make([]float32, cols)
	for c := 0; c < cols; c++ {
		bias[c] = float32(0.1*float64(c) - 0.8)
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			v := float32(math.Sin(float64(r*17+c+1) * 0.3))
			abFast[r*stride+c], abRef[r*stride+c] = v, v
		}
	}
	addBiasGeluRowsFast(abFast, bias, rows, cols, stride)
	addBiasGeluRowsScalar(abRef, bias, rows, cols, stride)
	for i := range abFast {
		if d := math.Abs(float64(abFast[i] - abRef[i])); d > 6e-4 {
			t.Fatalf("addBiasGeluRowsFast[%d]: got=%v want=%v diff=%g", i, abFast[i], abRef[i], d)
		}
	}

	// gluResidualRowFast (h=90, tests both 88 NEON lanes + 2 scalar tail lanes)
	xh := 90
	xFast := make([]float32, xh)
	xRef := make([]float32, xh)
	oA := make([]float32, xh)
	oG := make([]float32, xh)
	bA := make([]float32, xh)
	bG := make([]float32, xh)
	for i := 0; i < xh; i++ {
		xFast[i] = float32(math.Sin(float64(i) * 0.2))
		xRef[i] = xFast[i]
		oA[i] = float32(math.Cos(float64(i)*0.15)) * 2.0
		oG[i] = float32(-6.0 + 12.0*float64(i)/float64(xh-1))
		bA[i] = 0.1
		bG[i] = -0.2
	}
	gluResidualRowFast(xFast, oA, oG, bA, bG, xh)
	gluResidualRowScalar(xRef, oA, oG, bA, bG, xh)
	for i := 0; i < xh; i++ {
		if d := math.Abs(float64(xFast[i] - xRef[i])); d > 1e-4 {
			t.Fatalf("gluResidualRowFast[%d]: got=%v want=%v diff=%g", i, xFast[i], xRef[i], d)
		}
	}
}

func TestStreamRunnerParity(t *testing.T) {
	for _, fam := range []string{"A", "B", "D"} {
		blob := makeSyntheticBGXW(t, fam, true)
		mdl, err := LoadReader(bytes.NewReader(blob))
		if err != nil {
			t.Fatalf("Load family %s: %v", fam, err)
		}
		T := 311
		mel := make([]float32, T*128)
		for i := range mel {
			mel[i] = float32(math.Sin(float64(i+1)*0.017)) * 2.0
		}
		ref, err := mdl.Forward(mel, T)
		if err != nil {
			t.Fatalf("Forward family %s: %v", fam, err)
		}

		// Single-chunk streaming (CoreFrames >= T) must match Forward to < 1e-5
		sr1 := mdl.NewStreamRunner(StreamConfig{CoreFrames: 512, HaloFrames: 64, Workers: 1})
		for f := 0; f < T; f++ {
			sr1.PushMelFrame(mel[f*128 : (f+1)*128])
		}
		out1 := sr1.Finish()
		if out1.T != T {
			t.Fatalf("family %s: stream T=%d want %d", fam, out1.T, T)
		}
		var max1 float64
		for i := 0; i < T; i++ {
			if d := math.Abs(float64(out1.BeatLogit[i] - ref.BeatLogit[i])); d > max1 {
				max1 = d
			}
			if d := math.Abs(float64(out1.DownLogit[i] - ref.DownLogit[i])); d > max1 {
				max1 = d
			}
		}
		if max1 > 1e-5 {
			t.Fatalf("family %s single-chunk stream vs Forward max diff = %g > 1e-5", fam, max1)
		}

		// Multi-chunk 1-worker vs 3-worker must be bit-identical!
		srS := mdl.NewStreamRunner(StreamConfig{CoreFrames: 96, HaloFrames: 32, Workers: 1})
		srM := mdl.NewStreamRunner(StreamConfig{CoreFrames: 96, HaloFrames: 32, Workers: 3})
		for f := 0; f < T; f++ {
			row := mel[f*128 : (f+1)*128]
			srS.PushMelFrame(row)
			srM.PushMelFrame(row)
		}
		outS := srS.Finish()
		outM := srM.Finish()
		if outS.T != T || outM.T != T {
			t.Fatalf("family %s multi-chunk T mismatch: %d vs %d", fam, outS.T, outM.T)
		}
		for i := 0; i < T; i++ {
			if outS.BeatLogit[i] != outM.BeatLogit[i] || outS.DownLogit[i] != outM.DownLogit[i] {
				t.Fatalf("family %s 1-worker vs 3-worker mismatch at %d", fam, i)
			}
		}
	}
}

func TestActivationKernelsTailsAndSaturation(t *testing.T) {
	// Exercise every remainder with unaligned buffers and row padding. Use
	// scalar references throughout, including beyond both LUT endpoints.
	input := []float32{-2.5, -100, 100, 0, -8, 8, 0.25, -0.75, 2.5, -3, 1}
	gates := []float32{-17, -100, 100, 0, -16, 16, -2, 3, -1, 1, 0.1}
	check := func(name string, got, want []float32, tol float64) {
		t.Helper()
		for i, v := range got {
			if d := math.Abs(float64(v - want[i])); math.IsNaN(d) || d > tol {
				t.Fatalf("%s[%d]: got %g, want %g (tol %g)", name, i, v, want[i], tol)
			}
		}
	}
	for n := 1; n <= len(input); n++ {
		x := append([]float32{-3}, input...)
		x = append(x, -3)
		ref := append([]float32(nil), x...)
		geluInplaceFast(x[1:], n)
		geluInplaceScalar(ref[1:], n)
		check("gelu", x, ref, 6e-4)
		check("gelu end", x[n+1:], ref[n+1:], 0)

		stride := n + 3
		rows, bias := make([]float32, 2*stride), make([]float32, n)
		for i := range rows {
			rows[i] = -3
		}
		for i, v := range input[:n] {
			bias[i] = float32(i+1) * 0.25
			rows[i], rows[stride+i] = v-bias[i], -v
		}
		ref = append([]float32(nil), rows...)
		addBiasGeluRowsFast(rows, bias, 2, n, stride)
		addBiasGeluRowsScalar(ref, bias, 2, n, stride)
		check("bias", rows, ref, 6e-4)
		for _, r := range []int{0, stride} {
			check("padding", rows[r+n:r+stride], ref[r+n:r+stride], 0)
		}

		y := make([]float32, n+3)
		ref = make([]float32, len(y))
		for i := range y {
			y[i], ref[i] = float32(i), float32(i)
		}
		a := make([]float32, n)
		for i := range a {
			a[i] = float32(i + 1)
		}
		zeros := make([]float32, n)
		gluResidualRowFast(y, a, gates, zeros, zeros, n)
		gluResidualRowScalar(ref, a, gates, zeros, zeros, n)
		check("glu", y, ref, 1e-4)
		check("glu end", y[n:], ref[n:], 0)

		if runtime.GOARCH == "arm64" && n == 4 {
			// These lanes distinguish the ARMv7 approximations from scalar
			// fallback: erf GELU at -2.5 differs by 4.4e-4, and the LUT
			// clips sigmoid(-17) to zero while NEON clamps only at -86.
			const z = -2.5
			gelu := z / (1 + math.Exp(-z*(1.5957691216+0.0713548163*z*z)))
			if math.Abs(float64(x[1])-gelu) > 2e-6 {
				t.Errorf("GELU vector lane: got %g, want %g", x[1], gelu)
			}
			if math.Abs(float64(rows[0])-gelu) > 2e-6 {
				t.Errorf("bias + GELU vector lane: got %g, want %g", rows[0], gelu)
			}
			if sig := 1 / (1 + math.Exp(17)); math.Abs(float64(y[0])-sig) > 2e-5*sig {
				t.Errorf("GLU vector lane: got %g, want %g", y[0], sig)
			}
		}
	}
}
