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
// package was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

// Weave returns the compile's arguments with the added file, or unchanged
// when a stored body does not match what the compiler received.
func Weave(in Input) (Result, error) {
	var src []byte
	for _, i := range in.Files {
		if filepath.Base(in.Args[i]) != "hooks.go" {
			continue
		}
		b, err := os.ReadFile(in.Args[i])
		if err != nil {
			return Result{}, err
		}
		src = b
	}
	if src == nil {
		return Result{Args: in.Args, Reason: Path + " hooks.go is not among the files the compiler received"}, nil
	}
	if reason := check("hooks.go", src, in.Line); reason != "" {
		return Result{Args: in.Args, Reason: reason}, nil
	}
	p := filepath.Join(in.Dir, "otherlode_exithook_add.go")
	if err := os.WriteFile(p, []byte(added), 0o644); err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), p)}, nil
}

// Match reports why the package in dir would be left unwoven, or "" when
// Weave would add its file.
func Match(dir, line string) string {
	src, err := os.ReadFile(filepath.Join(dir, "hooks.go"))
	if err != nil {
		return Path + " hooks.go cannot be read: " + err.Error()
	}
	return check("hooks.go", src, line)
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
