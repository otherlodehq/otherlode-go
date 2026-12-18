package gomod

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type semverParts struct {
	major, minor, patch, prerelease, build string
	short                                  string
}

func parseSemver(v string) (p semverParts, ok bool) {
	if v == "" || v[0] != 'v' {
		return
	}
	p.major, v, ok = semverInt(v[1:])
	if !ok {
		return
	}
	if v == "" {
		p.minor, p.patch, p.short = "0", "0", ".0.0"
		return
	}
	if v[0] != '.' {
		return p, false
	}
	p.minor, v, ok = semverInt(v[1:])
	if !ok {
		return
	}
	if v == "" {
		p.patch, p.short = "0", ".0"
		return
	}
	if v[0] != '.' {
		return p, false
	}
	p.patch, v, ok = semverInt(v[1:])
	if !ok {
		return
	}
	if len(v) > 0 && v[0] == '-' {
		p.prerelease, v, ok = semverPrerelease(v)
		if !ok {
			return
		}
	}
	if len(v) > 0 && v[0] == '+' {
		p.build, v, ok = semverBuild(v)
		if !ok {
			return
		}
	}
	if v != "" {
		return p, false
	}
	return p, true
}

func semverInt(v string) (t, rest string, ok bool) {
	if v == "" || v[0] < '0' || '9' < v[0] {
		return
	}
	i := 1
	for i < len(v) && '0' <= v[i] && v[i] <= '9' {
		i++
	}
	if v[0] == '0' && i != 1 {
		return
	}
	return v[:i], v[i:], true
}

func semverPrerelease(v string) (t, rest string, ok bool) {
	i, start := 1, 1
	for i < len(v) && v[i] != '+' {
		if !semverIdentChar(v[i]) && v[i] != '.' {
			return
		}
		if v[i] == '.' {
			if start == i || semverBadNum(v[start:i]) {
				return
			}
			start = i + 1
		}
		i++
	}
	if start == i || semverBadNum(v[start:i]) {
		return
	}
	return v[:i], v[i:], true
}

func semverBuild(v string) (t, rest string, ok bool) {
	i, start := 1, 1
	for i < len(v) {
		if !semverIdentChar(v[i]) && v[i] != '.' {
			return
		}
		if v[i] == '.' {
			if start == i {
				return
			}
			start = i + 1
		}
		i++
	}
	if start == i {
		return
	}
	return v[:i], v[i:], true
}

func semverIdentChar(c byte) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-'
}

func semverBadNum(v string) bool {
	i := 0
	for i < len(v) && '0' <= v[i] && v[i] <= '9' {
		i++
	}
	return i == len(v) && i > 1 && v[0] == '0'
}

func semverValid(v string) bool {
	_, ok := parseSemver(v)
	return ok
}

func semverMajor(v string) string {
	p, ok := parseSemver(v)
	if !ok {
		return ""
	}
	return v[:1+len(p.major)]
}

func semverCanonical(v string) string {
	p, ok := parseSemver(v)
	if !ok {
		return ""
	}
	if p.build != "" {
		return v[:len(v)-len(p.build)]
	}
	return v + p.short
}

func canonicalVersion(v string) string {
	cv := semverCanonical(v)
	if p, ok := parseSemver(v); ok && p.build == "+incompatible" {
		cv += "+incompatible"
	}
	return cv
}

func splitPathVersion(path string) (prefix, pathMajor string, ok bool) {
	if strings.HasPrefix(path, "gopkg.in/") {
		return splitGopkgIn(path)
	}
	i := len(path)
	dot := false
	for i > 0 && ('0' <= path[i-1] && path[i-1] <= '9' || path[i-1] == '.') {
		if path[i-1] == '.' {
			dot = true
		}
		i--
	}
	if i <= 1 || i == len(path) || path[i-1] != 'v' || path[i-2] != '/' {
		return path, "", true
	}
	prefix, pathMajor = path[:i-2], path[i-2:]
	if dot || len(pathMajor) <= 2 || pathMajor[2] == '0' || pathMajor == "/v1" {
		return path, "", false
	}
	return prefix, pathMajor, true
}

