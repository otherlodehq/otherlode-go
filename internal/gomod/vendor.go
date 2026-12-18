package gomod

import (
	"fmt"
	"strings"
)

// VendorModule is one module recorded in vendor/modules.txt. Replaced is set
// when its "#" line carries "=>" and a target, and ReplacePath and
// ReplaceVersion hold the target.
type VendorModule struct {
	Path, Version  string
	Explicit       bool
	GoVersion      string
	Replaced       bool
	ReplacePath    string
	ReplaceVersion string
	Packages       []string
}

// ModulesTxt is a parsed vendor/modules.txt. Workspace is set when its first
// line marks it as a workspace's. Modules holds each distinct path and version
// in order of first appearance.
type ModulesTxt struct {
	Workspace bool
	Modules   []*VendorModule
}

// ParseModulesTxt reads vendor/modules.txt. It skips a line it does not
// understand.
func ParseModulesTxt(data []byte) *ModulesTxt {
	t := &ModulesTxt{}
	byKey := map[[2]string]*VendorModule{}
	get := func(path, version string) *VendorModule {
		k := [2]string{path, version}
		m := byKey[k]
		if m == nil {
			m = &VendorModule{Path: path, Version: version}
			byKey[k] = m
			t.Modules = append(t.Modules, m)
		}
		return m
	}

	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 {
		if ann, ok := strings.CutPrefix(lines[0], "## "); ok {
			for _, e := range strings.Split(ann, ";") {
				if strings.TrimSpace(e) == "workspace" {
					t.Workspace = true
				}
			}
		}
	}

	var mod *VendorModule
	for _, line := range lines {
		if strings.HasPrefix(line, "# ") {
			f := strings.Fields(line)
			if len(f) < 3 {
				continue
			}
			switch {
			case semverValid(f[2]):
				mod = get(f[1], f[2])
				f = f[3:]
			case f[2] == "=>":
				mod = get(f[1], "")
				f = f[2:]
			default:
				mod = nil
				continue
			}
			if len(f) >= 2 && f[0] == "=>" {
				switch {
				case len(f) == 2:
					mod.Replaced, mod.ReplacePath, mod.ReplaceVersion = true, f[1], ""
				case len(f) == 3 && semverValid(f[2]):
					mod.Replaced, mod.ReplacePath, mod.ReplaceVersion = true, f[1], f[2]
				}
			}
			continue
		}
		if mod == nil {
			continue
		}
		if ann, ok := strings.CutPrefix(line, "## "); ok {
			for _, e := range strings.Split(ann, ";") {
				e = strings.TrimSpace(e)
				if e == "explicit" {
					mod.Explicit = true
				}
				if v, ok := strings.CutPrefix(e, "go "); ok {
					mod.GoVersion = v
				}
			}
			continue
		}
		if f := strings.Fields(line); len(f) == 1 && checkPath(f[0], importPath) == nil {
			mod.Packages = append(mod.Packages, f[0])
		}
	}
	return t
}

