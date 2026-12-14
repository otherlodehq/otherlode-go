// Package exitweave adds one file to the internal/runtime/exithook package
// that the go command hands the compiler, so the runtime can add an exit
// hook. It edits no existing file.
package exitweave

import (
	"bytes"
	"embed"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Path is the package the weave adds its file to.
const Path = "internal/runtime/exithook"

// Seam is the name of the function the woven package pushes with
// //go:linkname. It adds a hook that runs on every exit.
const Seam = "otherlodeExitAdd"

//go:embed golden
var golden embed.FS

const added = `package exithook

import _ "unsafe"

//go:linkname otherlodeExitAdd
func otherlodeExitAdd(f func()) { Add(Hook{F: f, RunOnFailure: true}) }
`

const stamp = `package exithook

import _ "unsafe"

var otherlodeExitNote = %s

//go:linkname otherlodeExitAdd
func otherlodeExitAdd(f func()) {}
`

// NoteOpen and NoteClose enclose the reason a package was left unwoven in
// the stamp file's string, which the compiled package's archive holds.
const (
	NoteOpen  = "otherlode-exit-v1{"
	NoteClose = "}"
)

var read = []string{"type Hook", "func Add", "func Run"}

// Input is one compile of the package.
type Input struct {
	// Args are the compiler's arguments, and Files the indexes of its
	// .go arguments.
	Args  []string
	Files []int
	// Line is the Go release line, such as "go1.26".
	Line string
	// Dir holds the file the weave writes.
	Dir string
}

// Result is the compile's arguments after the weave. Reason says why the
// seam adds no hook, and is empty when it adds one.
type Result struct {
	Args   []string
	Reason string
}

// Weave returns the compile's arguments with one added file that defines the
// seam. The seam adds the hook when the stored bodies match what the
// compiler received. Otherwise it adds nothing, and the file holds the
// reason, which Note reads back from the archive.
func Weave(in Input) (Result, error) {
	reason, err := plan(in)
	if err != nil {
		return Result{}, err
	}
	reason = strings.ReplaceAll(reason, NoteClose, ")")
	src := added
	if reason != "" {
		note := NoteOpen + reason + NoteClose
		src = fmt.Sprintf(stamp, strconv.Quote(note))
	}
	p := filepath.Join(in.Dir, "otherlode_exithook_add.go")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), p), Reason: reason}, nil
}

func plan(in Input) (string, error) {
	for _, i := range in.Files {
		if filepath.Base(in.Args[i]) != "hooks.go" {
			continue
		}
		src, err := os.ReadFile(in.Args[i])
		if err != nil {
			return "", err
		}
		return check("hooks.go", src, in.Line), nil
	}
	return Path + " hooks.go is not among the files the compiler received", nil
}

// Note returns the reason a compiled package's archive says it was left
// unwoven, or "" when it says nothing.
func Note(archive []byte) string {
	i := bytes.Index(archive, []byte(NoteOpen))
	if i < 0 {
		return ""
	}
	rest := archive[i+len(NoteOpen):]
	j := bytes.Index(rest, []byte(NoteClose))
	if j < 0 {
		return ""
	}
	return string(rest[:j])
}

func check(name string, src []byte, line string) string {
	if _, err := golden.ReadDir("golden/" + line); err != nil {
		return "otherlode-go has read no " + Path + " source for " + line
	}
	decls, err := declarations(name, src)
	if err != nil {
		return Path + " " + name + " does not parse: " + err.Error()
	}
	for _, d := range read {
		want, err := golden.ReadFile("golden/" + line + "/" + d + ".txt")
		r, ok := decls[d]
		if err != nil || !ok || !bytes.Equal(src[r[0]:r[1]], want) {
			return fmt.Sprintf("the body of %s in %s %s does not match the one otherlode-go read for %s", d, Path, name, line)
		}
	}
	return ""
}

func declarations(name string, src []byte) (map[string][2]int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	off := func(p token.Pos) int { return fset.Position(p).Offset }
	out := map[string][2]int{}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				out["func "+d.Name.Name] = [2]int{off(d.Pos()), off(d.End())}
			}
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, s := range d.Specs {
					ts := s.(*ast.TypeSpec)
					out["type "+ts.Name.Name] = [2]int{off(ts.Pos()), off(ts.End())}
				}
			}
		}
	}
	return out, nil
}
