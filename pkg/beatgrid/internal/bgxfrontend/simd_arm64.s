//go:build arm64

#include "textflag.h"

// Go 1.26 does not accept these vector FP mnemonics. Use ASIMD encodings
// with vector register numbers in Go operand order: Vd.4s = Vn.4s op Vm.4s.
#define FADD4S(m, n, d) WORD $(0x4e20d400 | ((m)<<16) | ((n)<<5) | (d))
#define FSUB4S(m, n, d) WORD $(0x4ea0d400 | ((m)<<16) | ((n)<<5) | (d))
#define FMUL4S(m, n, d) WORD $(0x6e20dc00 | ((m)<<16) | ((n)<<5) | (d))

// func dotF32NEON64(a, b *float32, n int) float32
TEXT ·dotF32NEON64(SB), NOSPLIT, $0-28
	MOVD	a+0(FP), R0
	MOVD	b+8(FP), R1
	MOVD	n+16(FP), R2

	VEOR	V8.B16, V8.B16, V8.B16
	VEOR	V9.B16, V9.B16, V9.B16
	VEOR	V10.B16, V10.B16, V10.B16
	VEOR	V11.B16, V11.B16, V11.B16

	CMP	$16, R2
	BLT	dot64_4_check

dot64_16_loop:
	VLD1.P	32(R0), [V0.S4, V1.S4]
	VLD1.P	32(R1), [V4.S4, V5.S4]
	VFMLA	V4.S4, V0.S4, V8.S4
	VFMLA	V5.S4, V1.S4, V9.S4
	VLD1.P	32(R0), [V2.S4, V3.S4]
	VLD1.P	32(R1), [V6.S4, V7.S4]
	VFMLA	V6.S4, V2.S4, V10.S4
	VFMLA	V7.S4, V3.S4, V11.S4
	SUB	$16, R2
	CMP	$16, R2
	BGE	dot64_16_loop

	FADD4S(9, 8, 8)
	FADD4S(11, 10, 10)
	FADD4S(10, 8, 8)

dot64_4_check:
	CMP	$4, R2
	BLT	dot64_reduce

dot64_4_loop:
	VLD1.P	16(R0), [V0.S4]
	VLD1.P	16(R1), [V4.S4]
	VFMLA	V4.S4, V0.S4, V8.S4
	SUB	$4, R2
	CMP	$4, R2
	BGE	dot64_4_loop

dot64_reduce:
	// Horizontal sum of V8.S4 into F0 (s0)
	WORD	$0x6e28d500 // faddp v0.4s, v8.4s, v8.4s
	WORD	$0x2e20d400 // faddp v0.2s, v0.2s, v0.2s

	CBZ	R2, dot64_done

dot64_1_loop:
	FMOVS.P	4(R0), F1
	FMOVS.P	4(R1), F2
	FMULS	F2, F1, F1
	FADDS	F1, F0, F0
	SUBS	$1, R2
	BNE	dot64_1_loop

dot64_done:
	FMOVS	F0, ret+24(FP)
	RET

// func resampleDecim2SymNEON64(src, fHalf *float32, fCenter float32, dst *float32, nOut, half int)
// Requires nOut > 0, nOut % 4 == 0, half > 0.
TEXT ·resampleDecim2SymNEON64(SB), NOSPLIT, $0-48
	MOVD	src+0(FP), R0
	MOVD	fHalf+8(FP), R1
	FMOVS	fCenter+16(FP), F15
	MOVD	dst+24(FP), R2
	MOVD	nOut+32(FP), R3
	MOVD	half+40(FP), R4

	VDUP	V15.S[0], V15.S4
	LSL	$3, R4, R12     // 2 * half * 4 bytes
	LSL	$2, R4, R11     // half * 4 bytes

res64_outer:
	ADD	R11, R0, R6
	VLD2	(R6), [V0.S4, V1.S4]
	FMUL4S(15, 0, 8)
	VEOR	V9.B16, V9.B16, V9.B16

	MOVD	R0, R6
	ADD	R12, R0, R7
	MOVD	R1, R8
	MOVD	R4, R9

	CMP	$2, R9
	BLT	res64_k_tail

res64_k2_loop:
	VLD1.P	8(R8), [V12.S2]
	VDUP	V12.S[0], V13.S4
	VDUP	V12.S[1], V14.S4

	VLD2	(R6), [V0.S4, V1.S4]
	VLD2	(R7), [V2.S4, V3.S4]
	FADD4S(2, 0, 0)
	VFMLA	V13.S4, V0.S4, V8.S4
	ADD	$4, R6
	SUB	$4, R7

	VLD2	(R6), [V0.S4, V1.S4]
	VLD2	(R7), [V2.S4, V3.S4]
	FADD4S(2, 0, 0)
	VFMLA	V14.S4, V0.S4, V9.S4
	ADD	$4, R6
	SUB	$4, R7

	SUB	$2, R9
	CMP	$2, R9
	BGE	res64_k2_loop

