package shop

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	CalledByMain()
	os.Exit(m.Run())
}
