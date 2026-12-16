// Package httpweave edits the files of net/http that the go command hands
// the compiler, so a ServeMux declares and counts its routes.
package httpweave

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

// Seam is the name of the function the woven package pushes with
// //go:linkname. It returns a pointer to the data the runtime reads.
const Seam = "otherlodeSeamAddr"

//go:embed golden
var golden embed.FS

//go:embed seam/types.go seam/table.go glue.go.txt race.go.txt stamp.go.txt
var sources embed.FS

// SeamSource returns a file of the data and table code that every woven
// framework package holds, as it is written in package seam.
func SeamSource(file string) ([]byte, error) { return sources.ReadFile("seam/" + file) }

// Input is one compile of net/http.
type Input struct {
	// Args are the compiler's arguments, and Files the indexes of its
	// .go arguments.
	Args  []string
	Files []int
	// Line is the Go release line, such as "go1.26".
	Line string
	Race bool
	// Imports reports whether the compile's import configuration lists a package.
	Imports func(path string) bool
	// Dir holds the files the weave writes.
	Dir string
}

// Result is the compile's arguments after the weave. Reason says why
// net/http was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

type edit struct {
	decl, anchor string
	at, del      int
	text         string
}

var needed = map[string][]string{
	"server.go":  {"ServeHTTP", "registerErr", "findHandler", "Handler", "register", "Handle", "HandleFunc", "func Handle", "func HandleFunc"},
	"pattern.go": {"type pattern"},
	"csrf.go":    {"CrossOriginProtection.AddInsecureBypassPattern"},
}

var addedImports = []string{"reflect", "runtime", "strings", "sync"}

func edits(race bool) []edit {
	hit := "otherlodeHits[r.pat.otherlodeSlot]++"
	if race {
		hit = "otherlodeHit(r.pat.otherlodeSlot)"
	}
	serve := "\t\th, r.Pattern, r.pat, r.matches = mux.findHandler(r)"
	handler := "\th, p, _, _ := mux.findHandler(r)"
	return []edit{
		{"type pattern", "\tloc      string", 1, 0, "otherlodeSlot int32; "},
		{"registerErr", "\tmux.tree.addPattern(pat, handler)\n", 1, 0, "otherlodeRegister(pat, handler); "},
		{"ServeHTTP", serve + "\n", len(serve), 0, "; if r.pat != nil { " + hit + " }"},
		{"Handler", handler + "\n", len("\th, p, "), 1, "otherlodep"},
		{"Handler", handler + "\n", len(handler), 0, "; if otherlodep != nil { " + strings.ReplaceAll(hit, "r.pat", "otherlodep") + " }"},
	}
}

// Weave returns the compile's arguments with the edits and the added files
// of a woven net/http, or with a stamp file alone when a stored body does
// not match what the compiler received.
func Weave(in Input) (Result, error) {
	reason, edited, err := plan(in)
	if err != nil {
		return Result{}, err
	}
	if reason != "" {
		return stamp(in, reason)
	}
	out := slices.Clone(in.Args)
	for i, p := range edited {
		out[i] = p
	}
	added, err := addedFiles(in)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(out, added...)}, nil
}

func plan(in Input) (reason string, edited map[int]string, err error) {
	if _, err := golden.ReadDir("golden/" + in.Line); err != nil {
		return "otherlode-go has read no net/http source for " + in.Line, nil, nil
	}
	for _, p := range addedImports {
		if !in.Imports(p) {
			return "net/http does not import " + p + " in this build", nil, nil
		}
	}
	byFile := map[string][]edit{}
	for _, e := range edits(in.Race) {
		f := "server.go"
		if e.decl == "type pattern" {
			f = "pattern.go"
		}
		byFile[f] = append(byFile[f], e)
	}
	edited = map[int]string{}
	seen := 0
	for _, i := range in.Files {
		name := in.Args[i]
		base := filepath.Base(name)
		if needed[base] == nil || filepath.Base(filepath.Dir(name)) != "http" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			return "", nil, err
		}
		decls, perr := declarations(name, src)
		if perr != nil {
			return "net/http " + base + " does not parse: " + perr.Error(), nil, nil
		}
		for _, n := range needed[base] {
			want, err := golden.ReadFile("golden/" + in.Line + "/" + n + ".txt")
			r, ok := decls[n]
			if err != nil || !ok || !bytes.Equal(src[r[0]:r[1]], want) {
				return fmt.Sprintf("the body of %s in net/http %s does not match the one otherlode-go read for %s", describe(n), base, in.Line), nil, nil
			}
		}
		seen++
		if len(byFile[base]) == 0 {
			continue
		}
		out, why := splice(name, src, decls, byFile[base])
		if why != "" {
			return why, nil, nil
		}
		p := filepath.Join(in.Dir, "otherlode_http_"+base)
		if err := os.WriteFile(p, out, 0o644); err != nil {
			return "", nil, err
		}
		edited[i] = p
	}
	if seen != len(needed) {
		return "net/http server.go, pattern.go and csrf.go are not among the files the compiler received", nil, nil
	}
	return "", edited, nil
}