res64_k_tail:
	CMP	$1, R9
	BLT	res64_store
	FMOVS	(R8), F13
	VDUP	V13.S[0], V13.S4
	VLD2	(R6), [V0.S4, V1.S4]
	VLD2	(R7), [V2.S4, V3.S4]
	FADD4S(2, 0, 0)
	VFMLA	V13.S4, V0.S4, V8.S4

res64_store:
	FADD4S(9, 8, 8)
	VST1.P	[V8.S4], 16(R2)
	ADD	$32, R0
	SUBS	$4, R3
	BGT	res64_outer
	RET

// func magScaleF32NEON64(re, im, dst *float32, scale float32, n int)
// n is a positive multiple of four.
TEXT ·magScaleF32NEON64(SB), NOSPLIT, $0-40
	MOVD	re+0(FP), R0
	MOVD	im+8(FP), R1
	MOVD	dst+16(FP), R2
	FMOVS	scale+24(FP), F2
	MOVD	n+32(FP), R3
	VDUP	V2.S[0], V2.S4

mag64_loop:
	VLD1.P	16(R0), [V0.S4]
	VLD1.P	16(R1), [V1.S4]
	FMUL4S(0, 0, 0)
	VFMLA	V1.S4, V1.S4, V0.S4
	WORD	$0x6ea1f800 // fsqrt v0.4s, v0.4s
	FMUL4S(2, 0, 0)
	VST1.P	[V0.S4], 16(R2)
	SUBS	$4, R3
	BGT	mag64_loop
	RET

// func onsetFluxNEON64(re, im, prevLog, coeffs *float32, n, initOnly int) float32
// n is a positive multiple of four. Keep four independent flux accumulators.
TEXT ·onsetFluxNEON64(SB), NOSPLIT, $0-52
	MOVD	re+0(FP), R0
	MOVD	im+8(FP), R1
	MOVD	prevLog+16(FP), R2
	MOVD	coeffs+24(FP), R4
	MOVD	n+32(FP), R3
	MOVD	initOnly+40(FP), R5

	VLD1	(R4), [V4.S4, V5.S4]
	VDUP	V4.S[0], V8.S4   // c8
	VDUP	V4.S[1], V9.S4
	VDUP	V4.S[2], V10.S4
	VDUP	V4.S[3], V11.S4
	VDUP	V5.S[0], V12.S4
	VDUP	V5.S[1], V13.S4
	VDUP	V5.S[2], V14.S4  // c2
	VDUP	V5.S[3], V15.S4  // ln2

	MOVD	$0x42c80000, R6  // 100.0
	VDUP	R6, V16.S4
	MOVD	$0x3f800000, R6  // 1.0
	VDUP	R6, V17.S4
	MOVD	$0x004afb0d, R6  // 0x3f800000 - 0x3f3504f3
	VDUP	R6, V18.S4
	MOVD	$127, R6
	VDUP	R6, V19.S4
	MOVD	$0x007fffff, R6
	VDUP	R6, V20.S4
	MOVD	$0x3f3504f3, R6
	VDUP	R6, V21.S4
	VEOR	V22.B16, V22.B16, V22.B16
	VEOR	V23.B16, V23.B16, V23.B16
	MOVD	$0x3a83126f, R6  // 1e-3
	VDUP	R6, V24.S4
	MOVD	$0x3f000000, R6  // 0.5
	VDUP	R6, V25.S4

onset64_loop:
	VLD1.P	16(R0), [V0.S4]
	VLD1.P	16(R1), [V1.S4]
	FMUL4S(0, 0, 0)
	VFMLA	V1.S4, V1.S4, V0.S4
	WORD	$0x6ea1f800 // fsqrt v0.4s, v0.4s
	FMUL4S(16, 0, 0)    // x = 100 * mag

	// fastLog1pf32: decompose 1+x into 2^e * (1+f).
	FADD4S(17, 0, 1)
	VADD	V18.S4, V1.S4, V2.S4
	VUSHR	$23, V2.S4, V3.S4
	VSUB	V19.S4, V3.S4, V3.S4
	WORD	$0x4e21d863 // scvtf v3.4s, v3.4s (e)
	VAND	V20.B16, V2.B16, V2.B16
	VADD	V21.S4, V2.S4, V2.S4
	FSUB4S(17, 2, 2)    // f

	// Degree-8 Horner polynomial; retain the scalar small-x path to
	// avoid losing very quiet bins when 1+x rounds to exactly one.
	VMOV	V9.B16, V6.B16
	VFMLA	V8.S4, V2.S4, V6.S4
	VMOV	V10.B16, V7.B16
	VFMLA	V6.S4, V2.S4, V7.S4
	VMOV	V11.B16, V6.B16
	VFMLA	V7.S4, V2.S4, V6.S4
	VMOV	V12.B16, V7.B16
	VFMLA	V6.S4, V2.S4, V7.S4
	VMOV	V13.B16, V6.B16
	VFMLA	V7.S4, V2.S4, V6.S4
	VMOV	V14.B16, V7.B16
	VFMLA	V6.S4, V2.S4, V7.S4
	FMUL4S(2, 2, 4)
	VFMLA	V15.S4, V3.S4, V2.S4
	VFMLA	V7.S4, V4.S4, V2.S4  // e*ln2 + f + f*f*p
	WORD	$0x6ea0e71a // fcmgt v26.4s, v24.4s, v0.4s (x < 1e-3)
	VMOV	V17.B16, V5.B16
	VFMLS	V25.S4, V0.S4, V5.S4
	FMUL4S(0, 5, 5)
	VBIT	V26.B16, V5.B16, V2.B16

	CBNZ	R5, onset64_store
	VLD1	(R2), [V0.S4]
	FSUB4S(0, 2, 0)
	WORD	$0x4e36c400 // fmaxnm v0.4s, v0.4s, v22.4s (positive changes)
	FADD4S(0, 23, 23)

