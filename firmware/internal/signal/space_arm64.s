#include "textflag.h"

// TURN swaps the rows and the columns of a to d.
#define TURN(a, b, c, d) \
	VTRN1 b.S4, a.S4, V8.S4 \
	VTRN2 b.S4, a.S4, V9.S4 \
	VTRN1 d.S4, c.S4, V10.S4 \
	VTRN2 d.S4, c.S4, V11.S4 \
	VTRN1 V10.D2, V8.D2, a.D2 \
	VTRN1 V11.D2, V9.D2, b.D2 \
	VTRN2 V10.D2, V8.D2, c.D2 \
	VTRN2 V11.D2, V9.D2, d.D2

// LOSE takes a frame of four paths through one loss.
#define LOSE(v, low, more, pole) \
	VFSUB low.S4, v.S4, V12.S4 \
	VFMUL pole.S4, V12.S4, V12.S4 \
	VFADD V12.S4, low.S4, V14.S4 \
	VFADD V12.S4, V14.S4, low.S4 \
	VFMLA more.S4, V14.S4, v.S4

#define LOSSES(v, low1, low2, low3, more1, more2, more3, gain) \
	LOSE(v, low1, more1, V30) \
	LOSE(v, low2, more2, V31) \
	LOSE(v, low3, more3, V15) \
	VFMUL gain.S4, v.S4, v.S4

// func round(loop *loop, paths *[8][16]float32, left, right, intoLeft, intoRight *float32, fours int)
TEXT ·round(SB), NOSPLIT, $0-56
	MOVD   loop+0(FP), R0
	MOVD   paths+8(FP), R1
	MOVD   left+16(FP), R2
	MOVD   right+24(FP), R3
	MOVD   intoLeft+32(FP), R7
	MOVD   intoRight+40(FP), R8
	MOVD   fours+48(FP), R4
	MOVD   $64, R5
	MOVD   R0, R6
	VLD1.P 64(R6), [V16.S4, V17.S4, V18.S4, V19.S4] // lows
	VLD1.P 32(R6), [V20.S4, V21.S4]
	VLD1.P 64(R6), [V22.S4, V23.S4, V24.S4, V25.S4] // more
	VLD1.P 32(R6), [V26.S4, V27.S4]
	VLD1.P 32(R6), [V28.S4, V29.S4] // gain
	VLD1R.P 4(R6), [V30.S4] // poles
	VLD1R.P 4(R6), [V31.S4]
	VLD1R  (R6), [V15.S4]
	FMOVS  $0.25, F13
	VDUP   V13.S[0], V13.S4

four:
	MOVD   R1, R6
	VLD1.P (R6)(R5), [V0.S4]
	VLD1.P (R6)(R5), [V1.S4]
	VLD1.P (R6)(R5), [V2.S4]
	VLD1.P (R6)(R5), [V3.S4]
	VLD1.P (R6)(R5), [V4.S4]
	VLD1.P (R6)(R5), [V5.S4]
	VLD1.P (R6)(R5), [V6.S4]
	VLD1   (R6), [V7.S4]

	// the sides listen to every other path
	VLD1   (R2), [V8.S4]
	VLD1   (R3), [V9.S4]
	VFADD  V0.S4, V8.S4, V8.S4
	VFADD  V1.S4, V9.S4, V9.S4
	VFSUB  V2.S4, V8.S4, V8.S4
	VFSUB  V3.S4, V9.S4, V9.S4
	VFADD  V4.S4, V8.S4, V8.S4
	VFADD  V5.S4, V9.S4, V9.S4
	VFSUB  V6.S4, V8.S4, V8.S4
	VFSUB  V7.S4, V9.S4, V9.S4
	VST1.P [V8.S4], 16(R2)
	VST1.P [V9.S4], 16(R3)

	TURN(V0, V1, V2, V3)
	TURN(V4, V5, V6, V7)
	LOSSES(V0, V16, V18, V20, V22, V24, V26, V28)
	LOSSES(V4, V17, V19, V21, V23, V25, V27, V29)
	LOSSES(V1, V16, V18, V20, V22, V24, V26, V28)
	LOSSES(V5, V17, V19, V21, V23, V25, V27, V29)
	LOSSES(V2, V16, V18, V20, V22, V24, V26, V28)
	LOSSES(V6, V17, V19, V21, V23, V25, V27, V29)
	LOSSES(V3, V16, V18, V20, V22, V24, V26, V28)
	LOSSES(V7, V17, V19, V21, V23, V25, V27, V29)
	TURN(V0, V1, V2, V3)
	TURN(V4, V5, V6, V7)

	// a quarter of the sum of all goes off each
	VFADD  V1.S4, V0.S4, V8.S4
	VFADD  V3.S4, V2.S4, V9.S4
	VFADD  V5.S4, V4.S4, V10.S4
	VFADD  V7.S4, V6.S4, V11.S4
	VFADD  V9.S4, V8.S4, V8.S4
	VFADD  V11.S4, V10.S4, V10.S4
	VFADD  V10.S4, V8.S4, V8.S4
	VFMUL  V13.S4, V8.S4, V8.S4
	VLD1.P 16(R7), [V9.S4]
	VLD1.P 16(R8), [V10.S4]
	VFSUB  V8.S4, V9.S4, V9.S4
	VFSUB  V8.S4, V10.S4, V10.S4
	VFADD  V9.S4, V0.S4, V0.S4
	VFADD  V10.S4, V1.S4, V1.S4
	VFADD  V9.S4, V2.S4, V2.S4
	VFADD  V10.S4, V3.S4, V3.S4
	VFADD  V9.S4, V4.S4, V4.S4
	VFADD  V10.S4, V5.S4, V5.S4
	VFADD  V9.S4, V6.S4, V6.S4
	VFADD  V10.S4, V7.S4, V7.S4
	VST1.P [V0.S4], (R1)(R5)
	VST1.P [V1.S4], (R1)(R5)
	VST1.P [V2.S4], (R1)(R5)
	VST1.P [V3.S4], (R1)(R5)
	VST1.P [V4.S4], (R1)(R5)
	VST1.P [V5.S4], (R1)(R5)
	VST1.P [V6.S4], (R1)(R5)
	VST1   [V7.S4], (R1)
	SUB    $(7*64-16), R1
	SUBS   $1, R4
	BNE    four
	VST1.P [V16.S4, V17.S4, V18.S4, V19.S4], 64(R0)
	VST1   [V20.S4, V21.S4], (R0)
	RET
