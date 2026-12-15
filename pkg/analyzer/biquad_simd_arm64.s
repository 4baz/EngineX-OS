#include "textflag.h"

// The ASIMD instructions match the scalar ARM64 FMA rounding.
TEXT ·monoPeakNEON(SB), NOSPLIT, $0-40
	MOVD p+0(FP), R0
	MOVD s+8(FP), R1
	MOVD samples_base+16(FP), R2
	MOVD samples_len+24(FP), R3
	WORD $0xb4000423 // cbz x3, 84 <.text+0x84>
	WORD $0xad400420 // ldp q0, q1, [x1]
	WORD $0xad410c22 // ldp q2, q3, [x1, #32]
	WORD $0xad421424 // ldp q4, q5, [x1, #64]
	WORD $0xad431c26 // ldp q6, q7, [x1, #96]
	WORD $0xad442428 // ldp q8, q9, [x1, #128]
	WORD $0xad452c2a // ldp q10, q11, [x1, #160]
	WORD $0x3dc0302c // ldr q12, [x1, #192]
	WORD $0x3dc0000d // ldr q13, [x0]
	WORD $0x4ddfc84f // ld1r {v15.4s}, [x2], #4
	WORD $0x4ea51cae // mov v14.16b, v5.16b
	WORD $0x4e2fcc0e // fmla v14.4s, v0.4s, v15.4s
	WORD $0x6e2fdc25 // fmul v5.4s, v1.4s, v15.4s
	WORD $0x4eaecc65 // fmls v5.4s, v3.4s, v14.4s
	WORD $0x4e26d4a5 // fadd v5.4s, v5.4s, v6.4s
	WORD $0x6e2fdc46 // fmul v6.4s, v2.4s, v15.4s
	WORD $0x4eaecc86 // fmls v6.4s, v4.4s, v14.4s
	WORD $0x4ea0f9cf // fabs v15.4s, v14.4s
	WORD $0x4e0c1fef // mov v15.s[1], wzr
	WORD $0x4e2ff5ad // fmax v13.4s, v13.4s, v15.4s
	WORD $0x4eab1d6f // mov v15.16b, v11.16b
	WORD $0x4e2eccef // fmla v15.4s, v7.4s, v14.4s
	WORD $0x4eac1d8b // mov v11.16b, v12.16b
	WORD $0x4eafcd2b // fmls v11.4s, v9.4s, v15.4s
	WORD $0x6e2edd0c // fmul v12.4s, v8.4s, v14.4s
	WORD $0x4eafcd4c // fmls v12.4s, v10.4s, v15.4s
	WORD $0x4ea0f9ef // fabs v15.4s, v15.4s
	WORD $0x4e2ff5ad // fmax v13.4s, v13.4s, v15.4s
	WORD $0xf1000463 // subs x3, x3, #0x1
	WORD $0x54fffd81 // b.ne 24 <.text+0x24> // b.any
	WORD $0xad029825 // stp q5, q6, [x1, #80]
	WORD $0xad05b02b // stp q11, q12, [x1, #176]
	WORD $0x3d80000d // str q13, [x0]
	RET

