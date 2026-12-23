#include "textflag.h"

// TANH is fastTanh, with its constants in V24 to V28 and four registers to work in.
#define TANH(x, a, b, c, d) \
	VFABS x.S4, a.S4 \
	VFMUL x.S4, x.S4, b.S4 \
	VORR  V24.B16, V24.B16, c.B16 \
	VFMLA a.S4, V24.S4, c.S4 \
	VORR  V25.B16, V25.B16, d.B16 \
	VFMLA a.S4, V26.S4, d.S4 \
	VFMLA b.S4, d.S4, c.S4 \
	VFMUL c.S4, x.S4, c.S4 \
	VFMLA b.S4, V28.S4, a.S4 \
	VFADD b.S4, V27.S4, b.S4 \
	VORR  V27.B16, V27.B16, d.B16 \
	VFMLA a.S4, b.S4, d.S4 \
	VFDIV d.S4, c.S4, x.S4

// CONSTANTS takes those of TANH from r.
#define CONSTANTS(r) \
	VLD1R.P 4(r), [V24.S4] \
	VLD1R.P 4(r), [V25.S4] \
	VLD1R.P 4(r), [V26.S4] \
	VLD1R.P 4(r), [V27.S4] \
	VLD1R   (r), [V28.S4]

// FMLA is d += n·m[lane], over four numbers.
#define FMLA(d, n, m, lane) WORD $(0x4f801000 | (m)<<16 | (lane&1)<<21 | (lane>>1)<<11 | (n)<<5 | (d))

// LANE adds a lane of the eight frames in the registers from x, times the
// weights in register w, to those from d.
#define LANE(d, w, x, lane) \
	FMLA(d+0, w, x+0, lane) \
	FMLA(d+1, w, x+1, lane) \
	FMLA(d+2, w, x+2, lane) \
	FMLA(d+3, w, x+3, lane) \
	FMLA(d+4, w, x+4, lane) \
	FMLA(d+5, w, x+5, lane) \
	FMLA(d+6, w, x+6, lane) \
	FMLA(d+7, w, x+7, lane)

#define EIGHT(r, step) \
	VLD1.P (r)(step), [V16.S4] \
	VLD1.P (r)(step), [V17.S4] \
	VLD1.P (r)(step), [V18.S4] \
	VLD1.P (r)(step), [V19.S4] \
	VLD1.P (r)(step), [V20.S4] \
	VLD1.P (r)(step), [V21.S4] \
	VLD1.P (r)(step), [V22.S4] \
	VLD1.P (r)(step), [V23.S4]

#define SAME(v, a, b, c, d, e, f, g, h) \
	VORR v.B16, v.B16, a.B16 \
	VORR v.B16, v.B16, b.B16 \
	VORR v.B16, v.B16, c.B16 \
	VORR v.B16, v.B16, d.B16 \
	VORR v.B16, v.B16, e.B16 \
	VORR v.B16, v.B16, f.B16 \
	VORR v.B16, v.B16, g.B16 \
	VORR v.B16, v.B16, h.B16

#define SUM(a, b, c, d, e, f, g, h) \
	VFADD V16.S4, a.S4, a.S4 \
	VFADD V17.S4, b.S4, b.S4 \
	VFADD V18.S4, c.S4, c.S4 \
	VFADD V19.S4, d.S4, d.S4 \
	VFADD V20.S4, e.S4, e.S4 \
	VFADD V21.S4, f.S4, f.S4 \
	VFADD V22.S4, g.S4, g.S4 \
	VFADD V23.S4, h.S4, h.S4

#define STORE(r, a, b, c, d, e, f, g, h) \
	VST1.P [a.S4], (r)(R1) \
	VST1.P [b.S4], (r)(R1) \
	VST1.P [c.S4], (r)(R1) \
	VST1.P [d.S4], (r)(R1) \
	VST1.P [e.S4], (r)(R1) \
	VST1.P [f.S4], (r)(R1) \
	VST1.P [g.S4], (r)(R1) \
	VST1.P [h.S4], (r)(R1)

