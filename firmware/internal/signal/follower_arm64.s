#include "textflag.h"

// func agree(products, squares, keep, alike, past *float32, fours int)
TEXT ·agree(SB), NOSPLIT, $0-48
	MOVD  products+0(FP), R0
	MOVD  squares+8(FP), R1
	MOVD  keep+16(FP), R2
	MOVD  alike+24(FP), R3
	MOVD  past+32(FP), R4
	MOVD  fours+40(FP), R5
	VLD1R (R4), [V0.S4]
	VEOR  V1.B16, V1.B16, V1.B16
	VFMLA V0.S4, V0.S4, V1.S4
	FMOVS $1e-12, F2
	VDUP  V2.S[0], V2.S4
	VFADD V2.S4, V1.S4, V1.S4

four:
	VLD1.P 16(R4), [V3.S4]
	VLD1.P 16(R2), [V4.S4]
	VLD1   (R0), [V5.S4]
	VLD1   (R1), [V6.S4]
	VFMUL  V4.S4, V5.S4, V5.S4
	VFMUL  V4.S4, V6.S4, V6.S4
	VFMLA  V3.S4, V0.S4, V5.S4
	VFADD  V1.S4, V6.S4, V6.S4
	VFMLA  V3.S4, V3.S4, V6.S4
	VST1.P [V5.S4], 16(R0)
	VST1.P [V6.S4], 16(R1)
	VFADD  V5.S4, V5.S4, V7.S4
	VFDIV  V6.S4, V7.S4, V7.S4
	VST1.P [V7.S4], 16(R3)
	SUBS   $1, R5
	BNE    four
	RET
