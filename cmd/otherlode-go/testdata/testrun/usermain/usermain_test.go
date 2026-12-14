package usermain

import (
	"os"
	"strconv"
	"testing"

	_ "go.otherlode.dev/go/otherlode"
)

func TestMain(m *testing.M) {
	code := m.Run()
	if v, err := strconv.Atoi(os.Getenv("TR_EXIT")); err == nil {
		code = v
	}
	os.Exit(code)
}

func TestTwice(t *testing.T) {
	if Twice(2) != 4 {
		t.Fatal("Twice")
	}
}
