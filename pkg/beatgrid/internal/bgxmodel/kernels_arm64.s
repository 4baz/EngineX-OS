//go:build arm64

#include "textflag.h"

// Go 1.26 only names some ASIMD float operations. For the rest encode
// .4S instructions here with register numbers in Go order: Vm, Vn, Vd.
#define FMUL4S(m, n, d) WORD $(0x6e20dc00 | ((m)<<16) | ((n)<<5) | (d))
#define FADD4S(m, n, d) WORD $(0x4e20d400 | ((m)<<16) | ((n)<<5) | (d))

// func sgemmMicro4x8NEON64(a, w, c *float32, kPad, ldaBytes, ldcBytes int)
TEXT ·sgemmMicro4x8NEON64(SB), NOSPLIT, $0-48
	MOVD	a+0(FP), R0
	MOVD	ldaBytes+32(FP), R12
	ADD	R12, R0, R1
	ADD	R12, R1, R2
	ADD	R12, R2, R3
	MOVD	w+8(FP), R4
	MOVD	kPad+24(FP), R9
	LSR	$2, R9

	VEOR	V8.B16, V8.B16, V8.B16
	VEOR	V9.B16, V9.B16, V9.B16
	VEOR	V10.B16, V10.B16, V10.B16
	VEOR	V11.B16, V11.B16, V11.B16
	VEOR	V12.B16, V12.B16, V12.B16
	VEOR	V13.B16, V13.B16, V13.B16
	VEOR	V14.B16, V14.B16, V14.B16
	VEOR	V15.B16, V15.B16, V15.B16

sg64_4x8_loop:
	VLD1.P	16(R0), [V4.S4]
	VLD1.P	16(R1), [V5.S4]
	VLD1.P	16(R2), [V6.S4]
	VLD1.P	16(R3), [V7.S4]

	// k + 0
	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[0], V16.S4
	VDUP	V5.S[0], V17.S4
	VDUP	V6.S[0], V18.S4
	VDUP	V7.S[0], V19.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4
	VFMLA	V17.S4, V0.S4, V9.S4
	VFMLA	V17.S4, V1.S4, V13.S4
	VFMLA	V18.S4, V0.S4, V10.S4
	VFMLA	V18.S4, V1.S4, V14.S4
	VFMLA	V19.S4, V0.S4, V11.S4
	VFMLA	V19.S4, V1.S4, V15.S4

	// k + 1
	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[1], V16.S4
	VDUP	V5.S[1], V17.S4
	VDUP	V6.S[1], V18.S4
	VDUP	V7.S[1], V19.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4
	VFMLA	V17.S4, V0.S4, V9.S4
	VFMLA	V17.S4, V1.S4, V13.S4
	VFMLA	V18.S4, V0.S4, V10.S4
	VFMLA	V18.S4, V1.S4, V14.S4
	VFMLA	V19.S4, V0.S4, V11.S4
	VFMLA	V19.S4, V1.S4, V15.S4

	// k + 2
	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[2], V16.S4
	VDUP	V5.S[2], V17.S4
	VDUP	V6.S[2], V18.S4
	VDUP	V7.S[2], V19.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4
	VFMLA	V17.S4, V0.S4, V9.S4
	VFMLA	V17.S4, V1.S4, V13.S4
	VFMLA	V18.S4, V0.S4, V10.S4
	VFMLA	V18.S4, V1.S4, V14.S4
	VFMLA	V19.S4, V0.S4, V11.S4
	VFMLA	V19.S4, V1.S4, V15.S4

	// k + 3
	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[3], V16.S4
	VDUP	V5.S[3], V17.S4
	VDUP	V6.S[3], V18.S4
	VDUP	V7.S[3], V19.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4
	VFMLA	V17.S4, V0.S4, V9.S4
	VFMLA	V17.S4, V1.S4, V13.S4
	VFMLA	V18.S4, V0.S4, V10.S4
	VFMLA	V18.S4, V1.S4, V14.S4
	VFMLA	V19.S4, V0.S4, V11.S4
	VFMLA	V19.S4, V1.S4, V15.S4

	SUBS	$1, R9
	BGT	sg64_4x8_loop

	MOVD	c+16(FP), R5
	MOVD	ldcBytes+40(FP), R12
	ADD	R12, R5, R6
	ADD	R12, R6, R7
	ADD	R12, R7, R8

	VST1.P	[V8.S4], 16(R5)
	VST1	[V12.S4], (R5)
	VST1.P	[V9.S4], 16(R6)
	VST1	[V13.S4], (R6)
	VST1.P	[V10.S4], 16(R7)
	VST1	[V14.S4], (R7)
	VST1.P	[V11.S4], 16(R8)
	VST1	[V15.S4], (R8)
	RET

