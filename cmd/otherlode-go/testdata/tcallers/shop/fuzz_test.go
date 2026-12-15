package shop

import "testing"

func FuzzCalled(f *testing.F) {
	f.Add(1)
	f.Fuzz(func(t *testing.T, x int) {
		if CalledByFuzz(x) != x+9 {
			t.Fatal("CalledByFuzz")
		}
	})
}