func describe(decl string) string {
	switch {
	case strings.HasPrefix(decl, "type "), strings.HasPrefix(decl, "func "):
		return decl
	case strings.Contains(decl, "."):
		return "(*" + decl[:strings.IndexByte(decl, '.')] + ")" + decl[strings.IndexByte(decl, '.'):]
	}
	return "(*ServeMux)." + decl
}

type insertion struct {
	off, del int
	text     string
}

func splice(name string, src []byte, decls map[string][2]int, es []edit) ([]byte, string) {
	var ins []insertion
	for _, e := range es {
		r := decls[e.decl]
		body := string(src[r[0]:r[1]])
		if strings.Count(body, e.anchor) != 1 {
			return nil, "net/http " + e.decl + " has no single place for the edit"
		}
		ins = append(ins, insertion{r[0] + strings.Index(body, e.anchor) + e.at, e.del, e.text})
	}
	slices.SortFunc(ins, func(a, b insertion) int { return a.off - b.off })
	var b bytes.Buffer
	fmt.Fprintf(&b, "//line %s:1\n", name)
	last := 0
	for _, e := range ins {
		b.Write(src[last:e.off])
		b.WriteString(e.text)
		last = e.off + e.del
	}
	b.Write(src[last:])
	return b.Bytes(), ""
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
			span := [2]int{off(d.Pos()), off(d.End())}
			if d.Recv == nil {
				out["func "+d.Name.Name] = span
			} else if len(d.Recv.List) == 1 {
				if st, ok := d.Recv.List[0].Type.(*ast.StarExpr); ok {
					if id, ok := st.X.(*ast.Ident); ok {
						if id.Name == "ServeMux" {
							out[d.Name.Name] = span
						} else {
							out[id.Name+"."+d.Name.Name] = span
						}
					}
				}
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

func asHTTP(file string) ([]byte, error) {
	b, err := sources.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return bytes.Replace(b, []byte("package seam\n"), []byte("package http\n"), 1), nil
}

func write(dir, name string, src []byte) (string, error) {
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, src, 0o644)
}

func addedFiles(in Input) ([]string, error) {
	var out []string
	for _, f := range []struct{ from, to string }{
		{"seam/types.go", "otherlode_http_types.go"},
		{"seam/table.go", "otherlode_http_table.go"},
	} {
		b, err := asHTTP(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	files := []struct{ from, to string }{{"glue.go.txt", "otherlode_http_glue.go"}}
	if in.Race {
		files = append(files, struct{ from, to string }{"race.go.txt", "otherlode_http_race.go"})
	}
	for _, f := range files {
		b, err := sources.ReadFile(f.from)
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func stamp(in Input, reason string) (Result, error) {
	types, err := asHTTP("seam/types.go")
	if err != nil {
		return Result{}, err
	}
	tp, err := write(in.Dir, "otherlode_http_types.go", types)
	if err != nil {
		return Result{}, err
	}
	b, err := sources.ReadFile("stamp.go.txt")
	if err != nil {
		return Result{}, err
	}
	b = bytes.Replace(b, []byte("{{reason}}"), []byte(strconv.Quote(reason)), 1)
	sp, err := write(in.Dir, "otherlode_http_stamp.go", b)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), tp, sp), Reason: reason}, nil
}
