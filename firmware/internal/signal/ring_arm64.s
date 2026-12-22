#include "textflag.h"

// The last line of memory that a block reads is followed by what the next one
// will: PRFM asks for it now, so that nobody has to wait for it then.

// FRAME loads the four frames around the place at R3 and goes on to the next.
#define FRAME(to) \
	LSR   $32, R3, R7 \
	AND   R5, R7 \
	ADD   R7<<2, R2, R7 \
	FMOVQ (R7), to \
	ADD   R4, R3

// func glide(out *float32, fours int, frames *float32, at, step int64, mask int)
TEXT ·glide(SB), NOSPLIT, $0-48
	MOVD  out+0(FP), R0
	MOVD  fours+8(FP), R1
	MOVD  frames+16(FP), R2
	MOVD  at+24(FP), R3
	MOVD  step+32(FP), R4
	MOVD  mask+40(FP), R5
	ADD   R4, R3, R6
	VMOV  R3, V20.S[0]
	VMOV  R6, V20.S[1]
	ADD   R4, R6
	VMOV  R6, V20.S[2]
	ADD   R4, R6
	VMOV  R6, V20.S[3]
	LSL   $2, R4, R6
	VDUP  R6, V21.S4
	MOVW  $0x2f800000, R6 // 2^-32
	VDUP  R6, V22.S4
	FMOVS $0.5, F23
	VDUP  V23.S[0], V23.S4
	FMOVS $1.5, F24
	VDUP  V24.S[0], V24.S4

four:
	FRAME(F0)
	FRAME(F1)
	FRAME(F2)
	FRAME(F3)
	VUCVTF V20.S4, V16.S4
	VFMUL  V22.S4, V16.S4, V16.S4
	VADD   V21.S4, V20.S4, V20.S4
	VTRN1  V1.S4, V0.S4, V4.S4
	VTRN2  V1.S4, V0.S4, V5.S4
	VTRN1  V3.S4, V2.S4, V6.S4
	VTRN2  V3.S4, V2.S4, V7.S4
	VTRN1  V6.D2, V4.D2, V0.D2
	VTRN1  V7.D2, V5.D2, V1.D2
	VTRN2  V6.D2, V4.D2, V2.D2
	VTRN2  V7.D2, V5.D2, V3.D2

	// a cubic Hermite curve through the middle two
	VFSUB  V0.S4, V2.S4, V4.S4
	VFMUL  V23.S4, V4.S4, V4.S4
	VFSUB  V0.S4, V3.S4, V6.S4
	VFMUL  V23.S4, V6.S4, V6.S4
	VFSUB  V2.S4, V1.S4, V7.S4
	VFMLA  V24.S4, V7.S4, V6.S4
	VFSUB  V1.S4, V0.S4, V5.S4
	VFADD  V4.S4, V5.S4, V5.S4
	VFSUB  V6.S4, V5.S4, V5.S4
	VFMLA  V16.S4, V6.S4, V5.S4
	VFMLA  V16.S4, V5.S4, V4.S4
	VFMLA  V16.S4, V4.S4, V1.S4
	VST1.P [V1.S4], 16(R0)
	SUBS   $1, R1
	BNE    four
	PRFM   64(R7), PLDL2KEEP
	PRFM   128(R7), PLDL2KEEP
	RET

// func tap(out, past *float32, fours int, gain float32)
TEXT ·tap(SB), NOSPLIT, $0-28
	MOVD  out+0(FP), R0
	MOVD  past+8(FP), R1
	MOVD  fours+16(FP), R2
	FMOVS gain+24(FP), F2
	VDUP  V2.S[0], V2.S4

four:
	VLD1.P 16(R1), [V0.S4]
	VLD1   (R0), [V1.S4]
	VFMLA  V0.S4, V2.S4, V1.S4
	VST1.P [V1.S4], 16(R0)
	SUBS   $1, R2
	BNE    four
	PRFM   64(R1), PLDL2KEEP
	PRFM   128(R1), PLDL2KEEP
	RET

// func allpass(input, past, next *float32, fours int, gain, keep float32)
TEXT ·allpass(SB), NOSPLIT, $0-40
	MOVD  input+0(FP), R0
	MOVD  past+8(FP), R1
	MOVD  next+16(FP), R2
	MOVD  fours+24(FP), R3
	FMOVS gain+32(FP), F2
	VDUP  V2.S[0], V2.S4
	FMOVS keep+36(FP), F3
	VDUP  V3.S[0], V3.S4

four:
	VLD1.P 16(R1), [V0.S4]
	VLD1   (R0), [V1.S4]
	VFMUL  V3.S4, V0.S4, V0.S4
	VFMLS  V0.S4, V2.S4, V1.S4
	VFMLA  V1.S4, V2.S4, V0.S4
	VST1.P [V1.S4], 16(R2)
	VST1.P [V0.S4], 16(R0)
	SUBS   $1, R3
	BNE    four
	PRFM   64(R1), PLDL2KEEP
	PRFM   128(R1), PLDL2KEEP
	RET
