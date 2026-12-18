// Package gomod reads a module's go.mod and vendor/modules.txt and finds the
// source directory of every module the go.mod requires, without running a
// go command.
package gomod

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// File is a parsed go.mod. Every directive keeps its order and duplicates.
type File struct {
	Module    string
	Go        string
	Toolchain string
	Godebug   []Godebug
	Require   []Require
	Replace   []Replace
	Exclude   []Exclude
	Retract   []Retract
	Tool      []string
	Ignore    []string
}

// Godebug is a godebug directive.
type Godebug struct{ Key, Value string }

// Require is a require directive.
type Require struct {
	Path, Version string
	Indirect      bool
}

// Replace is a replace directive. NewVersion is empty when NewPath is a
// directory. OldVersion is empty when the directive applies to every version.
type Replace struct {
	OldPath, OldVersion string
	NewPath, NewVersion string
}

// Exclude is an exclude directive.
type Exclude struct{ Path, Version string }

// Retract is a retract directive. A single version has Low equal to High.
type Retract struct{ Low, High string }

// Error is a go.mod parse error.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("go.mod:%d: %s", e.Line, e.Msg)
	}
	return "go.mod: " + e.Msg
}

type tokenKind int

const (
	tEOF tokenKind = -(iota + 1)
	tEOLComment
	tIdent
	tString
	tComment
)

func (k tokenKind) isEOL() bool { return k == tEOF || k == tEOLComment || k == '\n' }

type token struct {
	kind tokenKind
	text string
	line int
}

type lexer struct {
	data []byte
	pos  int
	line int
	tok  token
}

type stmt struct {
	line     int
	tokens   []string
	suffix   string
	hasBlock bool
	lines    []*stmt
}

type parser struct {
	lexer
	stmts []*stmt
}

func (p *parser) fail(line int, format string, args ...any) {
	panic(&Error{Line: line, Msg: fmt.Sprintf(format, args...)})
}

func (p *parser) peekRune() rune {
	if p.pos >= len(p.data) {
		return 0
	}
	r, _ := utf8.DecodeRune(p.data[p.pos:])
	return r
}

func (p *parser) peekPrefix(s string) bool { return bytes.HasPrefix(p.data[p.pos:], []byte(s)) }

func (p *parser) readRune() rune {
	r, size := utf8.DecodeRune(p.data[p.pos:])
	p.pos += size
	if r == '\n' {
		p.line++
	}
	return r
}

func (p *parser) lex() token {
	t := p.tok
	p.readToken()
	return t
}

func isIdent(c rune) bool {
	switch c {
	case ' ', '(', ')', '[', ']', '{', '}', ',':
		return false
	}
	return !unicode.IsSpace(c) && unicode.IsPrint(c)
}

func (p *parser) readToken() {
	for p.pos < len(p.data) {
		c := p.peekRune()
		if c == ' ' || c == '\t' || c == '\r' {
			p.readRune()
			continue
		}
		if p.peekPrefix("//") {
			start, line := p.pos, p.line
			i := bytes.LastIndex(p.data[:start], []byte("\n"))
			suffix := len(bytes.TrimSpace(p.data[i+1:start])) > 0
			p.readRune()
			p.readRune()
			for p.pos < len(p.data) && p.readRune() != '\n' {
			}
			text := string(p.data[start:p.pos])
			if strings.HasSuffix(text, "\r\n") {
				text = text[:len(text)-2]
			} else {
				text = strings.TrimSuffix(text, "\n")
			}
			kind := tComment
			if suffix {
				kind = tEOLComment
			}
			p.tok = token{kind: kind, text: text, line: line}
			return
		}
		if p.peekPrefix("/*") {
			p.fail(p.line, "mod files must use // comments (not /* */ comments)")
		}
		break
	}

	start, line := p.pos, p.line
	if p.pos >= len(p.data) {
		p.tok = token{kind: tEOF, line: line}
		return
	}
	switch c := p.peekRune(); c {
	case '\n', '(', ')', '[', ']', '{', '}', ',':
		p.readRune()
		p.tok = token{kind: tokenKind(c), text: string(p.data[start:p.pos]), line: line}
		return
	case '"', '`':
		p.readRune()
		for {
			if p.pos >= len(p.data) {
				p.fail(line, "unexpected EOF in string")
			}
			if p.peekRune() == '\n' {
				p.fail(p.line, "unexpected newline in string")
			}
			r := p.readRune()
			if r == c {
				break
			}
			if r == '\\' && c != '`' {
				if p.pos >= len(p.data) {
					p.fail(line, "unexpected EOF in string")
				}
				p.readRune()
			}
		}
		p.tok = token{kind: tString, text: string(p.data[start:p.pos]), line: line}
		return
	}
	if c := p.peekRune(); !isIdent(c) {
		p.fail(p.line, "unexpected input character %+q", c)
	}
	for isIdent(p.peekRune()) {
		if p.peekPrefix("//") {
			break
		}
		if p.peekPrefix("/*") {
			p.fail(p.line, "mod files must use // comments (not /* */ comments)")
		}
		p.readRune()
	}
	p.tok = token{kind: tIdent, text: string(p.data[start:p.pos]), line: line}
}

