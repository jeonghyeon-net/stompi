#include "textflag.h"

// SWING takes four modes a frame on, struck by V16, and adds them to V17. What
// they were last is where they go next, so now and was change places.
#define SWING(now, was, turn, fall, gain) \
	VFMUL was.S4, fall.S4, was.S4 \
	VFMLA V16.S4, gain.S4, was.S4 \
	VFMLA now.S4, turn.S4, was.S4 \
	VFADD was.S4, V17.S4, V17.S4

#define FRAME(a, b, c, d, e, f, g, h) \
	VLD1R.P 4(R3), [V16.S4] \
	VLD1    (R4), [V17.S4] \
	SWING(a, b, V18, V22, V26) \
	SWING(c, d, V19, V23, V27) \
	SWING(e, f, V20, V24, V28) \
	SWING(g, h, V21, V25, V29) \
	VST1.P  [V17.S4], 16(R4)

// func swing(heard *[4]float32, struck *float32, pairs int, modes *Modes, count int)
TEXT ·swing(SB), NOSPLIT, $0-40
	MOVD heard+0(FP), R0
	MOVD struck+8(FP), R1
	MOVD pairs+16(FP), R2
	MOVD modes+24(FP), R5
	MOVD count+32(FP), R6

modes:
	MOVD   R5, R7
	VLD1.P 64(R7), [V0.S4, V1.S4, V2.S4, V3.S4]
	VLD1.P 64(R7), [V4.S4, V5.S4, V6.S4, V7.S4]
	VLD1.P 64(R7), [V18.S4, V19.S4, V20.S4, V21.S4]
	VLD1.P 64(R7), [V22.S4, V23.S4, V24.S4, V25.S4]
	VLD1.P 64(R7), [V26.S4, V27.S4, V28.S4, V29.S4]
	MOVD   R0, R4
	MOVD   R1, R3
	MOVD   R2, R8

pair:
	FRAME(V0, V4, V1, V5, V2, V6, V3, V7)
	FRAME(V4, V0, V5, V1, V6, V2, V7, V3)
	SUBS   $1, R8
	BNE    pair
	VST1.P [V0.S4, V1.S4, V2.S4, V3.S4], 64(R5)
	VST1   [V4.S4, V5.S4, V6.S4, V7.S4], (R5)
	MOVD   R7, R5
	SUBS   $1, R6
	BNE    modes
	RET
