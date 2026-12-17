// Package grpcweave edits the files of grpc-go that the go command hands
// the compiler, so a gRPC server declares and counts its methods.
package grpcweave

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

	"go.otherlode.dev/go/internal/fwweave"
	"go.otherlode.dev/go/internal/httpweave"
)

// Path is the import path of the package this weave edits.
const Path = "google.golang.org/grpc"

const readReleases = "grpc-go v1.63.0 to v1.86.0"

//go:embed golden
var golden embed.FS

//go:embed glue.go.txt race.go.txt stamp.go.txt slots_methods.go.txt slots_unary.go.txt
var sources embed.FS

// Input is one compile of grpc-go's root package.
type Input struct {
	// Args are the compiler's arguments, and Files the indexes of its
	// .go arguments.
	Args  []string
	Files []int
	Race  bool
	// Imports reports whether the compile's import configuration lists a package.
	Imports func(path string) bool
	// Dir holds the files the weave writes.
	Dir string
}

// Result is the compile's arguments after the weave. Reason says why
// grpc-go was left unwoven, and is empty when it was woven.
type Result struct {
	Args   []string
	Reason string
}

var addedImports = []string{"reflect", "runtime", "strings", "sync"}

var read = []string{
	"type serviceInfo", "type ServiceDesc", "type MethodDesc", "type StreamDesc",
	"Server.register", "Server.RegisterService", "Server.handleStream",
}

var dispatch = []string{"register", "processUnaryRPC", "processStreamingRPC", "processRPC"}

var watched = []string{"methods", "streams"}

type edit struct {
	decl, anchor string
	text         string
	tail         string
}

func edits(race, unary bool) []edit {
	hit := func(index string) string {
		if race {
			return "otherlodeHit(" + index + ")"
		}
		return "otherlodeHits[" + index + "]++"
	}
	store := edit{"Server.register", "\t}\n\ts.services[sd.ServiceName] = info\n", "; otherlodeRegister(info, sd, ss)", "\ts.services[sd.ServiceName] = info\n"}
	if unary {
		return []edit{
			{"type serviceInfo", "\tmdata       any\n", "; otherlodeSB, otherlodeSN, otherlodeUB uintptr; otherlodeSS, otherlodeUS []int32; otherlodeUD []StreamDesc", ""},
			{"Server.register", "mdata:       sd.Metadata,\n", " otherlodeUD: make([]StreamDesc, len(sd.Methods)),", ""},
			{"Server.register", "\t\t\tClientStreams: false,\n\t\t}\n", "; info.otherlodeUD[i] = *info.streams[d.MethodName]; info.streams[d.MethodName] = &info.otherlodeUD[i]", ""},
			store,
			{"Server.handleStream", "if sd, ok := srv.streams[method]; ok {\n", " if otherlodeO := uintptr(otherlodePtr(sd)) - srv.otherlodeSB; otherlodeO < srv.otherlodeSN { " +
				hit("srv.otherlodeSS[otherlodeO/otherlodeSSize]") + " } else { " + hit("srv.otherlodeUS[(uintptr(otherlodePtr(sd))-srv.otherlodeUB)/otherlodeSSize]") + " }", ""},
		}
	}
	return []edit{
		{"type serviceInfo", "\tmdata       any\n", "; otherlodeMB, otherlodeSB uintptr; otherlodeMS, otherlodeSS []int32", ""},
		store,
		{"Server.handleStream", "if md, ok := srv.methods[method]; ok {\n", " " + hit("srv.otherlodeMS[(uintptr(otherlodePtr(md))-srv.otherlodeMB)/otherlodeMSize]"), ""},
		{"Server.handleStream", "if sd, ok := srv.streams[method]; ok {\n", " " + hit("srv.otherlodeSS[(uintptr(otherlodePtr(sd))-srv.otherlodeSB)/otherlodeSSize]"), ""},
	}
}

