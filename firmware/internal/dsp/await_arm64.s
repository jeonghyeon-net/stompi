#include "textflag.h"

// func Await(p *atomic.Uint32, v uint32)
TEXT ·Await(SB), NOSPLIT, $0-12
	MOVD p+0(FP), R0
	MOVWU v+8(FP), R1
	LDAXRW (R0), R2
	CMPW R1, R2
	BNE changed
	WFE
	RET
changed:
	CLREX
	RET