// LEAKY is max(x, V31·x).
#define LEAKY(a, b, c, d) \
	VFMUL a.S4, V31.S4, V16.S4 \
	VFMUL b.S4, V31.S4, V17.S4 \
	VFMUL c.S4, V31.S4, V18.S4 \
	VFMUL d.S4, V31.S4, V19.S4 \
	VFMAX V16.S4, a.S4, a.S4 \
	VFMAX V17.S4, b.S4, b.S4 \
	VFMAX V18.S4, c.S4, c.S4 \
	VFMAX V19.S4, d.S4, d.S4

// CURVE is TANH for all of the frames, V0 to V15.
#define CURVE \
	ADD $4, R26, R20 \
	CONSTANTS(R20) \
	TANH(V0, V16, V17, V18, V19) \
	TANH(V1, V20, V21, V22, V23) \
	TANH(V2, V16, V17, V18, V19) \
	TANH(V3, V20, V21, V22, V23) \
	TANH(V4, V16, V17, V18, V19) \
	TANH(V5, V20, V21, V22, V23) \
	TANH(V6, V16, V17, V18, V19) \
	TANH(V7, V20, V21, V22, V23) \
	TANH(V8, V16, V17, V18, V19) \
	TANH(V9, V20, V21, V22, V23) \
	TANH(V10, V16, V17, V18, V19) \
	TANH(V11, V20, V21, V22, V23) \
	TANH(V12, V16, V17, V18, V19) \
	TANH(V13, V20, V21, V22, V23) \
	TANH(V14, V16, V17, V18, V19) \
	TANH(V15, V20, V21, V22, V23)

// HEAD adds to the numbers at R24.
#define HEAD(a, b, c, d) \
	VLD1 (R24), [V16.S4, V17.S4, V18.S4, V19.S4] \
	VFADD a.S4, V16.S4, V16.S4 \
	VFADD b.S4, V17.S4, V17.S4 \
	VFADD c.S4, V18.S4, V18.S4 \
	VFADD d.S4, V19.S4, V19.S4 \
	VST1.P [V16.S4, V17.S4, V18.S4, V19.S4], 64(R24)

// PASS adds the frames of c, at R2, to V16 to V23, and stores them at R0.
#define ONE(v) \
	VLD1.P (R2)(R3), [V28.S4] \
	VFADD V28.S4, v.S4, v.S4 \
	VST1.P [v.S4], (R0)(R1)
#define PASS \
	ONE(V16) \
	ONE(V17) \
	ONE(V18) \
	ONE(V19) \
	ONE(V20) \
	ONE(V21) \
	ONE(V22) \
	ONE(V23)

// WEIGHTS takes those of four inputs, eight rows each, for four of the rows.
#define WEIGHTS \
	VLD1.P (R20)(R21), [V24.S4] \
	VLD1.P (R20)(R21), [V25.S4] \
	VLD1.P (R20)(R21), [V26.S4] \
	VLD1.P (R20)(R21), [V27.S4]

// MIX is the 1x1 convolution of eight frames, V0 to V15, for four rows.
#define MIX(bias) \
	SAME(bias, V16, V17, V18, V19, V20, V21, V22, V23) \
	WEIGHTS \
	LANE(16, 24, 0, 0) \
	LANE(16, 25, 0, 1) \
	LANE(16, 26, 0, 2) \
	LANE(16, 27, 0, 3) \
	WEIGHTS \
	LANE(16, 24, 8, 0) \
	LANE(16, 25, 8, 1) \
	LANE(16, 26, 8, 2) \
	LANE(16, 27, 8, 3)

// func multiplyTile(output *float32, outputStep int, carry *float32, carryStep int, numbers *float32, at, ahead *int32, shape *run, runs int, weights, biases *float32, rows int, sum *float32, constants *constants, tanh bool)
TEXT ·multiplyTile(SB), NOSPLIT, $0-113
	MOVD output+0(FP), R0
	MOVD outputStep+8(FP), R1
	MOVD carry+16(FP), R2
	MOVD carryStep+24(FP), R3
	MOVD numbers+32(FP), R4
	MOVD at+40(FP), R5
	MOVD ahead+48(FP), R6
	MOVD shape+56(FP), R7
	MOVD runs+64(FP), R8
	MOVD weights+72(FP), R9
	MOVD biases+80(FP), R10
	MOVD rows+88(FP), R11
	LSL  $2, R1
	LSL  $2, R3
	MOVD sum+96(FP), R24
	MOVD constants+104(FP), R26
	MOVBU tanh+112(FP), R25

