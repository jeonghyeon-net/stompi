#include "textflag.h"

// ALLPASS is a section (a + 1/z) / (1 + a/z), in the transposed form: what
// comes out of x is where the state was, and the new state where x was.
#define ALLPASS(a, x, state) \
	VFMLA a.S4, x.S4, state.S4 \
	VFMLS a.S4, state.S4, x.S4

#define MOVE(from, to) VORR from.B16, from.B16, to.B16

// Each chain of four has its states in V1 to V4, and what comes out in V4.
#define FOUR \
	ALLPASS(V16, V0, V1) \
	ALLPASS(V17, V1, V2) \
	ALLPASS(V18, V2, V3) \
	ALLPASS(V19, V3, V4)

#define TWO \
	ALLPASS(V16, V0, V1) \
	ALLPASS(V17, V1, V2)

#define ARGUMENTS \
	MOVD out+0(FP), R0 \
	MOVD in+8(FP), R1 \
	MOVD frames+16(FP), R2 \
	MOVD sections+24(FP), R3 \
	MOVD state+32(FP), R4

#define LOAD4 \
	FLDPD (R3), (F16, F17) \
	FLDPD 16(R3), (F18, F19) \
	FLDPD (R4), (F1, F2) \
	FLDPD 16(R4), (F3, F4)

#define STORE4 \
	FSTPD (F1, F2), (R4) \
	FSTPD (F3, F4), 16(R4)

// What halves has the odd frames of a pair in the chain of the even ones.
#define SWAP(v) VREV64 v.S4, v.S4

// func double4(out, in *float32, frames int, sections, state *[4][2]float32)
TEXT ·double4(SB), NOSPLIT, $0-40
	ARGUMENTS
	LOAD4

frame:
	VLD1R.P 4(R1), [V0.S4]
	FOUR
	FMOVD.P F4, 8(R0)
	MOVE(V3, V4)
	MOVE(V2, V3)
	MOVE(V1, V2)
	MOVE(V0, V1)
	SUBS    $1, R2
	BNE     frame
	STORE4
	RET

// func double2(out, in *float32, frames int, sections, state *[2][2]float32)
TEXT ·double2(SB), NOSPLIT, $0-40
	ARGUMENTS
	FLDPD (R3), (F16, F17)
	FLDPD (R4), (F1, F2)

frame:
	VLD1R.P 4(R1), [V0.S4]
	TWO
	FMOVD.P F2, 8(R0)
	MOVE(V1, V2)
	MOVE(V0, V1)
	SUBS    $1, R2
	BNE     frame
	FSTPD (F1, F2), (R4)
	RET

// func halve4(out, in *float32, frames int, sections, state *[4][2]float32)
TEXT ·halve4(SB), NOSPLIT, $0-40
	ARGUMENTS
	LOAD4
	FMOVS $0.5, F20

frame:
	FMOVD.P 8(R1), F0
	SWAP(V0)
	FOUR
	VFADDP  V4.S4, V4.S4, V4.S4
	FMULS   F20, F4, F4
	FMOVS.P F4, 4(R0)
	MOVE(V3, V4)
	MOVE(V2, V3)
	MOVE(V1, V2)
	MOVE(V0, V1)
	SUBS    $1, R2
	BNE     frame
	STORE4
	RET

// func halve2(out, in *float32, frames int, sections, state *[2][2]float32)
TEXT ·halve2(SB), NOSPLIT, $0-40
	ARGUMENTS
	FLDPD (R3), (F16, F17)
	FLDPD (R4), (F1, F2)
	FMOVS $0.5, F20

frame:
	FMOVD.P 8(R1), F0
	SWAP(V0)
	TWO
	VFADDP  V2.S4, V2.S4, V2.S4
	FMULS   F20, F2, F2
	FMOVS.P F2, 4(R0)
	MOVE(V1, V2)
	MOVE(V0, V1)
	SUBS    $1, R2
	BNE     frame
	FSTPD (F1, F2), (R4)
	RET
