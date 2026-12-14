package native

/*
extern int goCallback(int);
static int call(int x) { return goCallback(x); }
*/
import "C"

//export goCallback
func goCallback(x C.int) C.int { return x + 1 }

func Call(a int) int { return int(C.call(C.int(a))) }