// Float64 low/high lanes; operation rounding mirrors Go/arm64's scalar FMA.
TEXT ·wavePairASIMD(SB), NOSPLIT, $0-48
	MOVD stats+0(FP), R0
	MOVD first+8(FP), R1
	MOVD second+16(FP), R2
	MOVD samples_base+24(FP), R3
	MOVD samples_len+32(FP), R4
	WORD $0xb4000484 // cbz	x4, 90 <wavePairASIMD+0x90>
	WORD $0xad400420 // ldp	q0, q1, [x1]
	WORD $0xad410c22 // ldp	q2, q3, [x1, #32]
	WORD $0xad421424 // ldp	q4, q5, [x1, #64]
	WORD $0x3dc01826 // ldr	q6, [x1, #96]
	WORD $0xad402047 // ldp	q7, q8, [x2]
	WORD $0xad412849 // ldp	q9, q10, [x2, #32]
	WORD $0xad42304b // ldp	q11, q12, [x2, #64]
	WORD $0x3dc0184d // ldr	q13, [x2, #96]
	WORD $0x6d405013 // ldp	d19, d20, [x0]
	WORD $0xbc40446e // ldr	s14, [x3], #4
	WORD $0x1e22c1ce // fcvt	d14, s14
	WORD $0x4e0805ce // dup	v14.2d, v14.d[0]
	WORD $0x4ea51caf // mov	v15.16b, v5.16b
	WORD $0x4e6ecc0f // fmla	v15.2d, v0.2d, v14.2d
	WORD $0x6e6edc25 // fmul	v5.2d, v1.2d, v14.2d
	WORD $0x4eefcc65 // fmls	v5.2d, v3.2d, v15.2d
	WORD $0x4e66d4a5 // fadd	v5.2d, v5.2d, v6.2d
	WORD $0x6e6edc46 // fmul	v6.2d, v2.2d, v14.2d
	WORD $0x4eefcc86 // fmls	v6.2d, v4.2d, v15.2d
	WORD $0x4eac1d90 // mov	v16.16b, v12.16b
	WORD $0x4e6fccf0 // fmla	v16.2d, v7.2d, v15.2d
	WORD $0x6e6fdd0c // fmul	v12.2d, v8.2d, v15.2d
	WORD $0x4ef0cd4c // fmls	v12.2d, v10.2d, v16.2d
	WORD $0x4e6dd58c // fadd	v12.2d, v12.2d, v13.2d
	WORD $0x6e6fdd2d // fmul	v13.2d, v9.2d, v15.2d
	WORD $0x4ef0cd6d // fmls	v13.2d, v11.2d, v16.2d
	WORD $0x0e616a11 // fcvtn	v17.2s, v16.2d
	WORD $0x0ea0fa32 // fabs	v18.2s, v17.2s
	WORD $0x0e32c673 // fmaxnm	v19.2s, v19.2s, v18.2s
	WORD $0x0e31ce34 // fmla	v20.2s, v17.2s, v17.2s
	WORD $0xf1000484 // subs	x4, x4, #0x1
	WORD $0x54fffd41 // b.ne	28 <wavePairASIMD+0x28>  // b.any
	WORD $0xad029825 // stp	q5, q6, [x1, #80]
	WORD $0xad02b44c // stp	q12, q13, [x2, #80]
	WORD $0x6d005013 // stp	d19, d20, [x0]
	RET

// Float64 low/high lanes; operation rounding mirrors Go/arm64's scalar FMA.
TEXT ·overviewPairASIMD(SB), NOSPLIT, $0-40
	MOVD stats+0(FP), R0
	MOVD pair+8(FP), R1
	MOVD samples_base+16(FP), R2
	MOVD samples_len+24(FP), R3
	WORD $0xb4000343 // cbz	x3, fc <overviewPairASIMD+0x68>
	WORD $0xad400420 // ldp	q0, q1, [x1]
	WORD $0xad410c22 // ldp	q2, q3, [x1, #32]
	WORD $0xad421424 // ldp	q4, q5, [x1, #64]
	WORD $0x3dc01826 // ldr	q6, [x1, #96]
	WORD $0x3dc00013 // ldr	q19, [x0]
	WORD $0xfd400814 // ldr	d20, [x0, #16]
	WORD $0xbc40444e // ldr	s14, [x2], #4
	WORD $0x1e22c1ce // fcvt	d14, s14
	WORD $0x4e0805ce // dup	v14.2d, v14.d[0]
	WORD $0x4ea51caf // mov	v15.16b, v5.16b
	WORD $0x4e6ecc0f // fmla	v15.2d, v0.2d, v14.2d
	WORD $0x6e6edc25 // fmul	v5.2d, v1.2d, v14.2d
	WORD $0x4eefcc65 // fmls	v5.2d, v3.2d, v15.2d
	WORD $0x4e66d4a5 // fadd	v5.2d, v5.2d, v6.2d
	WORD $0x6e6edc46 // fmul	v6.2d, v2.2d, v14.2d
	WORD $0x4eefcc86 // fmls	v6.2d, v4.2d, v15.2d
	WORD $0x4e6fcdf3 // fmla	v19.2d, v15.2d, v15.2d
	WORD $0x5e1805f2 // mov	d18, v15.d[1]
	WORD $0x1e60c252 // fabs	d18, d18
	WORD $0x1e722a94 // fadd	d20, d20, d18
	WORD $0xf1000463 // subs	x3, x3, #0x1
	WORD $0x54fffe21 // b.ne	b0 <overviewPairASIMD+0x1c>  // b.any
	WORD $0xad029825 // stp	q5, q6, [x1, #80]
	WORD $0x3d800013 // str	q19, [x0]
	WORD $0xfd000814 // str	d20, [x0, #16]
	RET

