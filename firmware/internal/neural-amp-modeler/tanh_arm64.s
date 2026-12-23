#include "textflag.h"

// The coefficients of x, x³ to x¹³, and of 1, x², x⁴ and x⁶ under them.
DATA rational<>+0(SB)/4, $4.89352455891786e-03
DATA rational<>+4(SB)/4, $6.37261928875436e-04
DATA rational<>+8(SB)/4, $1.48572235717979e-05
DATA rational<>+12(SB)/4, $5.12229709037114e-08
DATA rational<>+16(SB)/4, $-8.60467152213735e-11
DATA rational<>+20(SB)/4, $2.00018790482477e-13
DATA rational<>+24(SB)/4, $-2.76076847742355e-16
DATA rational<>+28(SB)/4, $4.89352518554385e-03
DATA rational<>+32(SB)/4, $2.26843463243900e-03
DATA rational<>+36(SB)/4, $1.18534705686654e-04
DATA rational<>+40(SB)/4, $1.19825839466702e-06
DATA rational<>+44(SB)/4, $7.90531110763549805
DATA rational<>+48(SB)/4, $-7.90531110763549805
GLOBL rational<>(SB), RODATA|NOPTR, $52

// func tanh(values *float32, count int)
TEXT ·tanh(SB), NOSPLIT, $0-16
	MOVD    values+0(FP), R0
	MOVD    count+8(FP), R1
	MOVD    $rational<>(SB), R2
	VLD1R.P 4(R2), [V16.S4]
	VLD1R.P 4(R2), [V17.S4]
	VLD1R.P 4(R2), [V18.S4]
	VLD1R.P 4(R2), [V19.S4]
	VLD1R.P 4(R2), [V20.S4]
	VLD1R.P 4(R2), [V21.S4]
	VLD1R.P 4(R2), [V22.S4]
	VLD1R.P 4(R2), [V23.S4]
	VLD1R.P 4(R2), [V24.S4]
	VLD1R.P 4(R2), [V25.S4]
	VLD1R.P 4(R2), [V26.S4]
	VLD1R.P 4(R2), [V27.S4]
	VLD1R   (R2), [V28.S4]
	MOVD    R0, R3                  // to read, so as not to wait for what writes

four:
	VLD1.P 16(R3), [V0.S4]
	VFMIN  V27.S4, V0.S4, V0.S4
	VFMAX  V28.S4, V0.S4, V0.S4
	VFMUL  V0.S4, V0.S4, V1.S4
	VMOV   V21.B16, V2.B16
	VFMLA  V22.S4, V1.S4, V2.S4
	VMOV   V20.B16, V3.B16
	VFMLA  V2.S4, V1.S4, V3.S4
	VMOV   V19.B16, V2.B16
	VFMLA  V3.S4, V1.S4, V2.S4
	VMOV   V18.B16, V3.B16
	VFMLA  V2.S4, V1.S4, V3.S4
	VMOV   V17.B16, V2.B16
	VFMLA  V3.S4, V1.S4, V2.S4
	VMOV   V16.B16, V3.B16
	VFMLA  V2.S4, V1.S4, V3.S4
	VFMUL  V3.S4, V0.S4, V3.S4
	VMOV   V25.B16, V4.B16
	VFMLA  V26.S4, V1.S4, V4.S4
	VMOV   V24.B16, V5.B16
	VFMLA  V4.S4, V1.S4, V5.S4
	VMOV   V23.B16, V4.B16
	VFMLA  V5.S4, V1.S4, V4.S4
	VFDIV  V4.S4, V3.S4, V0.S4
	VST1.P [V0.S4], 16(R0)
	SUBS   $4, R1
	BGT    four
	RET
