#include "textflag.h"

// ADD16 adds the complex products of sixteen bins to V0 to V7.
#define ADD16 \
	VLD1.P 64(R7), [V16.S4, V17.S4, V18.S4, V19.S4] \
	VLD1.P 64(R7), [V20.S4, V21.S4, V22.S4, V23.S4] \
	VLD1.P 64(R2), [V24.S4, V25.S4, V26.S4, V27.S4] \
	VLD1.P 64(R2), [V28.S4, V29.S4, V30.S4, V31.S4] \
	VFMLA  V24.S4, V16.S4, V0.S4 \
	VFMLA  V25.S4, V16.S4, V1.S4 \
	VFMLA  V26.S4, V18.S4, V2.S4 \
	VFMLA  V27.S4, V18.S4, V3.S4 \
	VFMLA  V28.S4, V20.S4, V4.S4 \
	VFMLA  V29.S4, V20.S4, V5.S4 \
	VFMLA  V30.S4, V22.S4, V6.S4 \
	VFMLA  V31.S4, V22.S4, V7.S4 \
	VFMLS  V25.S4, V17.S4, V0.S4 \
	VFMLA  V24.S4, V17.S4, V1.S4 \
	VFMLS  V27.S4, V19.S4, V2.S4 \
	VFMLA  V26.S4, V19.S4, V3.S4 \
	VFMLS  V29.S4, V21.S4, V4.S4 \
	VFMLA  V28.S4, V21.S4, V5.S4 \
	VFMLS  V31.S4, V23.S4, V6.S4 \
	VFMLA  V30.S4, V23.S4, V7.S4

// func multiply(sum, input, response *float32, blocks, room, at, parts int)
TEXT ·multiply(SB), NOSPLIT, $0-56
	MOVD sum+0(FP), R0
	MOVD input+8(FP), R1
	MOVD response+16(FP), R2
	MOVD blocks+24(FP), R3
	MOVD room+32(FP), R4
	MOVD at+40(FP), R5
	MOVD parts+48(FP), R6
	SUB  R5, R4, R8       // up to the end of the ring
	CMP  R6, R8
	CSEL LT, R8, R6, R8
	SUB  R8, R6, R9       // and from its start

block:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	VEOR V4.B16, V4.B16, V4.B16
	VEOR V5.B16, V5.B16, V5.B16
	VEOR V6.B16, V6.B16, V6.B16
	VEOR V7.B16, V7.B16, V7.B16
	ADD  R5<<7, R1, R7
	MOVD R8, R10

end:
	ADD16
	SUBS $1, R10
	BNE  end
	CBZ  R9, sum
	MOVD R1, R7
	MOVD R9, R10

start:
	ADD16
	SUBS $1, R10
	BNE  start

sum:
	VST1.P [V0.S4, V1.S4, V2.S4, V3.S4], 64(R0)
	VST1.P [V4.S4, V5.S4, V6.S4, V7.S4], 64(R0)
	ADD    R4<<7, R1
	SUBS   $1, R3
	BNE    block
	RET

// func convolve(output, input, response *float32, count, taps int)
TEXT ·convolve(SB), NOSPLIT, $0-40
	MOVD output+0(FP), R0
	MOVD input+8(FP), R1
	MOVD response+16(FP), R2
	MOVD count+24(FP), R3
	MOVD taps+32(FP), R4
	MOVD $-4, R9

	// as many sums at a time as keep both multipliers busy
thirtyTwo:
	SUBS $32, R3
	BLT  less
	ADD  $64, R0, R8
	VLD1 (R0), [V0.S4, V1.S4, V2.S4, V3.S4]
	VLD1 (R8), [V20.S4, V21.S4, V22.S4, V23.S4]
	MOVD R1, R5
	ADD  $64, R1, R10
	MOVD R2, R6
	MOVD R4, R7

both:
	VLD1    (R5), [V4.S4, V5.S4, V6.S4, V7.S4]
	VLD1    (R10), [V24.S4, V25.S4, V26.S4, V27.S4]
	ADD     R9, R5
	ADD     R9, R10
	VLD1R.P 4(R6), [V16.S4]
	VFMLA   V4.S4, V16.S4, V0.S4
	VFMLA   V5.S4, V16.S4, V1.S4
	VFMLA   V6.S4, V16.S4, V2.S4
	VFMLA   V7.S4, V16.S4, V3.S4
	VFMLA   V24.S4, V16.S4, V20.S4
	VFMLA   V25.S4, V16.S4, V21.S4
	VFMLA   V26.S4, V16.S4, V22.S4
	VFMLA   V27.S4, V16.S4, V23.S4
	SUBS    $1, R7
	BNE     both
	VST1.P  [V0.S4, V1.S4, V2.S4, V3.S4], 64(R0)
	VST1.P  [V20.S4, V21.S4, V22.S4, V23.S4], 64(R0)
	ADD     $128, R1
	B       thirtyTwo