func (p *parser) parseFile() {
	for {
		switch p.tok.kind {
		case '\n', tComment:
			p.lex()
		case tEOF:
			return
		default:
			p.parseStmt()
		}
	}
}

func (p *parser) parseStmt() {
	tok := p.lex()
	s := &stmt{line: tok.line, tokens: []string{tok.text}}
	for {
		tok := p.lex()
		switch {
		case tok.kind.isEOL():
			if tok.kind == tEOLComment {
				s.suffix = tok.text
			}
			p.stmts = append(p.stmts, s)
			return
		case tok.kind == '(':
			if next := p.tok.kind; next.isEOL() {
				p.parseBlock(s)
				p.stmts = append(p.stmts, s)
				return
			} else if next == ')' {
				rparen := p.lex()
				if p.tok.kind.isEOL() {
					p.lex()
					s.hasBlock = true
					p.stmts = append(p.stmts, s)
					return
				}
				s.tokens = append(s.tokens, tok.text, rparen.text)
			} else {
				s.tokens = append(s.tokens, tok.text)
			}
		default:
			s.tokens = append(s.tokens, tok.text)
		}
	}
}

func (p *parser) parseBlock(s *stmt) {
	s.hasBlock = true
	for {
		switch p.tok.kind {
		case tEOLComment, '\n', tComment:
			p.lex()
		case tEOF:
			p.fail(s.line, "syntax error (unterminated block started at line %d)", s.line)
		case ')':
			p.lex()
			if !p.tok.kind.isEOL() {
				p.fail(p.tok.line, "syntax error (expected newline after closing paren)")
			}
			p.lex()
			return
		default:
			tok := p.lex()
			l := &stmt{line: tok.line, tokens: []string{tok.text}}
			for {
				tok := p.lex()
				if tok.kind.isEOL() {
					if tok.kind == tEOLComment {
						l.suffix = tok.text
					}
					break
				}
				l.tokens = append(l.tokens, tok.text)
			}
			s.lines = append(s.lines, l)
		}
	}
}

var (
	goVersionRE  = regexp.MustCompile(`^([1-9][0-9]*)\.(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*))?([a-z]+[0-9]+)?$`)
	toolchainRE  = regexp.MustCompile(`^default$|^go1($|\.)`)
	errNoVersion = errors.New("expected version")
)

type notStrictError struct{ error }

// IsPostParse reports whether Parse rejected the file under a rule beyond the
// go.mod grammar, such as a missing module directive or a non-canonical version.
func IsPostParse(err error) bool {
	var n notStrictError
	return errors.As(err, &n)
}