// func sgemmMicro1x8NEON64(a, w, c *float32, kPad int)
TEXT ·sgemmMicro1x8NEON64(SB), NOSPLIT, $0-32
	MOVD	a+0(FP), R0
	MOVD	w+8(FP), R4
	MOVD	c+16(FP), R5
	MOVD	kPad+24(FP), R9
	LSR	$2, R9

	VEOR	V8.B16, V8.B16, V8.B16
	VEOR	V12.B16, V12.B16, V12.B16

sg64_1x8_loop:
	VLD1.P	16(R0), [V4.S4]

	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[0], V16.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4

	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[1], V16.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4

	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[2], V16.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4

	VLD1.P	32(R4), [V0.S4, V1.S4]
	VDUP	V4.S[3], V16.S4
	VFMLA	V16.S4, V0.S4, V8.S4
	VFMLA	V16.S4, V1.S4, V12.S4

	SUBS	$1, R9
	BGT	sg64_1x8_loop

	VST1.P	[V8.S4], 16(R5)
	VST1	[V12.S4], (R5)
	RET

// func diagSSMPassNEON64(x, buf, params, state *float32, T, hVec4, deltaRowBytes, addToBuf int)
TEXT ·diagSSMPassNEON64(SB), NOSPLIT, $0-64
	MOVD	x+0(FP), R0
	MOVD	buf+8(FP), R1
	MOVD	params+16(FP), R8
	MOVD	state+24(FP), R9
	MOVD	T+32(FP), R5
	MOVD	hVec4+40(FP), R12
	MOVD	deltaRowBytes+48(FP), R6
	MOVD	addToBuf+56(FP), R7

	CBNZ	R7, ssm64_bw_frame

ssm64_fw_frame:
	MOVD	R8, R2
	MOVD	R9, R3
	MOVD	R12, R4

ssm64_fw_ch:
	VLD1.P	16(R0), [V0.S4]
	VLD1.P	32(R2), [V2.S4, V3.S4]    // bnS, bnB
	VFMLA	V2.S4, V0.S4, V3.S4       // u = bnB + x*bnS
	VLD1.P	32(R2), [V4.S4, V5.S4]    // ar, ai
	VLD1.P	32(R2), [V6.S4, V7.S4]    // gam, cr
	VLD1.P	32(R2), [V8.S4, V9.S4]    // ci, skip
	VLD1	(R3), [V10.S4, V11.S4]    // sr, si
	FMUL4S(10, 4, 12)                 // ar*sr
	VFMLS	V11.S4, V5.S4, V12.S4     // ar*sr - ai*si
	VFMLA	V3.S4, V6.S4, V12.S4      // nsr
	FMUL4S(10, 5, 13)                 // ai*sr
	VFMLA	V11.S4, V4.S4, V13.S4     // nsi
	VST1.P	[V12.S4, V13.S4], 32(R3)  // store sr, si
	FMUL4S(12, 7, 14)                 // cr*nsr
	VFMLS	V13.S4, V8.S4, V14.S4     // cr*nsr - ci*nsi
	VFMLA	V3.S4, V9.S4, V14.S4      // y
	VST1.P	[V14.S4], 16(R1)          // buf = y
	SUBS	$1, R4
	BGT	ssm64_fw_ch

	ADD	R6, R0
	ADD	R6, R1
	SUBS	$1, R5
	BGT	ssm64_fw_frame
	RET