// CheckVendor compares go.mod with vendor/modules.txt. It returns the packages
// listed for each module path, and a reason when the two disagree. An empty
// reason does not prove that a build accepts the vendor tree.
func CheckVendor(f *File, txt *ModulesTxt) (packages map[string][]string, reason string) {
	packages = map[string][]string{}
	for _, m := range txt.Modules {
		packages[m.Path] = append(packages[m.Path], m.Packages...)
	}

	meta := map[[2]string]*VendorModule{}
	for _, m := range txt.Modules {
		meta[[2]string{m.Path, m.Version}] = m
	}
	explicit := func(path, version string) bool {
		m := meta[[2]string{path, version}]
		return m != nil && m.Explicit
	}

	vendorVersion := map[string]string{}
	var vendorList []*VendorModule
	for _, m := range txt.Modules {
		if len(m.Packages) == 0 {
			continue
		}
		if v, ok := vendorVersion[m.Path]; !ok || goModCompare(v, m.Version) < 0 {
			vendorList = append(vendorList, m)
			vendorVersion[m.Path] = m.Version
		}
	}

	pre114 := goCompare(f.Go, "1.14") < 0

	var problems []string
	add := func(path, version, format string, args ...any) {
		problems = append(problems, describe(path, version)+": "+fmt.Sprintf(format, args...))
	}

	for _, r := range f.Require {
		if explicit(r.Path, r.Version) {
			continue
		}
		if pre114 {
			if vv, ok := vendorVersion[r.Path]; ok && vv != r.Version {
				add(r.Path, r.Version, "is explicitly required in go.mod, but vendor/modules.txt indicates %s@%s", r.Path, vv)
			}
		} else {
			add(r.Path, r.Version, "is explicitly required in go.mod, but not marked as explicit in vendor/modules.txt")
		}
	}

	replaceMap := map[[2]string]Replace{}
	for _, r := range f.Replace {
		replaceMap[[2]string{r.OldPath, r.OldVersion}] = r
	}
	seen := map[[2]string]bool{}
	for _, r := range f.Replace {
		k := [2]string{r.OldPath, r.OldVersion}
		if seen[k] {
			continue
		}
		seen[k] = true
		vm := meta[k]
		if r.OldPath == f.Module && r.OldVersion == "" {
			if vm != nil && vm.Replaced {
				add(r.OldPath, r.OldVersion, "is not replaced in go.mod, but marked as replaced by %s in vendor/modules.txt", describe(vm.ReplacePath, vm.ReplaceVersion))
			}
			continue
		}
		if vm == nil || !vm.Replaced {
			if pre114 && (r.OldVersion == "" || vendorVersion[r.OldPath] != r.OldVersion) {
				continue
			}
			add(r.OldPath, r.OldVersion, "is replaced in go.mod, but not marked as replaced in vendor/modules.txt")
		} else if vm.ReplacePath != r.NewPath || vm.ReplaceVersion != r.NewVersion {
			add(r.OldPath, r.OldVersion, "is replaced by %s in go.mod, but marked as replaced by %s in vendor/modules.txt",
				describe(r.NewPath, r.NewVersion), describe(vm.ReplacePath, vm.ReplaceVersion))
		}
	}

	required := map[[2]string]bool{}
	for _, r := range f.Require {
		required[[2]string{r.Path, r.Version}] = true
	}
	for _, m := range vendorList {
		if m.Explicit && !required[[2]string{m.Path, m.Version}] {
			add(m.Path, m.Version, "is marked as explicit in vendor/modules.txt, but not explicitly required in go.mod")
		}
	}

	for _, m := range txt.Modules {
		if !m.Replaced {
			continue
		}
		_, ok := replaceMap[[2]string{m.Path, m.Version}]
		if !ok {
			_, ok = replaceMap[[2]string{m.Path, ""}]
		}
		if m.Path == f.Module && m.Version == "" {
			ok = false
		}
		if !ok {
			add(m.Path, m.Version, "is marked as replaced in vendor/modules.txt, but not replaced in go.mod")
		}
	}

	if len(problems) == 0 {
		return packages, ""
	}
	reason = "vendor/modules.txt disagrees with go.mod: " + problems[0]
	if n := len(problems) - 1; n > 0 {
		reason += fmt.Sprintf(" (and %d more)", n)
	}
	return packages, reason
}

func goModCompare(a, b string) int {
	pa, oka := parseSemver(a)
	pb, okb := parseSemver(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for _, c := range []int{
		goCmpInt(pa.major, pb.major),
		goCmpInt(pa.minor, pb.minor),
		goCmpInt(pa.patch, pb.patch),
		comparePrerelease(pa.prerelease, pb.prerelease),
	} {
		if c != 0 {
			return c
		}
	}
	return 0
}

func comparePrerelease(x, y string) int {
	if x == y {
		return 0
	}
	if x == "" {
		return 1
	}
	if y == "" {
		return -1
	}
	for x != "" && y != "" {
		x, y = x[1:], y[1:]
		dx, rx := cutIdent(x)
		dy, ry := cutIdent(y)
		x, y = rx, ry
		if dx != dy {
			ix, iy := isNum(dx), isNum(dy)
			if ix != iy {
				if ix {
					return -1
				}
				return 1
			}
			if ix {
				if len(dx) < len(dy) {
					return -1
				}
				if len(dx) > len(dy) {
					return 1
				}
			}
			if dx < dy {
				return -1
			}
			return 1
		}
	}
	if x == "" {
		return -1
	}
	return 1
}

func cutIdent(x string) (id, rest string) {
	i := strings.IndexByte(x, '.')
	if i < 0 {
		return x, ""
	}
	return x[:i], x[i:]
}

func isNum(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || '9' < v[i] {
			return false
		}
	}
	return true
}
