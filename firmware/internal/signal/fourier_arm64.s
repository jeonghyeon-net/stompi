#include "textflag.h"

// QUARTERS takes the sums and differences of four times four complex numbers,
// in V0 to V7: a+c in V16 and V17, a-c in V18 and V19, b+d in V20 and V21,
// b-d in V22 and V23.
#define QUARTERS \
	VFADD V4.S4, V0.S4, V16.S4 \
	VFADD V5.S4, V1.S4, V17.S4 \
	VFSUB V4.S4, V0.S4, V18.S4 \
	VFSUB V5.S4, V1.S4, V19.S4 \
	VFADD V6.S4, V2.S4, V20.S4 \
	VFADD V7.S4, V3.S4, V21.S4 \
	VFSUB V6.S4, V2.S4, V22.S4 \
	VFSUB V7.S4, V3.S4, V23.S4

// TURN multiplies complex numbers x by w into y.
#define TURN(xr, xi, wr, wi, yr, yi) \
	VFMUL wr, xr, yr \
	VFMUL wi, xr, yi \
	VFMLS wi, xi, yr \
	VFMLA wr, xi, yi

// func radix4First(output, input *float32, quarter int, turns *float32, count int)
TEXT ·radix4First(SB), NOSPLIT, $0-40
	MOVD output+0(FP), R0
	MOVD input+8(FP), R1
	MOVD quarter+16(FP), R2
	MOVD turns+24(FP), R5
	MOVD count+32(FP), R6
	ADD  R2<<3, R1, R3
	ADD  R2<<3, R3, R4
	ADD  R2<<3, R4, R7

first:
	VLD2.P 32(R1), [V0.S4, V1.S4]
	VLD2.P 32(R3), [V2.S4, V3.S4]
	VLD2.P 32(R4), [V4.S4, V5.S4]
	VLD2.P 32(R7), [V6.S4, V7.S4]
	QUARTERS
	VLD1.P 64(R5), [V0.S4, V1.S4, V2.S4, V3.S4]
	VLD1.P 32(R5), [V4.S4, V5.S4]
	VFADD  V20.S4, V16.S4, V24.S4
	VFADD  V21.S4, V17.S4, V25.S4
	VFSUB  V20.S4, V16.S4, V26.S4
	VFSUB  V21.S4, V17.S4, V27.S4
	VFADD  V23.S4, V18.S4, V28.S4
	VFSUB  V22.S4, V19.S4, V29.S4
	VFSUB  V23.S4, V18.S4, V30.S4
	VFADD  V22.S4, V19.S4, V31.S4
	TURN(V28.S4, V29.S4, V0.S4, V1.S4, V6.S4, V7.S4)
	TURN(V26.S4, V27.S4, V2.S4, V3.S4, V16.S4, V17.S4)
	TURN(V30.S4, V31.S4, V4.S4, V5.S4, V18.S4, V19.S4)
	VZIP1  V25.S4, V24.S4, V20.S4
	VZIP1  V7.S4, V6.S4, V21.S4
	VZIP1  V17.S4, V16.S4, V22.S4
	VZIP1  V19.S4, V18.S4, V23.S4
	VZIP2  V25.S4, V24.S4, V28.S4
	VZIP2  V7.S4, V6.S4, V29.S4
	VZIP2  V17.S4, V16.S4, V30.S4
	VZIP2  V19.S4, V18.S4, V31.S4
	VST4.P [V20.D2, V21.D2, V22.D2, V23.D2], 64(R0)
	VST4.P [V28.D2, V29.D2, V30.D2, V31.D2], 64(R0)
	SUBS   $4, R6
	BNE    first
	RET

// func radix4(output, input *float32, quarter, stride int, turns *float32, rows, count int)
TEXT ·radix4(SB), NOSPLIT, $0-56
	MOVD output+0(FP), R0
	MOVD input+8(FP), R1
	MOVD quarter+16(FP), R2
	MOVD stride+24(FP), R8
	MOVD turns+32(FP), R5
	MOVD rows+40(FP), R6
	MOVD count+48(FP), R9
	ADD  R2<<3, R1, R3
	ADD  R2<<3, R3, R4
	ADD  R2<<3, R4, R7
	ADD  R8<<3, R0, R10
	ADD  R8<<3, R10, R11
	ADD  R8<<3, R11, R12
	ADD  R8<<1, R8, R8

row:
	VLD1R.P 4(R5), [V24.S4]
	VLD1R.P 4(R5), [V25.S4]
	VLD1R.P 4(R5), [V26.S4]
	VLD1R.P 4(R5), [V27.S4]
	VLD1R.P 4(R5), [V28.S4]
	VLD1R.P 4(R5), [V29.S4]
	MOVD    R9, R13

four:
	VLD2.P 32(R1), [V0.S4, V1.S4]
	VLD2.P 32(R3), [V2.S4, V3.S4]
	VLD2.P 32(R4), [V4.S4, V5.S4]
	VLD2.P 32(R7), [V6.S4, V7.S4]
	QUARTERS
	VFADD  V20.S4, V16.S4, V0.S4
	VFADD  V21.S4, V17.S4, V1.S4
	VFSUB  V20.S4, V16.S4, V2.S4
	VFSUB  V21.S4, V17.S4, V3.S4
	VFADD  V23.S4, V18.S4, V4.S4
	VFSUB  V22.S4, V19.S4, V5.S4
	VFSUB  V23.S4, V18.S4, V6.S4
	VFADD  V22.S4, V19.S4, V7.S4
	TURN(V4.S4, V5.S4, V24.S4, V25.S4, V16.S4, V17.S4)
	TURN(V2.S4, V3.S4, V26.S4, V27.S4, V18.S4, V19.S4)
	TURN(V6.S4, V7.S4, V28.S4, V29.S4, V20.S4, V21.S4)
	VST2.P [V0.S4, V1.S4], 32(R0)
	VST2.P [V16.S4, V17.S4], 32(R10)
	VST2.P [V18.S4, V19.S4], 32(R11)
	VST2.P [V20.S4, V21.S4], 32(R12)
	SUBS   $4, R13
	BNE    four
	ADD    R8<<3, R0
	ADD    R8<<3, R10
	ADD    R8<<3, R11
	ADD    R8<<3, R12
	SUBS   $1, R6
	BNE    row
	RET

