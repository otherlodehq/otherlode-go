package otherlode

import (
	"path"
	"regexp"
	"strings"
)

type namer struct {
	mainPath string
	goroot   string
	dirs     map[string]string
	index    map[string]map[string]string
}

var closureElem = regexp.MustCompile(`^(func|gowrap|deferwrap)[0-9]+$|^[0-9]+$`)

var genericMethod = regexp.MustCompile(`^\)?\.[\pL_][\pL\pN_]*$`)

func parseDirs(table string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(table, "\n") {
		if dir, pkg, ok := strings.Cut(line, "\t"); ok && dir != "" && pkg != "" {
			out[dir] = pkg
		}
	}
	return out
}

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
	dir := path.Dir(strings.ReplaceAll(file, "\\", "/"))
	if pkg := n.dirs[dir]; pkg != "" {
		return pkg
	}
	if strings.HasPrefix(dir, "/") {
		if n.goroot != "" && strings.HasPrefix(dir, n.goroot+"/src/") {
			return strings.TrimPrefix(dir, n.goroot+"/src/")
		}
		return ""
	}
	if dir == "." {
		return ""
	}
	if i := strings.IndexByte(dir, '@'); i >= 0 {
		rest := ""
		if j := strings.IndexByte(dir[i:], '/'); j >= 0 {
			rest = dir[i+j:]
		}
		dir = dir[:i] + rest
	}
	return dir
}

func (n *namer) handler(kind int, name, file string) (class, method, descriptor string) {
	switch kind {
	case 1:
		class, method = n.functionClass(name, file)
		// Go wraps a generic function or method value in a closure, so closure numbers in generic code differ from the listing's.
		if strings.Contains(name, "[") && closureElem.MatchString(method[strings.LastIndexByte(method, '.')+1:]) {
			method = ""
		}
	case 2:
		pkg, rest, ok := strings.Cut(name, ".")
		if !ok {
			return "", "", ""
		}
		if i := strings.IndexByte(rest, '['); i >= 0 {
			rest = rest[:i]
		}
		class, method = n.mapMain(pkg)+"."+rest, "ServeHTTP"
	case 3:
		pkg, rest := splitName(name)
		if pkg == "" {
			return "", "", ""
		}
		if i := strings.IndexByte(rest, '['); i >= 0 {
			rest = rest[:i]
		}
		return n.mapMain(pkg) + "." + rest, "", ""
	default:
		return "", "", ""
	}
	if d, ok := n.index[class][method]; ok && method != "" {
		return class, method, d
	}
	if d, ok := n.index[class][method+"[...]"]; ok && method != "" {
		return class, method + "[...]", d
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
	rest = dropTypeArgs(rest)
	fp := n.filePackage(file)
	if fp != "" && fp != pkg && fp+"_test" != pkg {
		return fp + "/" + path.Base(file), ""
	}
	if strings.HasPrefix(rest, "(") {
		end := strings.IndexByte(rest, ')')
		if end < 0 || end+2 > len(rest) || rest[end+1] != '.' {
			return n.renamedCopy(fp, file)
		}
		method := rest[end+2:]
		if !confirmedMethod(method) {
			return n.renamedCopy(fp, file)
		}
		return pkg + "." + strings.TrimPrefix(rest[1:end], "*"), method
	}
	parts := strings.Split(rest, ".")
	base := len(parts)
	for base > 1 && closureElem.MatchString(parts[base-1]) {
		base--
	}
	switch {
	case base == 1:
		if file == "" || strings.HasPrefix(file, "<") {
			return "", ""
		}
		return pkg + "/" + path.Base(file), rest
	case base == 2 && n.index[pkg+"."+parts[0]] != nil:
		return pkg + "." + parts[0], strings.Join(parts[1:], ".")
	}
	return n.renamedCopy(fp, file)
}

func dropTypeArgs(name string) string {
	first, last := strings.IndexByte(name, '['), strings.LastIndexByte(name, ']')
	if first < 0 || last < first {
		return name
	}
	head, tail := name[:first], name[last+1:]
	// Go shortens each list of type arguments to "[...]", but leaves part of one whose struct tags hold brackets.
	parts := strings.Split(name[first:last+1], "[...]")
	if len(parts) == 3 && genericMethod.MatchString(parts[1]) && !strings.HasPrefix(tail, ")") &&
		strings.HasPrefix(parts[1], ")") == strings.Contains(head, "(") {
		return head + parts[1] + tail
	}
	return head + tail
}

func (n *namer) renamedCopy(filePkg, file string) (class, method string) {
	if filePkg == "" {
		return "", ""
	}
	return filePkg + "/" + path.Base(file), ""
}

func confirmedMethod(method string) bool {
	parts := strings.Split(method, ".")
	for len(parts) > 1 && closureElem.MatchString(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	return len(parts) == 1
}

func (n *namer) registrant(fn, file string) string {
	if fn == "" || fn == "runtime.goexit" {
		return ""
	}
	if fp := n.filePackage(file); fp != "" {
		return fp
	}
	pkg, _ := splitName(fn)
	return n.mapMain(pkg)
}
