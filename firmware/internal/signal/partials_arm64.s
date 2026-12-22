#include "textflag.h"

// STAGE takes four resonators a frame on: from what comes in at x and y and
// their states a and b to their states c and d.
#define STAGE(x, y, a, b, c, d) \
	VORR  x.B16, x.B16, c.B16 \
	VORR  y.B16, y.B16, d.B16 \
	VFMLA a.S4, V0.S4, c.S4 \
	VFMLA b.S4, V0.S4, d.S4 \
	VFMLS b.S4, V1.S4, c.S4 \
	VFMLA a.S4, V1.S4, d.S4

// func resonate(fours *fourBands, trace *[stretch][2][4]float32, count int, samples *[stretch]float32)
TEXT ·resonate(SB), NOSPLIT, $0-32
	MOVD fours+0(FP), R0
	MOVD trace+8(FP), R1
	MOVD count+16(FP), R2
	MOVD samples+24(FP), R3

four:
	VLD1.P 64(R0), [V0.S4, V1.S4, V2.S4, V3.S4] // pole, gain
	MOVD   R0, R4
	VLD1.P 64(R4), [V4.S4, V5.S4, V6.S4, V7.S4]
	VLD1   (R4), [V8.S4, V9.S4, V10.S4, V11.S4]
	MOVD   R3, R5
	MOVD   $8, R6

pair:
	VLD1R.P 4(R5), [V20.S4]
	VLD1R.P 4(R5), [V22.S4]
	VFMUL   V20.S4, V3.S4, V21.S4
	VFMUL   V20.S4, V2.S4, V20.S4
	VFMUL   V22.S4, V3.S4, V23.S4
	VFMUL   V22.S4, V2.S4, V22.S4
	STAGE(V20, V21, V4, V5, V12, V13)
	STAGE(V12, V13, V6, V7, V14, V15)
	STAGE(V14, V15, V8, V9, V16, V17)
	STAGE(V16, V17, V10, V11, V18, V19)
	VST1.P  [V18.S4, V19.S4], 32(R1)
	STAGE(V22, V23, V12, V13, V4, V5)
	STAGE(V4, V5, V14, V15, V6, V7)
	STAGE(V6, V7, V16, V17, V8, V9)
	STAGE(V8, V9, V18, V19, V10, V11)
	VST1.P  [V10.S4, V11.S4], 32(R1)
	SUBS    $1, R6
	BNE     pair
	MOVD    R0, R4
	VST1.P  [V4.S4, V5.S4, V6.S4, V7.S4], 64(R4)
	VST1    [V8.S4, V9.S4, V10.S4, V11.S4], (R4)
	ADD     $224, R0 // past the states and what the kernel does not use
	SUBS    $1, R2
	BNE     four
	RET

// func follow(fours *fourBands, trace *[stretch][2][4]float32, count int, level *float32, part float32)
TEXT ·follow(SB), NOSPLIT, $0-36
	MOVD  fours+0(FP), R0
	MOVD  trace+8(FP), R1
	MOVD  count+16(FP), R2
	MOVD  level+24(FP), R3
	FMOVS part+32(FP), F31
	VDUP  V31.S[0], V31.S4
	ADD   $192, R0 // to what a wave turns
	ADD   $480, R1 // to the last frame

four:
	VLD1  (R1), [V0.S4, V1.S4]
	VLD1  (R0), [V2.S4, V3.S4, V4.S4, V5.S4] // back, before
	FMOVQ 64(R0), F6
	FMOVQ 80(R0), F7
	FMOVQ (R3), F8

	// against the band a stretch ago, and against the center
	VFMUL V4.S4, V0.S4, V16.S4
	VFMLA V5.S4, V1.S4, V16.S4
	VFMUL V4.S4, V1.S4, V17.S4
	VFMLS V5.S4, V0.S4, V17.S4
	VFMUL V2.S4, V16.S4, V18.S4
	VFMLS V3.S4, V17.S4, V18.S4
	VFMUL V3.S4, V16.S4, V19.S4
	VFMLA V2.S4, V17.S4, V19.S4
	VFSUB V6.S4, V18.S4, V18.S4
	VFMLA V18.S4, V31.S4, V6.S4
	VFSUB V7.S4, V19.S4, V19.S4
	VFMLA V19.S4, V31.S4, V7.S4

	// the power, which falls slowly
	VFMUL V0.S4, V0.S4, V20.S4
	VFMLA V1.S4, V1.S4, V20.S4
	VFSUB V8.S4, V20.S4, V21.S4
	VFMLA V21.S4, V31.S4, V8.S4
	VFMAX V20.S4, V8.S4, V8.S4

	FMOVQ  F0, 32(R0)
	FMOVQ  F1, 48(R0)
	FMOVQ  F6, 64(R0)
	FMOVQ  F7, 80(R0)
	FMOVQ  F8, (R3)
	ADD    $288, R0
	ADD    $512, R1
	ADD    $16, R3
	SUBS   $1, R2
	BNE    four
	RET