less:
	ADD $32, R3

sixteen:
	SUBS $16, R3
	BLT  rest
	VLD1 (R0), [V0.S4, V1.S4, V2.S4, V3.S4]
	MOVD R1, R5
	MOVD R2, R6
	MOVD R4, R7

tap:
	VLD1   (R5), [V4.S4, V5.S4, V6.S4, V7.S4]
	ADD    R9, R5
	VLD1R.P 4(R6), [V16.S4]
	VFMLA  V4.S4, V16.S4, V0.S4
	VFMLA  V5.S4, V16.S4, V1.S4
	VFMLA  V6.S4, V16.S4, V2.S4
	VFMLA  V7.S4, V16.S4, V3.S4
	SUBS   $1, R7
	BNE    tap
	VST1.P [V0.S4, V1.S4, V2.S4, V3.S4], 64(R0)
	ADD    $64, R1
	B      sixteen

rest:
	ADDS $16, R3
	BEQ  done

one:
	FMOVS (R0), F0
	MOVD  R1, R5
	MOVD  R2, R6
	MOVD  R4, R7

each:
	FMOVS.P -4(R5), F4
	FMOVS.P 4(R6), F16
	FMADDS  F16, F0, F4, F0
	SUBS    $1, R7
	BNE     each
	FMOVS.P F0, 4(R0)
	ADD     $4, R1
	SUBS    $1, R3
	BNE     one

done:
	RET

// func accumulate(output, input *float32, count int)
TEXT ·accumulate(SB), NOSPLIT, $0-24
	MOVD output+0(FP), R0
	MOVD input+8(FP), R1
	MOVD count+16(FP), R3

eight:
	SUBS   $8, R3
	BLT    last
	VLD1   (R0), [V0.S4, V1.S4]
	VLD1.P 32(R1), [V2.S4, V3.S4]
	VFADD  V2.S4, V0.S4, V0.S4
	VFADD  V3.S4, V1.S4, V1.S4
	VST1.P [V0.S4, V1.S4], 32(R0)
	B      eight

last:
	ADDS $8, R3
	BEQ  out

single:
	FMOVS   (R0), F0
	FMOVS.P 4(R1), F1
	FADDS   F1, F0, F0
	FMOVS.P F0, 4(R0)
	SUBS    $1, R3
	BNE     single

out:
	RET

// func dot(input, response *float32, count int) float32
TEXT ·dot(SB), NOSPLIT, $0-28
	MOVD input+0(FP), R0
	MOVD response+8(FP), R1
	MOVD count+16(FP), R3
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16

wide:
	SUBS   $16, R3
	BLT    narrow
	VLD1.P 64(R0), [V4.S4, V5.S4, V6.S4, V7.S4]
	VLD1.P 64(R1), [V16.S4, V17.S4, V18.S4, V19.S4]
	VFMLA  V4.S4, V16.S4, V0.S4
	VFMLA  V5.S4, V17.S4, V1.S4
	VFMLA  V6.S4, V18.S4, V2.S4
	VFMLA  V7.S4, V19.S4, V3.S4
	B      wide

narrow:
	ADDS $16, R3
	BEQ  add

four:
	VLD1.P 16(R0), [V4.S4]
	VLD1.P 16(R1), [V16.S4]
	VFMLA  V4.S4, V16.S4, V0.S4
	SUBS   $4, R3
	BNE    four

add:
	VFADD  V1.S4, V0.S4, V0.S4
	VFADD  V3.S4, V2.S4, V2.S4
	VFADD  V2.S4, V0.S4, V0.S4
	VEXT   $8, V0.B16, V0.B16, V1.B16
	VFADD  V1.S4, V0.S4, V0.S4
	VEXT   $4, V0.B16, V0.B16, V1.B16
	FADDS  F1, F0, F0
	FMOVS  F0, ret+24(FP)
	RET
