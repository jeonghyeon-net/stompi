#include "textflag.h"

// func multiplyAdd(acc, x, h []float32, parts int)
// For each sixteen bins the sums stay in V0 to V7 while every part is added.
TEXT ·multiplyAdd(SB), NOSPLIT, $0-80
	MOVD acc_base+0(FP), R0
	MOVD acc_len+8(FP), R4
	MOVD x_base+24(FP), R1
	MOVD h_base+48(FP), R2
	MOVD parts+72(FP), R3
	LSL  $2, R4, R5
	SUB  $128, R5 // from the end of sixteen bins to them in the next part

group:
	MOVD   R0, R6
	VLD1.P 64(R6), [V0.S4, V1.S4, V2.S4, V3.S4]
	VLD1   (R6), [V4.S4, V5.S4, V6.S4, V7.S4]
	MOVD   R1, R7
	MOVD   R2, R8
	MOVD   R3, R9

part:
	VLD1.P 64(R7), [V16.S4, V17.S4, V18.S4, V19.S4]
	VLD1.P 64(R7), [V20.S4, V21.S4, V22.S4, V23.S4]
	VLD1.P 64(R8), [V24.S4, V25.S4, V26.S4, V27.S4]
	VLD1.P 64(R8), [V28.S4, V29.S4, V30.S4, V31.S4]
	VFMLA  V24.S4, V16.S4, V0.S4
	VFMLS  V25.S4, V17.S4, V0.S4
	VFMLA  V25.S4, V16.S4, V1.S4
	VFMLA  V24.S4, V17.S4, V1.S4
	VFMLA  V26.S4, V18.S4, V2.S4
	VFMLS  V27.S4, V19.S4, V2.S4
	VFMLA  V27.S4, V18.S4, V3.S4
	VFMLA  V26.S4, V19.S4, V3.S4
	VFMLA  V28.S4, V20.S4, V4.S4
	VFMLS  V29.S4, V21.S4, V4.S4
	VFMLA  V29.S4, V20.S4, V5.S4
	VFMLA  V28.S4, V21.S4, V5.S4
	VFMLA  V30.S4, V22.S4, V6.S4
	VFMLS  V31.S4, V23.S4, V6.S4
	VFMLA  V31.S4, V22.S4, V7.S4
	VFMLA  V30.S4, V23.S4, V7.S4
	ADD    R5, R7
	ADD    R5, R8
	SUBS   $1, R9
	BNE    part

	VST1.P [V0.S4, V1.S4, V2.S4, V3.S4], 64(R0)
	VST1.P [V4.S4, V5.S4, V6.S4, V7.S4], 64(R0)
	ADD    $128, R1
	ADD    $128, R2
	SUBS   $32, R4
	BNE    group
	RET
