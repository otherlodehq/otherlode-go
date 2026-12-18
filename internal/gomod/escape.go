package gomod

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// EscapePath returns the module cache spelling of a module path: each
// upper-case letter becomes '!' and its lower-case letter. It rejects a
// malformed module path, including one with a '!'.
func EscapePath(path string) (string, error) {
	if err := checkModulePath(path); err != nil {
		return "", fmt.Errorf("malformed module path %q: %v", path, err)
	}
	return escapeString(path)
}

// EscapeVersion returns the module cache spelling of a version. It rejects a
// version that is not a valid file name element, or that holds a '!'.
func EscapeVersion(v string) (string, error) {
	if err := checkElem(v, filePath); err != nil || strings.Contains(v, "!") {
		return "", fmt.Errorf("disallowed version string %q", v)
	}
	return escapeString(v)
}

func escapeString(s string) (string, error) {
	haveUpper := false
	for _, r := range s {
		if r == '!' || r >= utf8.RuneSelf {
			return "", fmt.Errorf("cannot escape %q", s)
		}
		if 'A' <= r && r <= 'Z' {
			haveUpper = true
		}
	}
	if !haveUpper {
		return s, nil
	}
	var b strings.Builder
	for _, r := range s {
		if 'A' <= r && r <= 'Z' {
			b.WriteByte('!')
			b.WriteByte(byte(r + 'a' - 'A'))
		} else {
			b.WriteByte(byte(r))
		}
	}
	return b.String(), nil
}
