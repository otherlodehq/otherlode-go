package listing

import (
	"errors"
	"go/build"
	"path/filepath"
	"slices"
)

// SelectFiles returns the paths of the non-test Go files in dir that ctxt
// compiles, sorted by name, and their package name. A directory with none
// gives no files and no error.
func SelectFiles(ctxt *build.Context, dir string) ([]string, string, error) {
	p, err := ctxt.ImportDir(dir, 0)
	if err != nil {
		var none *build.NoGoError
		if errors.As(err, &none) {
			return nil, "", nil
		}
		return nil, "", err
	}
	names := slices.Concat(p.GoFiles, p.CgoFiles)
	if len(names) == 0 {
		return nil, "", nil
	}
	slices.Sort(names)
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = filepath.Join(dir, n)
	}
	return out, p.Name, nil
}