// func radix2(output, input *float32, half, count int)
TEXT ·radix2(SB), NOSPLIT, $0-32
	MOVD output+0(FP), R0
	MOVD input+8(FP), R1
	MOVD half+16(FP), R2
	MOVD count+24(FP), R6
	ADD  R2<<3, R1, R3
	ADD  R2<<3, R0, R4

two:
	VLD1.P 64(R1), [V0.S4, V1.S4, V2.S4, V3.S4]
	VLD1.P 64(R3), [V4.S4, V5.S4, V6.S4, V7.S4]
	VFADD  V4.S4, V0.S4, V16.S4
	VFADD  V5.S4, V1.S4, V17.S4
	VFADD  V6.S4, V2.S4, V18.S4
	VFADD  V7.S4, V3.S4, V19.S4
	VFSUB  V4.S4, V0.S4, V20.S4
	VFSUB  V5.S4, V1.S4, V21.S4
	VFSUB  V6.S4, V2.S4, V22.S4
	VFSUB  V7.S4, V3.S4, V23.S4
	VST1.P [V16.S4, V17.S4, V18.S4, V19.S4], 64(R0)
	VST1.P [V20.S4, V21.S4, V22.S4, V23.S4], 64(R4)
	SUBS   $4, R6
	BNE    two
	RET

// func split(spectrum, work, end, turns *float32, count int)
//
// With a from work, b the conjugate from the end and o = (a-b)·turn, the spectrum
// is (a+b-io)/2.
TEXT ·split(SB), NOSPLIT, $0-40
	MOVD  spectrum+0(FP), R0
	MOVD  work+8(FP), R1
	MOVD  end+16(FP), R2
	MOVD  turns+24(FP), R3
	MOVD  count+32(FP), R6
	FMOVS $0.5, F31
	VDUP  V31.S[0], V31.S4

apart:
	VLD2.P 32(R1), [V0.S4, V1.S4]
	VLD2   (R2), [V2.S4, V3.S4]
	SUB    $32, R2
	VLD2.P 32(R3), [V4.S4, V5.S4]
	VREV64 V2.S4, V2.S4
	VREV64 V3.S4, V3.S4
	VEXT   $8, V2.B16, V2.B16, V2.B16
	VEXT   $8, V3.B16, V3.B16, V3.B16
	VFADD  V2.S4, V0.S4, V16.S4
	VFSUB  V3.S4, V1.S4, V17.S4
	VFSUB  V2.S4, V0.S4, V18.S4
	VFADD  V3.S4, V1.S4, V19.S4
	VFMLA  V5.S4, V18.S4, V16.S4
	VFMLA  V4.S4, V19.S4, V16.S4
	VFMLS  V4.S4, V18.S4, V17.S4
	VFMLA  V5.S4, V19.S4, V17.S4
	VFMUL  V31.S4, V16.S4, V16.S4
	VFMUL  V31.S4, V17.S4, V17.S4
	VST1.P [V16.S4, V17.S4], 32(R0)
	SUBS   $1, R6
	BNE    apart
	RET

// func join(work, spectrum, end, turns *float32, count int)
//
// With o = (a-b)·conjugate(turn), work is a+b+io, its parts swapped.
TEXT ·join(SB), NOSPLIT, $0-40
	MOVD work+0(FP), R0
	MOVD spectrum+8(FP), R1
	MOVD end+16(FP), R2
	MOVD turns+24(FP), R3
	MOVD count+32(FP), R6

both:
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VLD1   (R2), [V20.S4, V21.S4, V22.S4, V23.S4]
	SUB    $32, R2
	VLD2.P 32(R3), [V4.S4, V5.S4]
	VEXT   $4, V22.B16, V20.B16, V2.B16
	VEXT   $4, V23.B16, V21.B16, V3.B16
	VREV64 V2.S4, V2.S4
	VREV64 V3.S4, V3.S4
	VEXT   $8, V2.B16, V2.B16, V2.B16
	VEXT   $8, V3.B16, V3.B16, V3.B16
	VFADD  V2.S4, V0.S4, V17.S4
	VFSUB  V3.S4, V1.S4, V16.S4
	VFSUB  V2.S4, V0.S4, V18.S4
	VFADD  V3.S4, V1.S4, V19.S4
	VFMLA  V4.S4, V18.S4, V16.S4
	VFMLA  V5.S4, V19.S4, V16.S4
	VFMLS  V4.S4, V19.S4, V17.S4
	VFMLA  V5.S4, V18.S4, V17.S4
	VST2.P [V16.S4, V17.S4], 32(R0)
	SUBS   $1, R6
	BNE    both
	RET

// func swap(output, input *float32, count int)
TEXT ·swap(SB), NOSPLIT, $0-24
	MOVD output+0(FP), R0
	MOVD input+8(FP), R1
	MOVD count+16(FP), R6

pair:
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VREV64 V0.S4, V0.S4
	VREV64 V1.S4, V1.S4
	VST1.P [V0.S4, V1.S4], 32(R0)
	SUBS   $1, R6
	BNE    pair
	RET
