package boom

import (
	"testing"

	_ "go.otherlode.dev/go/otherlode"
)

func TestBefore(t *testing.T) {}

func TestPanic(t *testing.T) {
	Boom("boom")
}