func splitGopkgIn(path string) (prefix, pathMajor string, ok bool) {
	i := len(path)
	if strings.HasSuffix(path, "-unstable") {
		i -= len("-unstable")
	}
	for i > 0 && '0' <= path[i-1] && path[i-1] <= '9' {
		i--
	}
	if i <= 1 || path[i-1] != 'v' || path[i-2] != '.' {
		return path, "", false
	}
	prefix, pathMajor = path[:i-2], path[i-2:]
	if len(pathMajor) <= 2 || pathMajor[2] == '0' && pathMajor != ".v0" {
		return path, "", false
	}
	return prefix, pathMajor, true
}

func checkPathMajor(v, pathMajor string) error {
	if strings.HasPrefix(pathMajor, ".v") && strings.HasSuffix(pathMajor, "-unstable") {
		pathMajor = strings.TrimSuffix(pathMajor, "-unstable")
	}
	if strings.HasPrefix(v, "v0.0.0-") && pathMajor == ".v1" {
		return nil
	}
	m := semverMajor(v)
	if pathMajor == "" {
		if p, ok := parseSemver(v); m == "v0" || m == "v1" || ok && p.build == "+incompatible" {
			return nil
		}
		pathMajor = "v0 or v1"
	} else if pathMajor[0] == '/' || pathMajor[0] == '.' {
		if m == pathMajor[1:] {
			return nil
		}
		pathMajor = pathMajor[1:]
	}
	return fmt.Errorf("version %q should be %s, not %s", v, pathMajor, semverMajor(v))
}

type pathKind int

const (
	modulePath pathKind = iota
	importPath
	filePath
)

var badWindowsNames = []string{
	"CON", "PRN", "AUX", "NUL",
	"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
	"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
}

func modPathOK(r rune) bool {
	return r == '-' || r == '.' || r == '_' || r == '~' ||
		'0' <= r && r <= '9' || 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z'
}

func fileNameOK(r rune) bool {
	if r < utf8.RuneSelf {
		if '0' <= r && r <= '9' || 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z' {
			return true
		}
		return strings.ContainsRune("!#$%&()+,-.=@[]^_{}~ ", r)
	}
	return unicode.IsLetter(r)
}

func firstPathOK(r rune) bool {
	return r == '-' || r == '.' || '0' <= r && r <= '9' || 'a' <= r && r <= 'z'
}

func checkPath(path string, kind pathKind) error {
	if !utf8.ValidString(path) {
		return fmt.Errorf("invalid UTF-8")
	}
	if path == "" {
		return fmt.Errorf("empty string")
	}
	if path[0] == '-' && kind != filePath {
		return fmt.Errorf("leading dash")
	}
	if strings.Contains(path, "//") {
		return fmt.Errorf("double slash")
	}
	if path[len(path)-1] == '/' {
		return fmt.Errorf("trailing slash")
	}
	elemStart := 0
	for i, r := range path {
		if r == '/' {
			if err := checkElem(path[elemStart:i], kind); err != nil {
				return err
			}
			elemStart = i + 1
		}
	}
	return checkElem(path[elemStart:], kind)
}

