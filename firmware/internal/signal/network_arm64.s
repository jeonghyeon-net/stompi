#include "textflag.h"

// SUMS turns a and b into their sum and their difference.
#define SUMS(a, b) \
	VFADD b.S4, a.S4, V8.S4 \
	VFSUB b.S4, a.S4, b.S4 \
	VORR  V8.B16, V8.B16, a.B16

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

// DAMP takes a frame of four lines through their filters, whose states are in
// bright and low, and whose gains are in gain and lows.
#define DAMP(v, bright, low, gain, lows) \
	VFSUB bright.S4, v.S4, v.S4 \
	VFMLA v.S4, V24.S4, bright.S4 \
	VFSUB low.S4, bright.S4, V8.S4 \
	VFMLA V8.S4, V25.S4, low.S4 \
	VFMUL gain.S4, bright.S4, v.S4 \
	VFMLA lows.S4, low.S4, v.S4

// func mix(network *Network, lines *[8][32]float32, left, right *float32, fours int)
TEXT ·mix(SB), NOSPLIT, $0-40
	MOVD  network+0(FP), R0
	MOVD  lines+8(FP), R1
	MOVD  left+16(FP), R2
	MOVD  right+24(FP), R3
	MOVD  fours+32(FP), R4
	MOVD  $128, R5
	MOVD  R0, R6
	VLD1.P 64(R6), [V16.S4, V17.S4, V18.S4, V19.S4] // bright, low
	VLD1.P 64(R6), [V20.S4, V21.S4, V22.S4, V23.S4] // Gain, Lows
	VLD1.P 16(R6), [V26.S4] // levels
	VLD1R.P 4(R6), [V24.S4] // Damp
	VLD1R.P 4(R6), [V25.S4] // Split
	FMOVS  (R6), F27 // Louder
	FMOVS  $4.0, F8
	FMULS  F8, F27
	VDUP   V27.S[0], V27.S4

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
	VLD1   (R2), [V30.S4]
	VLD1   (R3), [V31.S4]

	// the sides listen to every other line
	VFSUB  V2.S4, V0.S4, V8.S4
	VFSUB  V6.S4, V4.S4, V9.S4
	VFADD  V9.S4, V8.S4, V8.S4
	VFSUB  V3.S4, V1.S4, V10.S4
	VFSUB  V7.S4, V5.S4, V11.S4
	VFADD  V11.S4, V10.S4, V10.S4
	VFMUL  V26.S4, V8.S4, V8.S4
	VFMUL  V26.S4, V10.S4, V10.S4
	VFADD  V27.S4, V26.S4, V26.S4
	VST1.P [V8.S4], 16(R2)
	VST1.P [V10.S4], 16(R3)

	SUMS(V0, V1)
	SUMS(V2, V3)
	SUMS(V4, V5)
	SUMS(V6, V7)
	SUMS(V0, V2)
	SUMS(V1, V3)
	SUMS(V4, V6)
	SUMS(V5, V7)
	SUMS(V0, V4)
	SUMS(V1, V5)
	SUMS(V2, V6)
	SUMS(V3, V7)

	TURN(V0, V1, V2, V3)
	TURN(V4, V5, V6, V7)
	DAMP(V0, V16, V18, V20, V22)
	DAMP(V4, V17, V19, V21, V23)
	DAMP(V1, V16, V18, V20, V22)
	DAMP(V5, V17, V19, V21, V23)
	DAMP(V2, V16, V18, V20, V22)
	DAMP(V6, V17, V19, V21, V23)
	DAMP(V3, V16, V18, V20, V22)
	DAMP(V7, V17, V19, V21, V23)
	TURN(V0, V1, V2, V3)
	TURN(V4, V5, V6, V7)

	VFADD  V30.S4, V0.S4, V0.S4
	VFADD  V31.S4, V1.S4, V1.S4
	VFADD  V30.S4, V2.S4, V2.S4
	VFADD  V31.S4, V3.S4, V3.S4
	VFADD  V30.S4, V4.S4, V4.S4
	VFADD  V31.S4, V5.S4, V5.S4
	VFADD  V30.S4, V6.S4, V6.S4
	VFADD  V31.S4, V7.S4, V7.S4
	VST1.P [V0.S4], (R1)(R5)
	VST1.P [V1.S4], (R1)(R5)
	VST1.P [V2.S4], (R1)(R5)
	VST1.P [V3.S4], (R1)(R5)
	VST1.P [V4.S4], (R1)(R5)
	VST1.P [V5.S4], (R1)(R5)
	VST1.P [V6.S4], (R1)(R5)
	VST1   [V7.S4], (R1)
	SUB    $(7*128-16), R1
	SUBS   $1, R4
	BNE    four
	VST1   [V16.S4, V17.S4, V18.S4, V19.S4], (R0)
	RET