rows:
	CMP    $4, R11
	BLE    narrow
	VLD1.P 32(R10), [V29.S4, V30.S4]
	MOVD   $0, R12

half:
	SAME(V29, V0, V1, V2, V3, V4, V5, V6, V7)
	SAME(V30, V8, V9, V10, V11, V12, V13, V14, V15)
	MOVD R5, R13
	MOVD R6, R14
	MOVD R7, R15
	MOVD R8, R16
	MOVD R9, R17

wideRun:
	MOVWU.P 4(R13), R19
	MOVWU.P 4(R14), R20
	MOVWU.P 4(R15), R21
	MOVWU.P 4(R15), R22
	ADD     R19<<2, R4, R19
	ADD     R20<<2, R4, R20
	MUL     R12, R21, R23
	ADD     R23, R19
	ADD     R23, R20
	PRFM    (R20), PLDL1KEEP

wideInputs:
	PRFM   64(R20), PLDL1KEEP
	PRFM   128(R20), PLDL1KEEP
	ADD    $128, R20
	MOVD   R19, R23
	ADD    $16, R19
	EIGHT(R23, R21)
	VLD1.P 32(R17), [V24.S4, V25.S4]
	LANE(0, 24, 16, 0)
	LANE(8, 25, 16, 0)
	SUBS   $1, R22
	BEQ    wideNext
	VLD1.P 32(R17), [V26.S4, V27.S4]
	LANE(0, 26, 16, 1)
	LANE(8, 27, 16, 1)
	SUBS   $1, R22
	BEQ    wideNext
	VLD1.P 32(R17), [V24.S4, V25.S4]
	LANE(0, 24, 16, 2)
	LANE(8, 25, 16, 2)
	SUBS   $1, R22
	BEQ    wideNext
	VLD1.P 32(R17), [V26.S4, V27.S4]
	LANE(0, 26, 16, 3)
	LANE(8, 27, 16, 3)
	SUBS   $1, R22
	BNE    wideInputs

wideNext:
	SUBS $1, R16
	BNE  wideRun
	CBNZ R24, wideLayer

	CBZ  R2, wideStore
	MADD R3, R2, R12, R23
	ADD  $16, R23, R25
	EIGHT(R23, R3)
	SUM(V0, V1, V2, V3, V4, V5, V6, V7)
	EIGHT(R25, R3)
	SUM(V8, V9, V10, V11, V12, V13, V14, V15)

wideStore:
	MADD R1, R0, R12, R23
	ADD  $16, R23, R25
	STORE(R23, V0, V1, V2, V3, V4, V5, V6, V7)
	STORE(R25, V8, V9, V10, V11, V12, V13, V14, V15)
	ADD $8, R12
	CMP $16, R12
	BNE half

	MOVD R17, R9
	ADD  $32, R0
	SUBS $8, R11
	BLE  end
	CBZ  R2, rows
	ADD  $32, R2
	B    rows

end:
	RET

	// the rest of a layer
wideLayer:
	CBNZ  R25, wideCurve
	VLD1R (R26), [V31.S4]
	LEAKY(V0, V1, V2, V3)
	LEAKY(V4, V5, V6, V7)
	LEAKY(V8, V9, V10, V11)
	LEAKY(V12, V13, V14, V15)
	B     wideSum

wideCurve:
	CURVE

wideSum:
	HEAD(V0, V8, V1, V9)
	HEAD(V2, V10, V3, V11)
	HEAD(V4, V12, V5, V13)
	HEAD(V6, V14, V7, V15)
	CBZ    R0, wideMore
	MOVD   $32, R21
	VLD1   (R17), [V28.S4]
	ADD    $32, R17, R20
	MOVD   R0, R19
	MOVD   R2, R23
	MIX(V28)
	PASS
	ADD    $16, R17, R20
	VLD1.P (R20)(R21), [V28.S4]
	ADD    $16, R19, R0
	ADD    $16, R23, R2
	MIX(V28)
	PASS
	SUB    $16, R0
	SUB    $16, R2

wideMore:
	ADD $8, R12
	CMP $16, R12
	BNE half
	RET

