#include "textflag.h"
TEXT ·monoPeakNEON(SB), NOSPLIT, $0-20
	MOVW p+0(FP), R0
	MOVW s+4(FP), R1
	MOVW samples_base+8(FP), R2
	MOVW samples_len+12(FP), R3
	WORD $0xe3530000 // cmp r3, #0
	WORD $0x0a000023 // beq 98 <.text+0x98>
	WORD $0xe3a04000 // mov r4, #0
	WORD $0xe1a05001 // mov r5, r1
	WORD $0xf425028d // vld1.32 {d0-d3}, [r5]!
	WORD $0xf425428d // vld1.32 {d4-d7}, [r5]!
	WORD $0xf425828d // vld1.32 {d8-d11}, [r5]!
	WORD $0xf425c28d // vld1.32 {d12-d15}, [r5]!
	WORD $0xf465028d // vld1.32 {d16-d19}, [r5]!
	WORD $0xf465428d // vld1.32 {d20-d23}, [r5]!
	WORD $0xf4658a8d // vld1.32 {d24-d25}, [r5]!
	WORD $0xf460aa8f // vld1.32 {d26-d27}, [r0]
	WORD $0xf4e2ecad // vld1.32 {d30[]-d31[]}, [r2]!
	WORD $0xf340cd7e // vmul.f32 q14, q0, q15
	WORD $0xf24ccdca // vadd.f32 q14, q14, q5
	WORD $0xf302ad7e // vmul.f32 q5, q1, q15
	WORD $0xf226ad7c // vmls.f32 q5, q3, q14
	WORD $0xf20aad4c // vadd.f32 q5, q5, q6
	WORD $0xf304cd7e // vmul.f32 q6, q2, q15
	WORD $0xf228cd7c // vmls.f32 q6, q4, q14
	WORD $0xf3f9e76c // vabs.f32 q15, q14
	WORD $0xee2e4b90 // vmov.32 d30[1], r4
	WORD $0xf24aafee // vmax.f32 q13, q13, q15
	WORD $0xf34eed7c // vmul.f32 q15, q7, q14
	WORD $0xf24eede6 // vadd.f32 q15, q15, q11
	WORD $0xf3426dfe // vmul.f32 q11, q9, q15
	WORD $0xf2686de6 // vsub.f32 q11, q12, q11
	WORD $0xf3408dfc // vmul.f32 q12, q8, q14
	WORD $0xf2648dfe // vmls.f32 q12, q10, q15
	WORD $0xf3f9e76e // vabs.f32 q15, q15
	WORD $0xf24aafee // vmax.f32 q13, q13, q15
	WORD $0xe2533001 // subs r3, r3, #1
	WORD $0x1affffea // bne 30 <.text+0x30>
	WORD $0xe2815050 // add r5, r1, #80 @ 0x50
	WORD $0xf405a28f // vst1.32 {d10-d13}, [r5]
	WORD $0xe28150b0 // add r5, r1, #176 @ 0xb0
	WORD $0xf445628f // vst1.32 {d22-d25}, [r5]
	WORD $0xf440aa8f // vst1.32 {d26-d27}, [r0]
	RET
