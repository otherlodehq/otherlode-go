package surfacetest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type recorder struct {
	testing.TB
	errors []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func TestCheckReportsWhatAWeaveAdds(t *testing.T) {
	const before = "package p\n\ntype Mux struct{ n int }\n\ntype Seam interface{ Get() }\n"
	for name, c := range map[string]struct{ after, want string }{
		"nothing":             {before, ""},
		"an unexported":       {"package p\n\ntype Mux struct{ n, m int }\n\ntype Seam interface{ Get() }\n", ""},
		"a field":             {"package p\n\ntype Mux struct{ n int; M int }\n\ntype Seam interface{ Get() }\n", "the weave adds Mux.M"},
		"an embedded field":   {"package p\n\ntype Mux struct{ n int; sync.Mutex }\n\ntype Seam interface{ Get() }\n", "the weave adds Mux embedding sync.Mutex"},
		"an embedded lower":   {"package p\n\ntype Mux struct{ n int; *state }\n\ntype Seam interface{ Get() }\n", "the weave adds Mux embedding *state"},
		"an interface method": {"package p\n\ntype Mux struct{ n int }\n\ntype Seam interface{ Get(); Put() }\n", "the weave adds Seam.Put"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			b, a := filepath.Join(dir, "before.go"), filepath.Join(dir, "after.go")
			for path, text := range map[string]string{b: before, a: c.after} {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := &recorder{TB: t}
			Check(r, []string{b}, []string{a})
			var want []string
			if c.want != "" {
				want = []string{c.want}
			}
			if !slices.Equal(r.errors, want) {
				t.Errorf("got %q, want %q", r.errors, want)
			}
		})
	}
}
