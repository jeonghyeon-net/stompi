#include "textflag.h"

// func FlushDenormals()
//
// It sets FZ and DN of the FPCR.
TEXT ·FlushDenormals(SB), NOSPLIT, $0-0
	MRS FPCR, R0
	ORR $(3<<24), R0
	MSR R0, FPCR
	RET