// Single-pass bit-exact 3-band float64 overview (ASIMD pair for low/high + pinned scalar FMA DF2T for midHP/midLP).
TEXT ·overviewAll3BandsASIMD(SB), NOSPLIT, $0-56
	MOVD	stats+0(FP), R0
	MOVD	pair+8(FP), R1
	MOVD	midHP+16(FP), R2
	MOVD	midLP+24(FP), R3
	MOVD	samples_base+32(FP), R4
	MOVD	samples_len+40(FP), R5
	CBZ	R5, ov64_done

	// pair: v0..v6
	WORD	$0xad400420 // ldp q0, q1, [x1]
	WORD	$0xad410c22 // ldp q2, q3, [x1, #32]
	WORD	$0xad421424 // ldp q4, q5, [x1, #64]
	WORD	$0x3dc01826 // ldr q6, [x1, #96]

	// midHP: d7..d13
	WORD	$0x6d402047 // ldp d7, d8, [x2]
	WORD	$0x6d412849 // ldp d9, d10, [x2, #16]
	WORD	$0x6d42304b // ldp d11, d12, [x2, #32]
	WORD	$0xfd40184d // ldr d13, [x2, #48]

	// midLP: d21..d27
	WORD	$0x6d405875 // ldp d21, d22, [x3]
	WORD	$0x6d416077 // ldp d23, d24, [x3, #16]
	WORD	$0x6d426879 // ldp d25, d26, [x3, #32]
	WORD	$0xfd40187b // ldr d27, [x3, #48]

	// stats = [sl, sm, sh, ah] -> v19={sl, sh}, d17=sm, d20=ah
	WORD	$0xfd400013 // ldr d19, [x0]
	WORD	$0x91004009 // add x9, x0, #16
	WORD	$0x4d408533 // ld1 {v19.d}[1], [x9]
	WORD	$0xfd400411 // ldr d17, [x0, #8]
	WORD	$0xfd400c14 // ldr d20, [x0, #24]

ov64_loop:
	WORD	$0xbc40448e // ldr s14, [x4], #4
	WORD	$0x1e22c1ce // fcvt d14, s14
	WORD	$0x4e0805ce // dup v14.2d, v14.d[0]

	// low + high vector step
	WORD	$0x4ea51caf // mov v15.16b, v5.16b
	WORD	$0x4e6ecc0f // fmla v15.2d, v0.2d, v14.2d
	WORD	$0x6e6edc25 // fmul v5.2d, v1.2d, v14.2d
	WORD	$0x4eefcc65 // fmls v5.2d, v3.2d, v15.2d
	WORD	$0x4e66d4a5 // fadd v5.2d, v5.2d, v6.2d
	WORD	$0x6e6edc46 // fmul v6.2d, v2.2d, v14.2d
	WORD	$0x4eefcc86 // fmls v6.2d, v4.2d, v15.2d
	WORD	$0x4e6fcdf3 // fmla v19.2d, v15.2d, v15.2d
	WORD	$0x5e1805f2 // mov d18, v15.d[1]
	WORD	$0x1e60c252 // fabs d18, d18
	WORD	$0x1e722a94 // fadd d20, d20, d18

	// midHP scalar FMA step -> d16
	WORD	$0x1f4e30f0 // fmadd d16, d7, d14, d12
	WORD	$0x1e6809d2 // fmul d18, d14, d8
	WORD	$0x1f50c952 // fmsub d18, d10, d16, d18
	WORD	$0x1e6d2a4c // fadd d12, d18, d13
	WORD	$0x1e6909cd // fmul d13, d14, d9
	WORD	$0x1f50b56d // fmsub d13, d11, d16, d13

	// midLP scalar FMA step -> d28, sm in d17
	WORD	$0x1f506abc // fmadd d28, d21, d16, d26
	WORD	$0x1e760a1d // fmul d29, d16, d22
	WORD	$0x1f5cf71d // fmsub d29, d24, d28, d29
	WORD	$0x1e7b2bba // fadd d26, d29, d27
	WORD	$0x1e770a1b // fmul d27, d16, d23
	WORD	$0x1f5cef3b // fmsub d27, d25, d28, d27
	WORD	$0x1f5c4791 // fmadd d17, d28, d28, d17

	SUBS	$1, R5
	BNE	ov64_loop

	WORD	$0xad029825 // stp q5, q6, [x1, #80]
	WORD	$0xfd00144c // str d12, [x2, #40]
	WORD	$0xfd00184d // str d13, [x2, #48]
	WORD	$0xfd00147a // str d26, [x3, #40]
	WORD	$0xfd00187b // str d27, [x3, #48]
	WORD	$0xfd000013 // str d19, [x0]
	WORD	$0x4d008533 // st1 {v19.d}[1], [x9]
	WORD	$0xfd000411 // str d17, [x0, #8]
	WORD	$0xfd000c14 // str d20, [x0, #24]

ov64_done:
	RET

