#include "textflag.h"

// func FlushDenormals(): FPCR.FZ and DN
TEXT ·FlushDenormals(SB), NOSPLIT, $0-0
	MRS FPCR, R0
	ORR $(3<<24), R0
	MSR R0, FPCR
	RET