// Weave returns the compile's arguments with the edits and the added files
// of a woven grpc-go, or with a stamp file alone and the reason when
// grpc-go cannot be woven.
func Weave(in Input) (Result, error) {
	reason, _, unary, edited, err := plan(in)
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
	added, err := addedFiles(in, unary)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(out, added...)}, nil
}

type located struct {
	file int
	span [2]int
}

func plan(in Input) (reason, set string, unary bool, edited map[int]string, err error) {
	for _, i := range in.Files {
		if strings.HasSuffix(in.Args[i], ".cover.go") {
			return "grpc-go was compiled in a cover build, which rewrites its files", "", false, nil, nil
		}
	}
	for _, p := range addedImports {
		if !in.Imports(p) {
			return "grpc-go does not import " + p + " in this build", "", false, nil, nil
		}
	}
	srcs := make([][]byte, len(in.Files))
	decls := map[string]located{}
	twice := map[string]bool{}
	for n, i := range in.Files {
		name := in.Args[i]
		if srcs[n], err = os.ReadFile(name); err != nil {
			return "", "", false, nil, err
		}
		ds, perr := fwweave.Declarations(name, srcs[n])
		if perr != nil {
			return "grpc-go " + filepath.Base(name) + " does not parse: " + perr.Error(), "", false, nil, nil
		}
		for k, span := range ds {
			if _, dup := decls[k]; dup {
				twice[k] = true
			}
			decls[k] = located{n, span}
		}
	}
	for _, k := range read {
		if twice[k] {
			return "grpc-go declares " + k + " twice", "", false, nil, nil
		}
	}
	set, reason = matchSet(srcs, decls)
	if reason != "" {
		return reason, "", false, nil, nil
	}
	ins, reason := placeEdits(in.Race, srcs, decls)
	if reason != "" {
		return reason, "", false, nil, nil
	}
	if _, _, reason := analyze(in, srcs, set); reason != "" {
		return reason, "", false, nil, nil
	}
	edited = map[int]string{}
	for n, list := range ins {
		i := in.Files[n]
		out, err := fwweave.Splice(in.Args[i], srcs[n], list)
		if err != nil {
			return "", "", false, nil, err
		}
		p := filepath.Join(in.Dir, "otherlode_grpc_"+strconv.Itoa(n)+"_"+filepath.Base(in.Args[i]))
		if err := os.WriteFile(p, out, 0o644); err != nil {
			return "", "", false, nil, err
		}
		edited[i] = p
	}
	return "", set, unaryInStreams(srcs, decls), edited, nil
}

func unaryInStreams(srcs [][]byte, decls map[string]located) bool {
	l := decls["type serviceInfo"]
	return !bytes.Contains(srcs[l.file][l.span[0]:l.span[1]], []byte("*MethodDesc"))
}

func placeEdits(race bool, srcs [][]byte, decls map[string]located) (ins map[int][]fwweave.Insertion, reason string) {
	ins = map[int][]fwweave.Insertion{}
	for _, e := range edits(race, unaryInStreams(srcs, decls)) {
		l, ok := decls[e.decl]
		if !ok {
			return nil, "grpc-go has no " + e.decl
		}
		body := string(srcs[l.file][l.span[0]:l.span[1]])
		if strings.Count(body, e.anchor) != 1 {
			return nil, "grpc-go " + e.decl + " has no single place for the edit"
		}
		off := l.span[0] + strings.Index(body, e.anchor) + len(e.anchor) - len(e.tail) - 1
		ins[l.file] = append(ins[l.file], fwweave.Insertion{Off: off, Text: e.text})
	}
	return ins, ""
}

