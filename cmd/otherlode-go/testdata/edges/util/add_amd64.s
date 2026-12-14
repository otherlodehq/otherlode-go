#include "textflag.h"

// func addAsm(a, b int) int
TEXT ·addAsm(SB), NOSPLIT, $0-24
	MOVQ a+0(FP), AX
	ADDQ b+8(FP), AX
	MOVQ AX, ret+16(FP)
	RET
