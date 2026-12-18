package gomod

import (
	"fmt"
	"os"
	"path/filepath"
)

// Module is a required module and the directory holding its source.
type Module struct {
	Path, Version, Dir string
}

// BuildList returns one Module per require line, with the replace lines
// applied, or a reason when it cannot name a module's source exactly. In
// vendor mode Dir is under modRoot/vendor and may not exist. Otherwise it must.
func BuildList(f *File, modRoot, modCache string, vendor bool) ([]Module, string) {
	if f.Go == "" {
		return nil, "go.mod has no go directive"
	}
	if goCompare(f.Go, "1.17") < 0 {
		return nil, fmt.Sprintf("go.mod says go %s, below 1.17", f.Go)
	}
	excluded := map[[2]string]bool{}
	for _, x := range f.Exclude {
		excluded[[2]string{x.Path, x.Version}] = true
	}
	for _, r := range f.Require {
		if excluded[[2]string{r.Path, r.Version}] {
			return nil, fmt.Sprintf("go.mod excludes %s, which it requires", describe(r.Path, r.Version))
		}
	}

	replace := map[[2]string]Replace{}
	for _, r := range f.Replace {
		k := [2]string{r.OldPath, r.OldVersion}
		if prev, dup := replace[k]; dup && prev != r {
			return nil, fmt.Sprintf("go.mod replaces %s twice with different targets", describe(r.OldPath, r.OldVersion))
		}
		replace[k] = r
	}
	required := map[string]bool{}
	for _, r := range f.Require {
		if required[r.Path] {
			return nil, fmt.Sprintf("go.mod requires %s more than once", r.Path)
		}
		if r.Path == f.Module {
			return nil, fmt.Sprintf("go.mod requires its own module %s", r.Path)
		}
		required[r.Path] = true
	}

	var list []Module
	for _, r := range f.Require {
		m := Module{Path: r.Path, Version: r.Version}
		if vendor {
			if err := checkPath(r.Path, importPath); err != nil {
				return nil, fmt.Sprintf("module %s: malformed module path: %v", describe(r.Path, r.Version), err)
			}
			m.Dir = filepath.Join(modRoot, "vendor", filepath.FromSlash(r.Path))
			list = append(list, m)
			continue
		}
		rep, replaced := replace[[2]string{r.Path, r.Version}]
		if !replaced {
			rep, replaced = replace[[2]string{r.Path, ""}]
		}
		switch {
		case replaced && rep.NewVersion == "":
			dir := filepath.FromSlash(rep.NewPath)
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(modRoot, dir)
			}
			m.Dir = dir
			if !isDir(dir) {
				return nil, fmt.Sprintf("replace directory %s for %s does not exist", dir, describe(r.Path, r.Version))
			}
		default:
			path, version := r.Path, r.Version
			if replaced {
				path, version = rep.NewPath, rep.NewVersion
			}
			ep, err := EscapePath(path)
			if err != nil {
				return nil, fmt.Sprintf("module %s: %v", describe(path, version), err)
			}
			ev, err := EscapeVersion(version)
			if err != nil {
				return nil, fmt.Sprintf("module %s: %v", describe(path, version), err)
			}
			m.Dir = filepath.Join(modCache, filepath.FromSlash(ep)+"@"+ev)
			if !isDir(m.Dir) {
				return nil, fmt.Sprintf("module %s is not in the module cache at %s, run go mod download", describe(path, version), m.Dir)
			}
			if _, err := os.Stat(filepath.Join(modCache, "cache", "download", filepath.FromSlash(ep), "@v", ev+".partial")); err == nil {
				return nil, fmt.Sprintf("module %s is partly extracted in the module cache at %s, run go mod download", describe(path, version), m.Dir)
			}
		}
		list = append(list, m)
	}
	return list, ""
}

func isDir(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

// VendorMode reports whether a build reads vendor/, given the -mod flag, the
// go directive's version and whether modRoot/vendor is a directory. It does
// not check for a modules.txt marked as a workspace's.
func VendorMode(goVersion, modFlag string, vendorDirExists bool) bool {
	switch modFlag {
	case "vendor":
		return true
	case "":
		return vendorDirExists && goVersion != "" && goCompare(goVersion, "1.14") >= 0
	}
	return false
}
