#include "textflag.h"

// Eight frames at a time go through all operations. V0 is the sum, V1 what is read, V2
// and V3 are the shares of the coming and the present place, V5 what Keep keeps.

// HALF puts half of V1, cut towards zero, in V6.
#define HALF \
	VUSHR $15, V1.H8, V6.H8 \
	VADD  V1.H8, V6.H8, V6.H8 \
	WORD  $0x4f1f04c6 // SSHR $1, V6.H8, V6.H8

// func work(memory *int16, operations *operation, count, now int, fade *[8]int16, keep int)
TEXT ·work(SB), NOSPLIT, $0-48
	MOVD  memory+0(FP), R1
	MOVD  operations+8(FP), R2
	MOVD  count+16(FP), R3
	MOVD  now+24(FP), R4
	MOVD  fade+32(FP), R5
	MOVD  keep+40(FP), R6
	MOVD  $0x20000, R7
	VLD1  (R5), [V2.H8]
	VMOVI $255, V3.B16
	VUSHR $1, V3.H8, V3.H8
	VSUB  V2.H8, V3.H8, V3.H8
	VDUP  R6, V5.H8
	VEOR  V0.B16, V0.B16, V0.B16

operation:
	MOVD.P 8(R2), R8
	UXTH   R8, R9
	CMP    $3, R9
	BEQ    store
	BHI    keep
	UBFX   $16, R8, $16, R10
	UBFX   $32, R8, $16, R11
	ADD    R4, R10, R12
	AND    $0xffff, R12
	ADD    R12<<1, R1, R12
	VLD1   (R12), [V1.H8]
	CMP    R10, R11
	BEQ    read
	ADD    R4, R11
	AND    $0xffff, R11
	ADD    R11<<1, R1, R11
	VLD1   (R11), [V4.H8]
	WORD   $0x6e63b421    // SQRDMULH V3.H8, V1.H8, V1.H8
	WORD   $0x6e62b484    // SQRDMULH V2.H8, V4.H8, V4.H8
	VADD   V4.H8, V1.H8, V1.H8

read:
	HALF
	CMP  $1, R9
	BEQ  add
	BHI  smear
	VMOV V6.B16, V0.B16
	SUBS $1, R3
	BNE  operation
	RET

add:
	WORD $0x4e660c00 // SQADD V6.H8, V0.H8, V0.H8
	SUBS $1, R3
	BNE  operation
	RET

smear:
	VMOV V1.B16, V7.B16
	WORD $0x4e660c01    // SQADD V6.H8, V0.H8, V1.H8
	WORD $0x6e60b821    // NEG V1.H8, V1.H8
	VMOV V1.B16, V0.B16
	HALF
	WORD $0x4e670cc6    // SQADD V7.H8, V6.H8, V6.H8

store:
	LSR  $48, R8, R12
	ADD  R4, R12
	AND  $0xffff, R12
	ADD  R12<<1, R1, R13
	VST1 [V0.H8], (R13)
	CBNZ R12, stored
	ADD  R7, R13
	VST1 [V0.H8], (R13)

stored:
	CMP  $3, R9
	BEQ  next
	VMOV V6.B16, V0.B16

next:
	SUBS $1, R3
	BNE  operation
	RET

keep:
	VUSHR $15, V0.H8, V6.H8
	WORD  $0x4e65b400       // SQDMULH V5.H8, V0.H8, V0.H8
	VADD  V6.H8, V0.H8, V0.H8 // towards zero, or a quiet tail would never end
	SUBS $1, R3
	BNE  operation
	RET