func matchSet(srcs [][]byte, decls map[string]located) (set, reason string) {
	sets, err := golden.ReadDir("golden")
	if err != nil {
		return "", "otherlode-go holds no grpc-go source"
	}
	best, bestMiss := "", 1<<30
	for _, s := range sets {
		if !s.IsDir() {
			continue
		}
		miss, first := 0, ""
		for _, k := range read {
			want, err := golden.ReadFile("golden/" + s.Name() + "/" + fwweave.GoldenName(k))
			l, ok := decls[k]
			switch {
			case err != nil && ok:
				if miss == 0 {
					first = "grpc-go declares " + k + ", which otherlode-go did not read in " + readReleases
				}
				miss++
			case err == nil && !ok:
				if miss == 0 {
					first = "grpc-go has no " + k + ", which otherlode-go read in " + readReleases
				}
				miss++
			case err == nil && !bytes.Equal(srcs[l.file][l.span[0]:l.span[1]], want):
				if miss == 0 {
					first = fmt.Sprintf("the body of %s in grpc-go does not match the one otherlode-go read for %s", k, readReleases)
				}
				miss++
			}
		}
		if miss == 0 {
			return s.Name(), ""
		}
		if miss < bestMiss {
			best, bestMiss = first, miss
		}
	}
	if best == "" {
		return "", "otherlode-go holds no grpc-go source"
	}
	return "", best
}

func analyze(in Input, srcs [][]byte, set string) (callers, sites []string, reason string) {
	fset := token.NewFileSet()
	var files []*ast.File
	for n, i := range in.Files {
		f, err := parser.ParseFile(fset, in.Args[i], srcs[n], parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, "grpc-go " + filepath.Base(in.Args[i]) + " does not parse: " + err.Error()
		}
		files = append(files, f)
	}
	for _, f := range files {
		for _, d := range f.Decls {
			where := "a declaration outside a function"
			if fd, ok := d.(*ast.FuncDecl); ok {
				where = fwweave.MethodName(fd)
			}
			ast.Inspect(d, func(x ast.Node) bool {
				switch x := x.(type) {
				case *ast.SelectorExpr:
					if slices.Contains(dispatch, x.Sel.Name) {
						callers = append(callers, x.Sel.Name+" <- "+where)
					}
				case *ast.AssignStmt:
					for _, l := range x.Lhs {
						if f := watchedField(l); f != "" {
							sites = append(sites, "store "+f+" <- "+where)
						}
					}
					sites = append(sites, aliases(x.Rhs, where)...)
				case *ast.ValueSpec:
					sites = append(sites, aliases(x.Values, where)...)
					if id, ok := x.Type.(*ast.Ident); ok && id.Name == "serviceInfo" {
						sites = append(sites, "new serviceInfo <- "+where)
					}
				case *ast.ReturnStmt:
					sites = append(sites, aliases(x.Results, where)...)
				case *ast.CallExpr:
					fn, _ := x.Fun.(*ast.Ident)
					if fn != nil && (fn.Name == "len" || fn.Name == "cap") {
						break
					}
					if fn != nil && fn.Name == "new" && len(x.Args) == 1 && isServiceInfo(x.Args[0]) {
						sites = append(sites, "new serviceInfo <- "+where)
					}
					for _, a := range x.Args {
						if _, direct := ast.Unparen(a).(*ast.SelectorExpr); direct {
							if f := watchedField(a); f != "" {
								sites = append(sites, "store "+f+" <- "+where)
							}
						}
					}
				case *ast.CompositeLit:
					elided := false
					switch t := x.Type.(type) {
					case *ast.ArrayType:
						elided = isServiceInfo(t.Elt)
					case *ast.MapType:
						elided = isServiceInfo(t.Value)
					}
					if isServiceInfo(x.Type) || elided {
						sites = append(sites, "serviceInfo literal <- "+where)
					}
				}
				return true
			})
		}
	}
	slices.Sort(callers)
	callers = slices.Compact(callers)
	slices.Sort(sites)
	sites = slices.Compact(sites)
	if set == "" {
		return callers, sites, ""
	}
	return callers, sites, compare(set, callers, sites)
}

func aliases(values []ast.Expr, where string) (out []string) {
	for _, v := range values {
		if sel, ok := ast.Unparen(v).(*ast.SelectorExpr); ok && slices.Contains(watched, sel.Sel.Name) {
			out = append(out, "alias "+sel.Sel.Name+" <- "+where)
		}
	}
	return out
}

