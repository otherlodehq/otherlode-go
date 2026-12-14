package otherlode

import (
	"path"
	"regexp"
	"strings"
)

type namer struct {
	mainPath string
	dirs     map[string]string
	index    map[string]map[string]string
}

var closureElem = regexp.MustCompile(`^(func|gowrap|deferwrap)[0-9]+$|^[0-9]+$`)

func parseDirs(table string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(table, "\n") {
		if dir, pkg, ok := strings.Cut(line, "\t"); ok && dir != "" && pkg != "" {
			out[dir] = pkg
		}
	}
	return out
}

// splitName cuts the import path off the front of a runtime function name
// and undoes the escaping of a dot in the path's last element.
func splitName(fn string) (pkg, rest string) {
	s := fn
	if i := strings.IndexByte(s, '['); i >= 0 {
		s = s[:i]
	}
	i := strings.LastIndexByte(s, '/')
	j := strings.IndexByte(s[i+1:], '.')
	if j < 0 {
		return "", ""
	}
	end := i + 1 + j
	return unescapePath(fn[:end]), fn[end+1:]
}

func unescapePath(p string) string {
	if !strings.Contains(p, "%") {
		return p
	}
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '%' && i+2 < len(p) {
			if hi, lo := hexValue(p[i+1]), hexValue(p[i+2]); hi >= 0 && lo >= 0 {
				b.WriteByte(byte(hi<<4 | lo))
				i += 2
				continue
			}
		}
		b.WriteByte(p[i])
	}
	return b.String()
}

func hexValue(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func (n *namer) mapMain(pkg string) string {
	if pkg == "main" && n.mainPath != "" {
		return n.mainPath
	}
	return pkg
}

func (n *namer) filePackage(file string) string {
	if file == "" || strings.HasPrefix(file, "<") {
		return ""
	}
	return n.dirs[path.Dir(strings.ReplaceAll(file, "\\", "/"))]
}

// handler returns the Go class of a handler, and the method and descriptor
// when the class and method name a function the weaver wove. kind is 1 for a
// function, with its runtime name and file, and 2 for a type, with its
// package path and name joined by a dot.
func (n *namer) handler(kind int, name, file string) (class, method, descriptor string) {
	switch kind {
	case 1:
		class, method = n.functionClass(name, file)
	case 2:
		pkg, rest, ok := strings.Cut(name, ".")
		if !ok {
			return "", "", ""
		}
		if i := strings.IndexByte(rest, '['); i >= 0 {
			rest = rest[:i]
		}
		class, method = n.mapMain(pkg)+"."+rest, "ServeHTTP"
	default:
		return "", "", ""
	}
	if d, ok := n.index[class][method]; ok && method != "" {
		return class, method, d
	}
	return class, "", ""
}

func (n *namer) functionClass(name, file string) (class, method string) {
	name = strings.TrimSuffix(name, "-fm")
	pkg, rest := splitName(name)
	if pkg == "" {
		return "", ""
	}
	pkg = n.mapMain(pkg)
	if fp := n.filePackage(file); fp != "" && fp != pkg {
		return fp + "/" + path.Base(file), ""
	}
	rest = strings.ReplaceAll(rest, "[...]", "")
	if strings.HasPrefix(rest, "(") {
		end := strings.IndexByte(rest, ')')
		if end < 0 || end+2 > len(rest) {
			return "", ""
		}
		recv := strings.TrimPrefix(rest[1:end], "*")
		if i := strings.IndexByte(recv, '['); i >= 0 {
			recv = recv[:i]
		}
		return pkg + "." + recv, rest[end+2:]
	}
	parts := strings.Split(rest, ".")
	if len(parts) >= 2 && !closureElem.MatchString(parts[1]) {
		return pkg + "." + parts[0], strings.Join(parts[1:], ".")
	}
	if file == "" || strings.HasPrefix(file, "<") {
		return "", ""
	}
	return pkg + "/" + path.Base(file), rest
}

// registrant returns the import path of the package that holds a frame, or
// "" when the frame names none.
func (n *namer) registrant(fn, file string) string {
	if fp := n.filePackage(file); fp != "" {
		return fp
	}
	if fn == "" || fn == "runtime.goexit" {
		return ""
	}
	pkg, _ := splitName(fn)
	return n.mapMain(pkg)
}