narrow:
	VLD1 (R10), [V30.S4]
	SAME(V30, V0, V1, V2, V3, V4, V5, V6, V7)
	SAME(V30, V8, V9, V10, V11, V12, V13, V14, V15)

run:
	MOVWU.P 4(R5), R19
	MOVWU.P 4(R6), R20
	MOVWU.P 4(R7), R21
	MOVWU.P 4(R7), R22
	ADD     R19<<2, R4, R19
	ADD     R20<<2, R4, R20

inputs:
	PRFM (R20), PLDL1KEEP
	PRFM 64(R20), PLDL1KEEP
	PRFM 128(R20), PLDL1KEEP
	PRFM 192(R20), PLDL1KEEP
	ADD  $256, R20
	MOVD R19, R23
	ADD  $16, R19
	EIGHT(R23, R21)
	CMP  $2, R22
	BLT  one
	BEQ  two
	CMP  $3, R22
	BEQ  three
	VLD1.P 64(R9), [V24.S4, V25.S4, V26.S4, V27.S4]
	LANE(0, 24, 16, 0)
	LANE(0, 25, 16, 1)
	LANE(0, 26, 16, 2)
	LANE(0, 27, 16, 3)
	EIGHT(R23, R21)
	LANE(8, 24, 16, 0)
	LANE(8, 25, 16, 1)
	LANE(8, 26, 16, 2)
	LANE(8, 27, 16, 3)
	SUBS $4, R22
	BNE  inputs
	B    next

three:
	VLD1.P 48(R9), [V24.S4, V25.S4, V26.S4]
	LANE(0, 24, 16, 0)
	LANE(0, 25, 16, 1)
	LANE(0, 26, 16, 2)
	EIGHT(R23, R21)
	LANE(8, 24, 16, 0)
	LANE(8, 25, 16, 1)
	LANE(8, 26, 16, 2)
	B    next

two:
	VLD1.P 32(R9), [V24.S4, V25.S4]
	LANE(0, 24, 16, 0)
	LANE(0, 25, 16, 1)
	EIGHT(R23, R21)
	LANE(8, 24, 16, 0)
	LANE(8, 25, 16, 1)
	B    next

one:
	VLD1.P 16(R9), [V24.S4]
	LANE(0, 24, 16, 0)
	EIGHT(R23, R21)
	LANE(8, 24, 16, 0)

next:
	SUBS $1, R8
	BNE  run
	CBNZ R24, layer

	CBZ R2, store
	EIGHT(R2, R3)
	SUM(V0, V1, V2, V3, V4, V5, V6, V7)
	EIGHT(R2, R3)
	SUM(V8, V9, V10, V11, V12, V13, V14, V15)

store:
	STORE(R0, V0, V1, V2, V3, V4, V5, V6, V7)
	STORE(R0, V8, V9, V10, V11, V12, V13, V14, V15)
	RET

layer:
	CBNZ  R25, curve
	VLD1R (R26), [V31.S4]
	LEAKY(V0, V1, V2, V3)
	LEAKY(V4, V5, V6, V7)
	LEAKY(V8, V9, V10, V11)
	LEAKY(V12, V13, V14, V15)
	B     sumUp

curve:
	CURVE

sumUp:
	HEAD(V0, V1, V2, V3)
	HEAD(V4, V5, V6, V7)
	HEAD(V8, V9, V10, V11)
	HEAD(V12, V13, V14, V15)
	CBZ    R0, end
	VLD1.P 16(R9), [V29.S4]
	VLD1   (R9), [V24.S4, V25.S4, V26.S4, V27.S4]
	SAME(V29, V16, V17, V18, V19, V20, V21, V22, V23)
	LANE(16, 24, 0, 0)
	LANE(16, 25, 0, 1)
	LANE(16, 26, 0, 2)
	LANE(16, 27, 0, 3)
	PASS
	SAME(V29, V16, V17, V18, V19, V20, V21, V22, V23)
	LANE(16, 24, 8, 0)
	LANE(16, 25, 8, 1)
	LANE(16, 26, 8, 2)
	LANE(16, 27, 8, 3)
	PASS
	RET