// Parse reads the go.mod of a main module. It rejects a version that is not
// canonical. Comments are dropped, except "// indirect".
func Parse(data []byte) (f *File, err error) {
	if !utf8.Valid(data) {
		return nil, notStrictError{&Error{Msg: "invalid UTF-8"}}
	}
	p := &parser{lexer: lexer{data: data, line: 1}}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			f, err = nil, e
		}
	}()
	p.readToken()
	p.parseFile()

	f = &File{}
	hasModule := false
	var retracts []*stmt
	for _, s := range p.stmts {
		if s.hasBlock {
			if len(s.tokens) > 1 {
				return nil, &Error{Line: s.line, Msg: "unknown block type: " + strings.Join(s.tokens, " ")}
			}
			switch s.tokens[0] {
			case "module", "godebug", "require", "exclude", "replace", "retract", "tool", "ignore":
			default:
				return nil, &Error{Line: s.line, Msg: "unknown block type: " + strings.Join(s.tokens, " ")}
			}
			for _, l := range s.lines {
				if err := f.add(l, s.tokens[0], l.tokens, &hasModule, &retracts); err != nil {
					return nil, err
				}
			}
			continue
		}
		if err := f.add(s, s.tokens[0], s.tokens[1:], &hasModule, &retracts); err != nil {
			return nil, err
		}
	}

	if len(retracts) > 0 {
		if f.Module == "" {
			return nil, notStrictError{&Error{Line: retracts[0].line, Msg: "no module directive found, so retract cannot be used"}}
		}
		_, pathMajor, ok := splitPathVersion(f.Module)
		for i, r := range f.Retract {
			for _, v := range []string{r.Low, r.High} {
				if !ok {
					return nil, notStrictError{&Error{Line: retracts[i].line, Msg: fmt.Sprintf("retract %s: malformed module path %q", v, f.Module)}}
				}
				if hasGopkgin(f.Module, v) || canonicalVersion(v) != v {
					return nil, notStrictError{&Error{Line: retracts[i].line, Msg: fmt.Sprintf("retract %s: must be of the form v1.2.3", v)}}
				}
				if err := checkPathMajor(v, pathMajor); err != nil {
					return nil, notStrictError{&Error{Line: retracts[i].line, Msg: "retract " + err.Error()}}
				}
			}
		}
	}
	if !hasModule {
		return nil, notStrictError{&Error{Msg: "missing module declaration"}}
	}
	if err := checkPath(f.Module, importPath); err != nil {
		return nil, notStrictError{&Error{Msg: fmt.Sprintf("invalid module path %q: %v", f.Module, err)}}
	}
	if f.Module == "go" || f.Module == "toolchain" {
		return nil, notStrictError{&Error{Msg: fmt.Sprintf("invalid module path: %q", f.Module)}}
	}
	seen := map[[2]string]Replace{}
	for _, r := range f.Replace {
		k := [2]string{r.OldPath, r.OldVersion}
		if prev, dup := seen[k]; dup && prev != r {
			return nil, notStrictError{&Error{Msg: fmt.Sprintf("conflicting replacements for %s", describe(r.OldPath, r.OldVersion))}}
		}
		seen[k] = r
	}
	return f, nil
}

func hasGopkgin(path, version string) bool {
	return strings.HasPrefix(path, "gopkg.in/") && strings.Contains(version, "-gopkgin-")
}

func describe(path, version string) string {
	if version == "" {
		return path
	}
	return path + "@" + version
}

func unquote(s string) (string, error) {
	if strings.HasPrefix(s, `"`) {
		return strconv.Unquote(s)
	}
	if strings.ContainsAny(s, "\"'`") {
		return "", errors.New("unquoted string cannot contain quote")
	}
	return s, nil
}

func parseVersion(s string) (string, error) {
	t, err := unquote(s)
	if err != nil {
		return "", fmt.Errorf("invalid version %q: %v", s, err)
	}
	cv := canonicalVersion(t)
	if cv == "" {
		return "", fmt.Errorf("invalid version %q: must be of the form v1.2.3", t)
	}
	if cv != t {
		return "", notStrictError{fmt.Errorf("version %q is not canonical, the go command resolves it with a query", t)}
	}
	return t, nil
}

