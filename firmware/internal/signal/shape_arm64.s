#include "textflag.h"

// The shapers here take four frames at once. V0 has the last ones that came in,
// V2 the means of the second halves of their steps, and V30 and V29 a half and
// a quarter.
#define START \
	MOVD  v+0(FP), R0 \
	MOVD  fours+8(FP), R1 \
	MOVD  state+16(FP), R2 \
	FMOVS (R2), F0 \
	VDUP  V0.S[0], V0.S4 \
	FMOVS 4(R2), F2 \
	VDUP  V2.S[0], V2.S4 \
	FMOVS $1.0, F31 \
	VDUP  V31.S[0], V31.S4 \
	FMOVS $0.5, F30 \
	VDUP  V30.S[0], V30.S4 \
	FMOVS $0.25, F29 \
	VDUP  V29.S[0], V29.S4

// STEPS has where each step begins in V4, its middle in V5 and its end in V3.
#define STEPS \
	VLD1  (R0), [V3.S4] \
	VEXT  $12, V3.B16, V0.B16, V4.B16 \
	VORR  V3.B16, V3.B16, V0.B16 \
	VFADD V3.S4, V4.S4, V5.S4 \
	VFMUL V30.S4, V5.S4, V5.S4

// JOIN brings the means over both halves, in V17 and V19, to one frame.
#define JOIN \
	VEXT   $12, V19.B16, V2.B16, V21.B16 \
	VORR   V19.B16, V19.B16, V2.B16 \
	VFADD  V17.S4, V17.S4, V17.S4 \
	VFADD  V21.S4, V19.S4, V21.S4 \
	VFADD  V17.S4, V21.S4, V21.S4 \
	VFMUL  V29.S4, V21.S4, V21.S4 \
	VST1.P [V21.S4], 16(R0)

#define FINISH \
	VEXT  $12, V0.B16, V0.B16, V0.B16 \
	VEXT  $12, V2.B16, V2.B16, V2.B16 \
	FMOVS F0, (R2) \
	FMOVS F2, 4(R2)

// ROOT is √(1+x²).
#define ROOT(x, to) \
	VORR   V31.B16, V31.B16, to.B16 \
	VFMLA  x.S4, x.S4, to.S4 \
	VFSQRT to.S4, to.S4

// func bend(frames *float32, fours int, state *Bend)
TEXT ·bend(SB), NOSPLIT, $0-24
	START
	FMOVS 8(R2), F1
	VDUP  V1.S[0], V1.S4 // the roots of V0

four:
	STEPS
	ROOT(V3, V6)
	ROOT(V5, V7)
	VEXT  $12, V6.B16, V1.B16, V16.B16
	VORR  V6.B16, V6.B16, V1.B16
	VFADD V4.S4, V5.S4, V17.S4
	VFADD V16.S4, V7.S4, V18.S4
	VFDIV V18.S4, V17.S4, V17.S4
	VFADD V3.S4, V5.S4, V19.S4
	VFADD V6.S4, V7.S4, V20.S4
	VFDIV V20.S4, V19.S4, V19.S4
	JOIN
	SUBS  $1, R1
	BNE   four
	FINISH
	VEXT  $12, V1.B16, V1.B16, V1.B16
	FMOVS F1, 8(R2)
	RET

// OVER is how far x is past 1 or -1.
#define OVER(x, to) \
	VFMIN x.S4, V31.S4, to.S4 \
	VFMAX to.S4, V28.S4, to.S4 \
	VFSUB to.S4, x.S4, to.S4

// MEAN is that of a clipped way from a to b, which are p and q past it: half
// of a + b - (p + q)(q - p)/(b - a), where 0/0 counts as 1.
#define MEAN(a, b, p, q, to) \
	VFSUB   a.S4, b.S4, V22.S4 \
	VFSUB   p.S4, q.S4, V23.S4 \
	VFDIV   V22.S4, V23.S4, V23.S4 \
	VFMINNM V23.S4, V31.S4, V23.S4 \
	VFADD   p.S4, q.S4, V24.S4 \
	VFADD   a.S4, b.S4, to.S4 \
	VFMLS   V23.S4, V24.S4, to.S4 \
	VFMUL   V30.S4, to.S4, to.S4

// func clip(frames *float32, fours int, state *Clip)
TEXT ·clip(SB), NOSPLIT, $0-24
	START
	FMOVS $-1.0, F28
	VDUP  V28.S[0], V28.S4
	OVER(V0, V1)

four:
	STEPS
	OVER(V3, V6)
	OVER(V5, V7)
	VEXT $12, V6.B16, V1.B16, V16.B16
	VORR V6.B16, V6.B16, V1.B16
	MEAN(V4, V5, V16, V7, V17)
	MEAN(V5, V3, V7, V6, V19)
	JOIN
	SUBS $1, R1
	BNE  four
	FINISH
	RET
