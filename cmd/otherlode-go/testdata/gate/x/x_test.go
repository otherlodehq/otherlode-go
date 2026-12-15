package x

import (
	"fmt"
	"testing"
	_ "unsafe"

	_ "go.otherlode.dev/go/otherlode"
)

//go:linkname gateReport go.otherlode.dev/go/otherlode.gateReport
var gateReport string

func TestGate(t *testing.T) {
	_ = G()
	fmt.Println("gate:", gateReport)
}
