package ok

import (
	"fmt"
	"testing"

	_ "go.otherlode.dev/go/otherlode"
)

func TestAdd(t *testing.T) {
	t.Log("adding")
	if Add(1, 2) != 3 {
		t.Fatal("Add")
	}
}

func TestSub(t *testing.T) {
	for _, c := range []struct {
		name    string
		a, b, w int
	}{{"pos", 1, 2, 3}, {"neg", -1, 2, 2}} {
		t.Run(c.name, func(t *testing.T) {
			if got := Add(c.a, c.b); got != c.w {
				t.Errorf("Add(%d, %d) = %d", c.a, c.b, got)
			}
		})
	}
}

func BenchmarkAdd(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Add(i, 1)
	}
}

func FuzzAdd(f *testing.F) {
	f.Add(1, 2)
	f.Add(0, 0)
	f.Fuzz(func(t *testing.T, a, b int) {
		if a >= 0 && Add(a, b) != a+b {
			t.Fatalf("Add(%d, %d)", a, b)
		}
	})
}

func ExampleAdd() {
	fmt.Println(Add(1, 2))
	// Output: 3
}
