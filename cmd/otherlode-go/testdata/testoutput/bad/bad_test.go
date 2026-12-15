package bad

import (
	"fmt"
	"testing"

	_ "go.otherlode.dev/go/otherlode"
)

func check(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

func TestHelperLine(t *testing.T) {
	check(t, Double(2), 5)
}

func TestErrorfLine(t *testing.T) {
	t.Errorf("plain %d", Double(1))
	t.Log("after the error")
}

func TestFatalLine(t *testing.T) {
	if Double(3) != 7 {
		t.Fatalf("Double(3) = %d", Double(3))
	}
	t.Log("not reached")
}

func TestPasses(t *testing.T) {
	check(t, Double(2), 4)
}

func ExampleDouble() {
	fmt.Println(Double(2))
	// Output: 5
}
