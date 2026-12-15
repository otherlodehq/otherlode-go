package shop

import (
	"testing"

	_ "go.otherlode.dev/go/otherlode"
)

type fakeStore struct{ puts int }

func (f *fakeStore) Put() {
	for i := 0; i < 2; i++ {
		f.puts++
	}
}

func TestInternal(t *testing.T) {
	s := New()
	f := &fakeStore{}
	f.Put()
	switch f.puts {
	case 2:
		if s.CalledByInternal() != 1 {
			t.Fatal("CalledByInternal")
		}
	default:
		t.Fatal("puts")
	}
}

func TestSubtest(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		if New().CalledBySubtest() != 3 {
			t.Fatal("CalledBySubtest")
		}
	})
}

func TestExportMethod(t *testing.T) {
	if New().OnlyInTests() != 4 {
		t.Fatal("OnlyInTests")
	}
}