// ADD8 is eight of d += n·m, over four numbers each.
#define ADD8(m) \
	VFMLA V16.S4, m.S4, V0.S4 \
	VFMLA V17.S4, m.S4, V1.S4 \
	VFMLA V18.S4, m.S4, V2.S4 \
	VFMLA V19.S4, m.S4, V3.S4 \
	VFMLA V20.S4, m.S4, V4.S4 \
	VFMLA V21.S4, m.S4, V5.S4 \
	VFMLA V22.S4, m.S4, V6.S4 \
	VFMLA V23.S4, m.S4, V7.S4

// PAIRS is the sums of neighbors in n, then in m.
#define PAIRS(d, n, m) WORD $(0x6e20d400 | m<<16 | n<<5 | d)

// func dots(output *float32, outputStep int, numbers *float32, at *int32, shape *run, runs int, weights, biases *float32)
TEXT ·dots(SB), NOSPLIT, $0-64
	MOVD  output+0(FP), R0
	MOVD  outputStep+8(FP), R1
	MOVD  numbers+16(FP), R4
	MOVD  biases+56(FP), R10
	VLD1R (R10), [V30.S4]
	LSL   $2, R1
	MOVD  $0, R12

dotHalf:
	MOVD at+24(FP), R5
	MOVD shape+32(FP), R7
	MOVD runs+40(FP), R8
	MOVD weights+48(FP), R9
	VEOR V0.B16, V0.B16, V0.B16
	SAME(V0, V0, V1, V2, V3, V4, V5, V6, V7)

dotRun:
	MOVWU.P 4(R5), R19
	MOVWU.P 4(R7), R21
	MOVWU.P 4(R7), R22
	ADD     R19<<2, R4, R19
	MADD    R12, R19, R21, R19

dotInputs:
	MOVD   R19, R23
	ADD    $16, R19
	VLD1.P 16(R9), [V24.S4]
	EIGHT(R23, R21)
	ADD8(V24)
	SUBS   $4, R22
	BGT    dotInputs
	SUBS   $1, R8
	BNE    dotRun

	PAIRS(0, 0, 1)
	PAIRS(2, 2, 3)
	PAIRS(4, 4, 5)
	PAIRS(6, 6, 7)
	PAIRS(0, 0, 2)
	PAIRS(4, 4, 6)
	VFADD  V30.S4, V0.S4, V0.S4
	VFADD  V30.S4, V4.S4, V4.S4
	VST1.P V0.S[0], (R0)(R1)
	VST1.P V0.S[1], (R0)(R1)
	VST1.P V0.S[2], (R0)(R1)
	VST1.P V0.S[3], (R0)(R1)
	VST1.P V4.S[0], (R0)(R1)
	VST1.P V4.S[1], (R0)(R1)
	VST1.P V4.S[2], (R0)(R1)
	VST1.P V4.S[3], (R0)(R1)
	ADD    $8, R12
	CMP    $16, R12
	BNE    dotHalf
	RET

// func activate(frames, sum *float32, count int, constants *constants, tanh bool)
TEXT ·activate(SB), NOSPLIT, $0-33
	MOVD    frames+0(FP), R0
	MOVD    sum+8(FP), R1
	MOVD    count+16(FP), R2
	MOVD    constants+24(FP), R6
	MOVBU   tanh+32(FP), R7
	VLD1R.P 4(R6), [V29.S4]
	CONSTANTS(R6)

	// what reads has a register of its own, so as not to wait for what writes
	MOVD R0, R3
	MOVD R1, R4

part:
	VLD1.P 32(R3), [V0.S4, V1.S4]
	CBNZ  R7, tanh
	VFMUL V0.S4, V29.S4, V2.S4
	VFMUL V1.S4, V29.S4, V3.S4
	VFMAX V2.S4, V0.S4, V0.S4
	VFMAX V3.S4, V1.S4, V1.S4
	B     sum

tanh:
	TANH(V0, V4, V5, V6, V7)
	TANH(V1, V8, V9, V10, V11)

sum:
	VST1.P [V0.S4, V1.S4], 32(R0)
	CBZ    R1, more
	VLD1.P 32(R4), [V2.S4, V3.S4]
	VFADD  V0.S4, V2.S4, V2.S4
	VFADD  V1.S4, V3.S4, V3.S4
	VST1.P [V2.S4, V3.S4], 32(R1)

more:
	SUBS $8, R2
	BNE  part
	RET