func isDirectoryPath(ns string) bool {
	return ns == "." || strings.HasPrefix(ns, "./") || strings.HasPrefix(ns, `.\`) ||
		ns == ".." || strings.HasPrefix(ns, "../") || strings.HasPrefix(ns, `..\`) ||
		strings.HasPrefix(ns, "/") || strings.HasPrefix(ns, `\`) ||
		len(ns) >= 2 && ('A' <= ns[0] && ns[0] <= 'Z' || 'a' <= ns[0] && ns[0] <= 'z') && ns[1] == ':'
}

func (f *File) add(s *stmt, verb string, args []string, hasModule *bool, retracts *[]*stmt) error {
	errf := func(format string, a ...any) error {
		return &Error{Line: s.line, Msg: fmt.Sprintf(format, a...)}
	}
	verr := func(err error) error {
		if IsPostParse(err) {
			return notStrictError{&Error{Line: s.line, Msg: err.Error()}}
		}
		return errf("%v", err)
	}
	switch verb {
	default:
		return errf("unknown directive: %s", verb)

	case "go":
		if f.Go != "" {
			return errf("repeated go statement")
		}
		if len(args) != 1 {
			return errf("go directive expects exactly one argument")
		}
		if !goVersionRE.MatchString(args[0]) {
			return errf("invalid go version '%s': must match format 1.23.0", args[0])
		}
		f.Go = args[0]

	case "toolchain":
		if f.Toolchain != "" {
			return errf("repeated toolchain statement")
		}
		if len(args) != 1 {
			return errf("toolchain directive expects exactly one argument")
		}
		if !toolchainRE.MatchString(args[0]) {
			return errf("invalid toolchain version '%s': must match format go1.23.0 or default", args[0])
		}
		f.Toolchain = args[0]

	case "module":
		if *hasModule {
			return errf("repeated module statement")
		}
		*hasModule = true
		if len(args) != 1 {
			return errf("usage: module module/path")
		}
		path, err := unquote(args[0])
		if err != nil {
			return errf("invalid quoted string: %v", err)
		}
		f.Module = path

	case "godebug":
		if len(args) != 1 || strings.ContainsAny(args[0], "\"`',") {
			return errf("usage: godebug key=value")
		}
		key, value, ok := strings.Cut(args[0], "=")
		if !ok {
			return errf("usage: godebug key=value")
		}
		if key == "" {
			return notStrictError{errf("godebug has an empty key")}
		}
		f.Godebug = append(f.Godebug, Godebug{key, value})

	case "require", "exclude":
		if len(args) != 2 {
			return errf("usage: %s module/path v1.2.3", verb)
		}
		path, err := unquote(args[0])
		if err != nil {
			return errf("invalid quoted string: %v", err)
		}
		v, err := parseVersion(args[1])
		if err != nil {
			return verr(err)
		}
		_, pathMajor, ok := splitPathVersion(path)
		if !ok {
			return errf("invalid module path")
		}
		if err := checkPathMajor(v, pathMajor); err != nil {
			return errf("%s %s: %v", verb, path, err)
		}
		if path == "" {
			return notStrictError{errf("%s has an empty module path", verb)}
		}
		if hasGopkgin(path, v) {
			return notStrictError{errf("%s %s: version %s uses the gopkgin form", verb, path, v)}
		}
		if verb == "require" {
			f.Require = append(f.Require, Require{path, v, isIndirect(s.suffix)})
		} else {
			f.Exclude = append(f.Exclude, Exclude{path, v})
		}

	case "replace":
		r, err := parseReplace(args)
		if err != nil {
			return verr(err)
		}
		if r.OldPath == "" {
			return notStrictError{errf("replace has an empty module path")}
		}
		if hasGopkgin(r.OldPath, r.OldVersion) || hasGopkgin(r.NewPath, r.NewVersion) {
			return notStrictError{errf("replace %s: version uses the gopkgin form", r.OldPath)}
		}
		f.Replace = append(f.Replace, r)

	case "retract":
		if len(args) == 0 || args[0] == "(" {
			return errf("expected '[' or version")
		}
		var low, high string
		if args[0] != "[" {
			v, err := unquote(args[0])
			if err != nil {
				return errf("invalid version %q: %v", args[0], err)
			}
			low, high = v, v
			args = args[1:]
		} else {
			toks := args[1:]
			var vs [2]string
			for i := range vs {
				if len(toks) == 0 {
					return errf("expected version in retract interval")
				}
				v, err := unquote(toks[0])
				if err != nil {
					return errf("invalid version %q: %v", toks[0], err)
				}
				vs[i] = v
				toks = toks[1:]
				if i == 0 {
					if len(toks) == 0 || toks[0] != "," {
						return errf("expected ',' after version")
					}
					toks = toks[1:]
				}
			}
			if len(toks) == 0 || toks[0] != "]" {
				return errf("expected ']' after version")
			}
			args = toks[1:]
			low, high = vs[0], vs[1]
		}
		if len(args) > 0 {
			return errf("unexpected token after version: %q", args[0])
		}
		f.Retract = append(f.Retract, Retract{low, high})
		*retracts = append(*retracts, s)

	case "tool", "ignore":
		if len(args) != 1 {
			return errf("%s directive expects exactly one argument", verb)
		}
		path, err := unquote(args[0])
		if err != nil {
			return errf("invalid quoted string: %v", err)
		}
		if verb == "tool" {
			f.Tool = append(f.Tool, path)
		} else {
			f.Ignore = append(f.Ignore, path)
		}
	}
	return nil
}