ssm64_bw_frame:
	MOVD	R8, R2
	MOVD	R9, R3
	MOVD	R12, R4

ssm64_bw_ch:
	VLD1.P	16(R0), [V0.S4]
	VLD1.P	32(R2), [V2.S4, V3.S4]
	VFMLA	V2.S4, V0.S4, V3.S4
	VLD1.P	32(R2), [V4.S4, V5.S4]
	VLD1.P	32(R2), [V6.S4, V7.S4]
	VLD1.P	32(R2), [V8.S4, V9.S4]
	VLD1	(R3), [V10.S4, V11.S4]
	FMUL4S(10, 4, 12)
	VFMLS	V11.S4, V5.S4, V12.S4
	VFMLA	V3.S4, V6.S4, V12.S4
	FMUL4S(10, 5, 13)
	VFMLA	V11.S4, V4.S4, V13.S4
	VST1.P	[V12.S4, V13.S4], 32(R3)
	FMUL4S(12, 7, 14)
	VFMLS	V13.S4, V8.S4, V14.S4
	VFMLA	V3.S4, V9.S4, V14.S4
	VLD1	(R1), [V15.S4]
	FADD4S(15, 14, 14)
	VST1.P	[V14.S4], 16(R1)
	SUBS	$1, R4
	BGT	ssm64_bw_ch

	ADD	R6, R0
	ADD	R6, R1
	SUBS	$1, R5
	BGT	ssm64_bw_frame
	RET

// As in kernels_arm.s, expand the polynomial and clamp constants once.
// V16..20 = c0..4, V21..26 = log2(e), 1, -86, 86, 127.5, 127,
// V27..28 = GELU linear and cubic coefficients.
#define LOAD_ACT \
	VLD1 (R3), [V28.S4, V29.S4, V30.S4, V31.S4]; \
	VDUP V28.S[0], V16.S4; \
	VDUP V28.S[1], V17.S4; \
	VDUP V28.S[2], V18.S4; \
	VDUP V28.S[3], V19.S4; \
	VDUP V29.S[0], V20.S4; \
	VDUP V29.S[1], V21.S4; \
	VDUP V29.S[2], V22.S4; \
	VDUP V29.S[3], V23.S4; \
	VDUP V30.S[0], V24.S4; \
	VDUP V30.S[1], V25.S4; \
	VDUP V30.S[2], V26.S4; \
	VDUP V30.S[3], V27.S4; \
	VDUP V31.S[0], V28.S4

#define FNEG4S(n, d) WORD $(0x6ea0f800 | ((n)<<5) | (d))
#define FMAX4S(m, n, d) WORD $(0x4e20f400 | ((m)<<16) | ((n)<<5) | (d))
#define FMIN4S(m, n, d) WORD $(0x4ea0f400 | ((m)<<16) | ((n)<<5) | (d))
#define FCVTZS4S(n, d) WORD $(0x4ea1b800 | ((n)<<5) | (d))
#define SCVTF4S(n, d) WORD $(0x4e21d800 | ((n)<<5) | (d))
#define FSUB4S(m, n, d) WORD $(0x4ea0d400 | ((m)<<16) | ((n)<<5) | (d))
#define FRECPE4S(n, d) WORD $(0x4ea1d800 | ((n)<<5) | (d))
#define FRECPS4S(m, n, d) WORD $(0x4e20fc00 | ((m)<<16) | ((n)<<5) | (d))

