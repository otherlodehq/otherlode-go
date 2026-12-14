package main

import (
	"os"
	"path/filepath"
	"strings"
)

// expandArgs reads the go command's response file, if the tool was given one.
func expandArgs(raw []string) ([]string, bool, error) {
	if len(raw) != 1 || !strings.HasPrefix(raw[0], "@") {
		return raw, false, nil
	}
	b, err := os.ReadFile(raw[0][1:])
	if err != nil {
		return nil, false, err
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		out = append(out, decodeArg(line))
	}
	return out, true, nil
}

func decodeArg(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			if s[i] == 'n' {
				b.WriteByte('\n')
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func encodeArg(s string) string {
	return strings.NewReplacer("\\", "\\\\", "\n", "\\n").Replace(s)
}

// writeArgs returns args as given, or in a new response file when the go
// command passed them in one.
func writeArgs(dir string, args []string, resp bool) ([]string, error) {
	if !resp {
		return args, nil
	}
	var b strings.Builder
	for _, a := range args {
		b.WriteString(encodeArg(a) + "\n")
	}
	p := filepath.Join(dir, "args.rsp")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		return nil, err
	}
	return []string{"@" + p}, nil
}

type compileCfg struct {
	pkg       string
	importcfg string
	lang      string
	out       string
	std       bool
	race      bool
	symabis   bool
	cover     bool
	trimpath  bool
	files     []int
}

func parseCompile(args []string) compileCfg {
	var c compileCfg
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch {
		case a == "-p":
			c.pkg = next()
		case a == "-importcfg":
			c.importcfg = next()
		case a == "-lang":
			c.lang = next()
		case strings.HasPrefix(a, "-lang="):
			c.lang = strings.TrimPrefix(a, "-lang=")
		case a == "-o":
			c.out = next()
		case a == "-trimpath":
			c.trimpath = rewritesToImportPaths(next())
		case a == "-std":
			c.std = true
		case a == "-race":
			c.race = true
		case a == "-symabis":
			c.symabis = true
			next()
		case strings.HasPrefix(a, "-symabis="):
			c.symabis = true
		case a == "-coveragecfg" || strings.HasPrefix(a, "-coveragecfg="):
			c.cover = true
		case !strings.HasPrefix(a, "-") && strings.HasSuffix(a, ".go"):
			c.files = append(c.files, i)
		}
	}
	return c
}

func argValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(a, flag+"=") {
			return strings.TrimPrefix(a, flag+"=")
		}
	}
	return ""
}

func rewritesToImportPaths(value string) bool {
	for _, entry := range strings.Split(value, ";") {
		if _, to, ok := strings.Cut(entry, "=>"); ok && to != "" && !filepath.IsAbs(to) {
			return true
		}
	}
	return false
}