// PAIR adds two frames of four bands, turned by V0 and V1 and by V2 and V3, and
// turns those two frames on by V4 and V5.
#define PAIR(even, odd) \
	VLD1.P 64(R1), [V6.S4, V7.S4, V8.S4, V9.S4] \
	VFMLA  V6.S4, V0.S4, even.S4 \
	VFMLS  V7.S4, V1.S4, even.S4 \
	VFMLA  V8.S4, V2.S4, odd.S4 \
	VFMLS  V9.S4, V3.S4, odd.S4 \
	TURN(V0, V1, V10, V11) \
	TURN(V2, V3, V12, V13) \
	VORR   V10.B16, V10.B16, V0.B16 \
	VORR   V11.B16, V11.B16, V1.B16 \
	VORR   V12.B16, V12.B16, V2.B16 \
	VORR   V13.B16, V13.B16, V3.B16

// TURN puts x and y, turned by V4 and V5, in a and b.
#define TURN(x, y, a, b) \
	VFMUL x.S4, V4.S4, a.S4 \
	VFMUL y.S4, V4.S4, b.S4 \
	VFMLS y.S4, V5.S4, a.S4 \
	VFMLA x.S4, V5.S4, b.S4

// SUMS puts the sums of four vectors in the first.
#define SUMS(a, b, c, d) \
	VFADDP b.S4, a.S4, a.S4 \
	VFADDP d.S4, c.S4, c.S4 \
	VFADDP c.S4, a.S4, a.S4

// func revolve(fours *fourTurns, trace *[stretch][2][4]float32, count int, out *[stretch]float32)
TEXT ·revolve(SB), NOSPLIT, $0-32
	MOVD fours+0(FP), R0
	MOVD trace+8(FP), R1
	MOVD count+16(FP), R2
	MOVD out+24(FP), R3
	VEOR V16.B16, V16.B16, V16.B16
	VEOR V17.B16, V17.B16, V17.B16
	VEOR V18.B16, V18.B16, V18.B16
	VEOR V19.B16, V19.B16, V19.B16
	VEOR V20.B16, V20.B16, V20.B16
	VEOR V21.B16, V21.B16, V21.B16
	VEOR V22.B16, V22.B16, V22.B16
	VEOR V23.B16, V23.B16, V23.B16
	VEOR V24.B16, V24.B16, V24.B16
	VEOR V25.B16, V25.B16, V25.B16
	VEOR V26.B16, V26.B16, V26.B16
	VEOR V27.B16, V27.B16, V27.B16
	VEOR V28.B16, V28.B16, V28.B16
	VEOR V29.B16, V29.B16, V29.B16
	VEOR V30.B16, V30.B16, V30.B16
	VEOR V31.B16, V31.B16, V31.B16

four:
	VLD1  (R0), [V0.S4, V1.S4, V2.S4, V3.S4]
	VORR  V2.B16, V2.B16, V4.B16
	VORR  V3.B16, V3.B16, V5.B16
	TURN(V0, V1, V2, V3)
	// twice the step
	VFMUL V4.S4, V4.S4, V6.S4
	VFMUL V5.S4, V4.S4, V7.S4
	VFMLS V5.S4, V5.S4, V6.S4
	VFADD V7.S4, V7.S4, V5.S4
	VORR  V6.B16, V6.B16, V4.B16
	PAIR(V16, V17)
	PAIR(V18, V19)
	PAIR(V20, V21)
	PAIR(V22, V23)
	PAIR(V24, V25)
	PAIR(V26, V27)
	PAIR(V28, V29)
	PAIR(V30, V31)
	VST1  [V0.S4, V1.S4], (R0)
	ADD   $64, R0
	SUBS  $1, R2
	BNE   four
	SUMS(V16, V17, V18, V19)
	SUMS(V20, V21, V22, V23)
	SUMS(V24, V25, V26, V27)
	SUMS(V28, V29, V30, V31)
	FMOVQ F16, (R3)
	FMOVQ F20, 16(R3)
	FMOVQ F24, 32(R3)
	FMOVQ F28, 48(R3)
	RET