// COLUMN adds sixteen weights times a lane of V8 to four registers from d.
#define COLUMN(d, w, lane) \
	FMLA(d+0, w+0, 8, lane) \
	FMLA(d+1, w+1, 8, lane) \
	FMLA(d+2, w+2, 8, lane) \
	FMLA(d+3, w+3, 8, lane)

// func gates(output, weights, input *float32, rows, columns int)
TEXT ·gates(SB), NOSPLIT, $0-40
	MOVD output+0(FP), R0
	MOVD weights+8(FP), R1
	MOVD input+16(FP), R2
	MOVD rows+24(FP), R3
	MOVD columns+32(FP), R4

rows:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	VEOR V4.B16, V4.B16, V4.B16
	VEOR V5.B16, V5.B16, V5.B16
	VEOR V6.B16, V6.B16, V6.B16
	VEOR V7.B16, V7.B16, V7.B16
	MOVD R2, R5
	SUBS $4, R4, R6
	BLT  rest

columns:
	VLD1.P 16(R5), [V8.S4]
	VLD1.P 64(R1), [V16.S4, V17.S4, V18.S4, V19.S4]
	VLD1.P 64(R1), [V20.S4, V21.S4, V22.S4, V23.S4]
	VLD1.P 64(R1), [V24.S4, V25.S4, V26.S4, V27.S4]
	VLD1.P 64(R1), [V28.S4, V29.S4, V30.S4, V31.S4]
	COLUMN(0, 16, 0)
	COLUMN(4, 20, 1)
	COLUMN(0, 24, 2)
	COLUMN(4, 28, 3)
	SUBS   $4, R6
	BGE    columns

rest:
	ADDS $4, R6
	BEQ  sum

column:
	VLD1R.P 4(R5), [V8.S4]
	VLD1.P  64(R1), [V16.S4, V17.S4, V18.S4, V19.S4]
	COLUMN(0, 16, 0)
	SUBS    $1, R6
	BNE     column

sum:
	VFADD   V4.S4, V0.S4, V0.S4
	VFADD   V5.S4, V1.S4, V1.S4
	VFADD   V6.S4, V2.S4, V2.S4
	VFADD   V7.S4, V3.S4, V3.S4
	VST1.P  [V0.S4, V1.S4, V2.S4, V3.S4], 64(R0)
	SUBS    $16, R3
	BNE     rows
	RET

// func cells(gates, kept, output *float32, count int, constants *constants)
TEXT ·cells(SB), NOSPLIT, $0-40
	MOVD  gates+0(FP), R0
	MOVD  kept+8(FP), R1
	MOVD  output+16(FP), R2
	MOVD  count+24(FP), R3
	MOVD  constants+32(FP), R6
	ADD   R3<<2, R0, R4
	ADD   R3<<2, R4, R5
	ADD   R3<<2, R5, R7
	ADD   $4, R6
	CONSTANTS(R6)
	FMOVS $0.5, F29
	VDUP  V29.S[0], V29.S4

cell:
	VLD1.P 16(R0), [V0.S4]
	VLD1.P 16(R4), [V1.S4]
	VLD1.P 16(R5), [V2.S4]
	VLD1.P 16(R7), [V3.S4]
	VLD1   (R1), [V16.S4]
	TANH(V0, V4, V5, V6, V7)
	TANH(V1, V4, V5, V6, V7)
	TANH(V2, V4, V5, V6, V7)
	TANH(V3, V4, V5, V6, V7)
	VORR   V29.B16, V29.B16, V17.B16
	VFMLA  V29.S4, V0.S4, V17.S4
	VORR   V29.B16, V29.B16, V18.B16
	VFMLA  V29.S4, V1.S4, V18.S4
	VORR   V29.B16, V29.B16, V19.B16
	VFMLA  V29.S4, V3.S4, V19.S4
	VFMUL  V18.S4, V16.S4, V16.S4
	VFMLA  V17.S4, V2.S4, V16.S4
	VST1.P [V16.S4], 16(R1)
	TANH(V16, V4, V5, V6, V7)
	VFMUL  V19.S4, V16.S4, V16.S4
	VST1.P [V16.S4], 16(R2)
	SUBS   $4, R3
	BNE    cell
	RET
