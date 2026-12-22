#include "textflag.h"

DATA lanes<>+0(SB)/4, $0.0
DATA lanes<>+4(SB)/4, $1.0
DATA lanes<>+8(SB)/4, $2.0
DATA lanes<>+12(SB)/4, $3.0
GLOBL lanes<>(SB), RODATA|NOPTR, $16

// which sections have a frame in the first three steps, from 8 down, and in
// the last three, from 20 down
DATA busy<>+0(SB)/8, $-1
DATA busy<>+8(SB)/8, $0x00000000ffffffff
DATA busy<>+16(SB)/8, $0
DATA busy<>+24(SB)/8, $-1
DATA busy<>+32(SB)/4, $-1
GLOBL busy<>(SB), RODATA|NOPTR, $36

// COLUMNS turns the rows a to d into columns.
#define COLUMNS(a, b, c, d, w, x, y, z) \
	VTRN1 b.S4, a.S4, V14.S4 \
	VTRN2 b.S4, a.S4, V15.S4 \
	VTRN1 d.S4, c.S4, a.S4 \
	VTRN2 d.S4, c.S4, b.S4 \
	VZIP1 a.D2, V14.D2, w.D2 \
	VZIP1 b.D2, V15.D2, x.D2 \
	VZIP2 a.D2, V14.D2, y.D2 \
	VZIP2 b.D2, V15.D2, z.D2

// NEXT hands what comes out of each section to the one after it, and a frame
// to the first.
#define NEXT \
	VLD1R.P 4(R0), [V19.S4] \
	VEXT    $12, V18.B16, V19.B16, V16.B16

// STEP moves the sections a frame on, from the states in V0 and V1 to those in
// V20 and V1, and the curves in V2 to V7 by their steps in V8 to V13.
#define STEP \
	VFSUB V1.S4, V16.S4, V17.S4 \
	VFMUL V2.S4, V16.S4, V18.S4 \
	VFMLA V3.S4, V0.S4, V18.S4 \
	VFMLA V4.S4, V1.S4, V18.S4 \
	VFMUL V5.S4, V0.S4, V20.S4 \
	VFMLA V6.S4, V0.S4, V1.S4 \
	VFMLA V6.S4, V17.S4, V20.S4 \
	VFMLA V7.S4, V17.S4, V1.S4 \
	VFADD V8.S4, V2.S4, V2.S4 \
	VFADD V9.S4, V3.S4, V3.S4 \
	VFADD V10.S4, V4.S4, V4.S4 \
	VFADD V11.S4, V5.S4, V5.S4 \
	VFADD V12.S4, V6.S4, V6.S4 \
	VFADD V13.S4, V7.S4, V7.S4

// SOME is STEP for those that have a frame.
#define SOME \
	VLD1 (R3), [V22.S4] \
	SUB  $4, R3 \
	VORR V1.B16, V1.B16, V21.B16 \
	STEP \
	VBIF V22.B16, V21.B16, V1.B16 \
	VBIT V22.B16, V20.B16, V0.B16

// func cascade(input *float32, frames int, sections *[4]*Section)
TEXT ·cascade(SB), NOSPLIT, $0-24
	MOVD input+0(FP), R0
	MOVD R0, R1
	MOVD frames+8(FP), R2
	MOVD sections+16(FP), R3
	LDP  (R3), (R4, R5)
	LDP  16(R3), (R6, R7)
	VLD1 (R4), [V16.S4, V17.S4, V18.S4, V19.S4]
	VLD1 (R5), [V20.S4, V21.S4, V22.S4, V23.S4]
	VLD1 (R6), [V24.S4, V25.S4, V26.S4, V27.S4]
	VLD1 (R7), [V28.S4, V29.S4, V30.S4, V31.S4]
	COLUMNS(V16, V20, V24, V28, V0, V1, V2, V3)
	COLUMNS(V17, V21, V25, V29, V4, V5, V6, V7)
	COLUMNS(V18, V22, V26, V30, V8, V9, V10, V11)
	COLUMNS(V19, V23, V27, V31, V12, V13, V14, V15)
	MOVD  $lanes<>(SB), R3
	VLD1  (R3), [V14.S4]
	VFMLS V8.S4, V14.S4, V2.S4
	VFMLS V9.S4, V14.S4, V3.S4
	VFMLS V10.S4, V14.S4, V4.S4
	VFMLS V11.S4, V14.S4, V5.S4
	VFMLS V12.S4, V14.S4, V6.S4
	VFMLS V13.S4, V14.S4, V7.S4
	VEOR  V18.B16, V18.B16, V18.B16
	MOVD  $busy<>+8(SB), R3
	NEXT
	SOME
	NEXT
	SOME
	NEXT
	SOME
	SUBS  $3, R2
	BEQ   last

frame:
	NEXT
	STEP
	VORR   V20.B16, V20.B16, V0.B16
	VST1.P V18.S[3], 4(R1)
	SUBS   $1, R2
	BNE    frame

last:
	MOVD   $busy<>+20(SB), R3
	VEXT   $12, V18.B16, V18.B16, V16.B16
	SOME
	VST1.P V18.S[3], 4(R1)
	VEXT   $12, V18.B16, V18.B16, V16.B16
	SOME
	VST1.P V18.S[3], 4(R1)
	VEXT   $12, V18.B16, V18.B16, V16.B16
	SOME
	VST1.P V18.S[3], 4(R1)
	VZIP1  V1.S4, V0.S4, V2.S4
	VZIP2  V1.S4, V0.S4, V3.S4
	VST1   V2.D[0], (R4)
	VST1   V2.D[1], (R5)
	VST1   V3.D[0], (R6)
	VST1   V3.D[1], (R7)
	RET