onset64_store:
	VST1.P	[V2.S4], 16(R2)
	SUBS	$4, R3
	BGT	onset64_loop

	// Same final reduction as arm: (lane0 + lane2) + (lane1 + lane3).
	VEXT	$8, V23.B16, V23.B16, V0.B16
	FADD4S(23, 0, 0)
	WORD	$0x2e20d400 // faddp v0.2s, v0.2s, v0.2s
	FMOVS	F0, ret+48(FP)
	RET

// func fft32Radix4StageNEON64(re, im, stageW *float32, nGroups, q int)
// Four butterflies per iteration. q is a positive multiple of four.
TEXT ·fft32Radix4StageNEON64(SB), NOSPLIT, $0-40
	MOVD	re+0(FP), R0
	MOVD	im+8(FP), R4
	MOVD	nGroups+24(FP), R11
	MOVD	q+32(FP), R9
	LSL	$2, R9, R9       // q * sizeof(float32)
	ADD	R9<<1, R9, R10   // skip 3*q floats after walking the first quarter

fft64_group:
	MOVD	stageW+16(FP), R8
	ADD	R9, R0, R1
	ADD	R9, R1, R2
	ADD	R9, R2, R3
	ADD	R9, R4, R5
	ADD	R9, R5, R6
	ADD	R9, R6, R7
	MOVD	R1, R12          // first quarter's end

fft64_inner:
	// Packed twiddles: [w1r(4), w1i(4), w2r(4), w2i(4), w3r(4), w3i(4)].
	// Multiply each complex input by its twiddle into V4:V5, V6:V7, V8:V9.
	VLD1.P	32(R8), [V0.S4, V1.S4]
	VLD1	(R1), [V2.S4]
	VLD1	(R5), [V3.S4]
	FMUL4S(0, 2, 4)
	FMUL4S(0, 3, 5)
	VFMLS	V1.S4, V3.S4, V4.S4
	VFMLA	V1.S4, V2.S4, V5.S4

	VLD1.P	32(R8), [V0.S4, V1.S4]
	VLD1	(R2), [V2.S4]
	VLD1	(R6), [V3.S4]
	FMUL4S(0, 2, 6)
	FMUL4S(0, 3, 7)
	VFMLS	V1.S4, V3.S4, V6.S4
	VFMLA	V1.S4, V2.S4, V7.S4

	VLD1.P	32(R8), [V0.S4, V1.S4]
	VLD1	(R3), [V2.S4]
	VLD1	(R7), [V3.S4]
	FMUL4S(0, 2, 8)
	FMUL4S(0, 3, 9)
	VFMLS	V1.S4, V3.S4, V8.S4
	VFMLA	V1.S4, V2.S4, V9.S4

	VLD1	(R0), [V0.S4]
	VLD1	(R4), [V1.S4]
	FADD4S(6, 0, 10)  // t0 = x0 + x2'
	FADD4S(7, 1, 11)
	FSUB4S(6, 0, 12)  // t1 = x0 - x2'
	FSUB4S(7, 1, 13)
	FADD4S(8, 4, 14)  // t2 = x1' + x3'
	FADD4S(9, 5, 15)
	FSUB4S(9, 5, 16)  // t3 = -i * (x1' - x3')
	FSUB4S(4, 8, 17)

	FADD4S(14, 10, 0)
	FADD4S(15, 11, 1)
	FSUB4S(14, 10, 2)
	FSUB4S(15, 11, 3)
	FADD4S(16, 12, 4)
	FADD4S(17, 13, 5)
	FSUB4S(16, 12, 6)
	FSUB4S(17, 13, 7)
	VST1.P	[V0.S4], 16(R0)
	VST1.P	[V1.S4], 16(R4)
	VST1.P	[V2.S4], 16(R2)
	VST1.P	[V3.S4], 16(R6)
	VST1.P	[V4.S4], 16(R1)
	VST1.P	[V5.S4], 16(R5)
	VST1.P	[V6.S4], 16(R3)
	VST1.P	[V7.S4], 16(R7)

	CMP	R12, R0
	BNE	fft64_inner
	ADD	R10, R0
	ADD	R10, R4
	SUBS	$1, R11
	BGT	fft64_group
	RET