func isServiceInfo(e ast.Expr) bool {
	e = ast.Unparen(e)
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "serviceInfo"
}

func watchedField(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			if slices.Contains(watched, x.Sel.Name) {
				return x.Sel.Name
			}
			return ""
		default:
			return ""
		}
	}
}

func lines(name, set string) ([]string, bool) {
	b, err := golden.ReadFile("golden/" + set + "/" + name)
	if err != nil {
		return nil, false
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil, true
	}
	return strings.Split(s, "\n"), true
}

func compare(set string, callers, sites []string) string {
	known, ok := lines("callers.txt", set)
	if !ok {
		return "otherlode-go holds no list of grpc-go's registration and dispatch callers"
	}
	for _, c := range callers {
		if !slices.Contains(known, c) {
			callee, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("%s is called from %s, which otherlode-go did not read", callee, from)
		}
	}
	for _, k := range known {
		if !slices.Contains(callers, k) {
			callee, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("%s is no longer called from %s", callee, from)
		}
	}
	listed, ok := lines("sites.txt", set)
	if !ok {
		return "otherlode-go holds no list of grpc-go's service sites"
	}
	for _, c := range sites {
		if !slices.Contains(listed, c) {
			what, from, _ := strings.Cut(c, " <- ")
			return fmt.Sprintf("grpc-go %s has a service site (%s), which otherlode-go did not read", from, what)
		}
	}
	for _, k := range listed {
		if !slices.Contains(sites, k) {
			what, from, _ := strings.Cut(k, " <- ")
			return fmt.Sprintf("grpc-go %s has no service site (%s) any more", from, what)
		}
	}
	return ""
}

func asGrpc(b []byte) []byte {
	return bytes.Replace(b, []byte("package seam\n"), []byte("package grpc\n"), 1)
}

func write(dir, name string, src []byte) (string, error) {
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, src, 0o644)
}

func addedFiles(in Input, unary bool) ([]string, error) {
	var out []string
	slots := "slots_methods.go.txt"
	if unary {
		slots = "slots_unary.go.txt"
	}
	for _, f := range []struct {
		from, to string
		seam     bool
	}{
		{"types.go", "otherlode_grpc_types.go", true},
		{"table.go", "otherlode_grpc_table.go", true},
		{"glue.go.txt", "otherlode_grpc_glue.go", false},
		{slots, "otherlode_grpc_slots.go", false},
	} {
		var b []byte
		var err error
		if f.seam {
			b, err = httpweave.SeamSource(f.from)
			b = asGrpc(b)
		} else {
			b, err = sources.ReadFile(f.from)
		}
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, f.to, b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if in.Race {
		b, err := sources.ReadFile("race.go.txt")
		if err != nil {
			return nil, err
		}
		p, err := write(in.Dir, "otherlode_grpc_race.go", b)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Stamp returns the compile's arguments with a stamp file alone, which
// declares grpc-go's seam data empty and gives the reason.
func Stamp(in Input, reason string) (Result, error) { return stamp(in, reason) }

func stamp(in Input, reason string) (Result, error) {
	src, err := httpweave.SeamSource("types.go")
	if err != nil {
		return Result{}, err
	}
	tp, err := write(in.Dir, "otherlode_grpc_types.go", asGrpc(src))
	if err != nil {
		return Result{}, err
	}
	b, err := sources.ReadFile("stamp.go.txt")
	if err != nil {
		return Result{}, err
	}
	b = bytes.Replace(b, []byte("{{reason}}"), []byte(strconv.Quote(reason)), 1)
	sp, err := write(in.Dir, "otherlode_grpc_stamp.go", b)
	if err != nil {
		return Result{}, err
	}
	return Result{Args: append(slices.Clone(in.Args), tp, sp), Reason: reason}, nil
}
