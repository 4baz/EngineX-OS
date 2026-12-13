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