func isIndirect(suffix string) bool {
	if suffix == "" {
		return false
	}
	f := strings.Fields(strings.TrimPrefix(suffix, "//"))
	return len(f) == 1 && f[0] == "indirect" || len(f) > 1 && f[0] == "indirect;"
}

func parseReplace(args []string) (Replace, error) {
	usage := errors.New("usage: replace module/path [v1.2.3] => other/module v1.4 or replace module/path [v1.2.3] => ../local/directory")
	arrow := 2
	if len(args) >= 2 && args[1] == "=>" {
		arrow = 1
	}
	if len(args) < arrow+2 || len(args) > arrow+3 || args[arrow] != "=>" {
		return Replace{}, usage
	}
	old, err := unquote(args[0])
	if err != nil {
		return Replace{}, fmt.Errorf("invalid quoted string: %v", err)
	}
	_, pathMajor, ok := splitPathVersion(old)
	if !ok {
		return Replace{}, fmt.Errorf("replace %s: invalid module path", old)
	}
	var r Replace
	r.OldPath = old
	if arrow == 2 {
		v, err := parseVersion(args[1])
		if err != nil {
			return Replace{}, err
		}
		if err := checkPathMajor(v, pathMajor); err != nil {
			return Replace{}, fmt.Errorf("replace %s: %v", old, err)
		}
		r.OldVersion = v
	}
	ns, err := unquote(args[arrow+1])
	if err != nil {
		return Replace{}, fmt.Errorf("invalid quoted string: %v", err)
	}
	r.NewPath = ns
	if len(args) == arrow+2 {
		if !isDirectoryPath(ns) {
			if strings.Contains(ns, "@") {
				return Replace{}, errors.New("replacement module must match format 'path version', not 'path@version'")
			}
			return Replace{}, errors.New("replacement module without version must be directory path (rooted or starting with . or ..)")
		}
		if strings.Contains(ns, `\`) {
			return Replace{}, errors.New("replacement directory appears to be Windows path (on a non-windows system)")
		}
	}
	if len(args) == arrow+3 {
		nv, err := parseVersion(args[arrow+2])
		if err != nil {
			return Replace{}, err
		}
		if isDirectoryPath(ns) {
			return Replace{}, fmt.Errorf("replacement module directory path %q cannot have version", ns)
		}
		_, newMajor, ok := splitPathVersion(ns)
		if !ok {
			return Replace{}, notStrictError{fmt.Errorf("replace %s: malformed module path %q", old, ns)}
		}
		if err := checkPathMajor(nv, newMajor); err != nil {
			return Replace{}, notStrictError{fmt.Errorf("replace %s: %v", old, err)}
		}
		r.NewVersion = nv
	}
	return r, nil
}