// y = clamp(-V1, -86, 86) * log2(e). Split 2^y into an exponent
// (V2, constructed as IEEE-754 bits) and a polynomial in the remainder V1.
#define EXP_NEG \
	FNEG4S(1, 1); \
	FMAX4S(23, 1, 1); \
	FMIN4S(24, 1, 1); \
	FMUL4S(21, 1, 1); \
	FADD4S(25, 1, 2); \
	FCVTZS4S(2, 2); \
	SCVTF4S(2, 3); \
	FADD4S(26, 1, 1); \
	FSUB4S(3, 1, 1); \
	VSHL $23, V2.S4, V2.S4; \
	FMUL4S(20, 1, 4); \
	FADD4S(19, 4, 4); \
	FMUL4S(1, 4, 4); \
	FADD4S(18, 4, 4); \
	FMUL4S(1, 4, 4); \
	FADD4S(17, 4, 4); \
	FMUL4S(1, 4, 4); \
	FADD4S(16, 4, 4); \
	FMUL4S(4, 2, 2)

// V0 *= sigmoid(V1) with two reciprocal refinement steps, like ARMv7.
#define GATE \
	EXP_NEG; \
	FADD4S(22, 2, 2); \
	FRECPE4S(2, 3); \
	FRECPS4S(3, 2, 4); \
	FMUL4S(4, 3, 3); \
	FRECPS4S(3, 2, 4); \
	FMUL4S(4, 3, 3); \
	FMUL4S(3, 0, 0)

// V0 = x * sigmoid(x * (1.5957691216 + 0.0713548163*x*x)).
#define GELU \
	FMUL4S(0, 0, 1); \
	FMUL4S(28, 1, 1); \
	FADD4S(27, 1, 1); \
	FMUL4S(0, 1, 1); \
	GATE

// func geluInplaceNEON64(x, coeffs *float32, n4 int)
TEXT ·geluInplaceNEON64(SB), NOSPLIT, $0-24
	MOVD	x+0(FP), R0
	MOVD	coeffs+8(FP), R3
	MOVD	n4+16(FP), R2
	LOAD_ACT
gelu64_loop:
	VLD1	(R0), [V0.S4]
	GELU
	VST1.P	[V0.S4], 16(R0)
	SUBS	$1, R2
	BGT	gelu64_loop
	RET

// func addBiasGeluRowsNEON64(data, bias, coeffs *float32, rows, cols4, deltaRowBytes int)
TEXT ·addBiasGeluRowsNEON64(SB), NOSPLIT, $0-48
	MOVD	data+0(FP), R0
	MOVD	bias+8(FP), R8
	MOVD	coeffs+16(FP), R3
	MOVD	rows+24(FP), R2
	MOVD	cols4+32(FP), R9
	MOVD	deltaRowBytes+40(FP), R7
	LOAD_ACT
abg64_row:
	MOVD	R8, R1
	MOVD	R9, R6
abg64_col:
	VLD1	(R0), [V0.S4]
	VLD1.P	16(R1), [V1.S4]
	FADD4S(1, 0, 0)
	GELU
	VST1.P	[V0.S4], 16(R0)
	SUBS	$1, R6
	BGT	abg64_col
	ADD	R7, R0
	SUBS	$1, R2
	BGT	abg64_row
	RET

// func gluResidualNEON64(x, oA, oG, bA, bG, coeffs *float32, n4 int)
TEXT ·gluResidualNEON64(SB), NOSPLIT, $0-56
	MOVD	x+0(FP), R0
	MOVD	oA+8(FP), R1
	MOVD	oG+16(FP), R2
	MOVD	bA+24(FP), R4
	MOVD	bG+32(FP), R5
	MOVD	coeffs+40(FP), R3
	MOVD	n4+48(FP), R6
	LOAD_ACT
glu64_loop:
	VLD1.P	16(R1), [V0.S4]
	VLD1.P	16(R4), [V2.S4]
	VLD1.P	16(R2), [V1.S4]
	VLD1.P	16(R5), [V3.S4]
	VLD1	(R0), [V5.S4]
	FADD4S(2, 0, 0)
	FADD4S(3, 1, 1)
	GATE
	FADD4S(0, 5, 5)
	VST1.P	[V5.S4], 16(R0)
	SUBS	$1, R6
	BGT	glu64_loop
	RET