func checkElem(elem string, kind pathKind) error {
	if elem == "" {
		return fmt.Errorf("empty path element")
	}
	if strings.Count(elem, ".") == len(elem) {
		return fmt.Errorf("invalid path element %q", elem)
	}
	if elem[0] == '.' && kind == modulePath {
		return fmt.Errorf("leading dot in path element")
	}
	if elem[len(elem)-1] == '.' {
		return fmt.Errorf("trailing dot in path element")
	}
	for _, r := range elem {
		ok := false
		switch kind {
		case modulePath:
			ok = modPathOK(r) && r < utf8.RuneSelf
		case importPath:
			ok = (modPathOK(r) || r == '+') && r < utf8.RuneSelf
		case filePath:
			ok = fileNameOK(r)
		}
		if !ok {
			return fmt.Errorf("invalid char %q", r)
		}
	}
	short := elem
	if i := strings.Index(short, "."); i >= 0 {
		short = short[:i]
	}
	for _, bad := range badWindowsNames {
		if strings.EqualFold(bad, short) {
			return fmt.Errorf("%q disallowed as path element component on Windows", short)
		}
	}
	if kind == filePath {
		return nil
	}
	if tilde := strings.LastIndexByte(short, '~'); tilde >= 0 && tilde < len(short)-1 {
		digits := true
		for _, r := range short[tilde+1:] {
			if r < '0' || r > '9' {
				digits = false
				break
			}
		}
		if digits {
			return fmt.Errorf("trailing tilde and digits in path element")
		}
	}
	return nil
}

func checkModulePath(path string) error {
	if err := checkPath(path, modulePath); err != nil {
		return err
	}
	i := strings.Index(path, "/")
	if i < 0 {
		i = len(path)
	}
	if i == 0 {
		return fmt.Errorf("leading slash")
	}
	if !strings.Contains(path[:i], ".") {
		return fmt.Errorf("missing dot in first path element")
	}
	if path[0] == '-' {
		return fmt.Errorf("leading dash in first path element")
	}
	for _, r := range path[:i] {
		if !firstPathOK(r) {
			return fmt.Errorf("invalid char %q in first path element", r)
		}
	}
	if _, _, ok := splitPathVersion(path); !ok {
		return fmt.Errorf("invalid version")
	}
	return nil
}

type goVersion struct {
	major, minor, patch, kind, pre string
}

func parseGoVersion(x string) goVersion {
	var v goVersion
	var ok bool
	v.major, x, ok = goCutInt(x)
	if !ok {
		return goVersion{}
	}
	if x == "" {
		v.minor, v.patch = "0", "0"
		return v
	}
	if x[0] != '.' {
		return goVersion{}
	}
	v.minor, x, ok = goCutInt(x[1:])
	if !ok {
		return goVersion{}
	}
	if x == "" {
		if goCmpInt(v.minor, "21") < 0 {
			v.patch = "0"
		}
		return v
	}
	if x[0] == '.' {
		v.patch, x, ok = goCutInt(x[1:])
		if !ok || x != "" {
			return goVersion{}
		}
		return v
	}
	i := 0
	for i < len(x) && (x[i] < '0' || '9' < x[i]) {
		if x[i] < 'a' || 'z' < x[i] {
			return goVersion{}
		}
		i++
	}
	if i == 0 {
		return goVersion{}
	}
	v.kind, x = x[:i], x[i:]
	if x == "" {
		return v
	}
	v.pre, x, ok = goCutInt(x)
	if !ok || x != "" {
		return goVersion{}
	}
	return v
}

func goCutInt(x string) (n, rest string, ok bool) {
	i := 0
	for i < len(x) && '0' <= x[i] && x[i] <= '9' {
		i++
	}
	if i == 0 || x[0] == '0' && i != 1 {
		return "", "", false
	}
	return x[:i], x[i:], true
}

func goCmpInt(x, y string) int {
	switch {
	case x == y:
		return 0
	case len(x) < len(y):
		return -1
	case len(x) > len(y):
		return 1
	case x < y:
		return -1
	}
	return 1
}

func goCompare(x, y string) int {
	vx, vy := parseGoVersion(x), parseGoVersion(y)
	for _, c := range []int{
		goCmpInt(vx.major, vy.major),
		goCmpInt(vx.minor, vy.minor),
		goCmpInt(vx.patch, vy.patch),
		strings.Compare(vx.kind, vy.kind),
		goCmpInt(vx.pre, vy.pre),
	} {
		if c != 0 {
			return c
		}
	}
	return 0
}
