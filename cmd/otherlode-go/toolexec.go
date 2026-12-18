package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/importer"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/chiweave"
	"go.otherlode.dev/go/internal/echo4weave"
	"go.otherlode.dev/go/internal/echo5weave"
	"go.otherlode.dev/go/internal/exitweave"
	"go.otherlode.dev/go/internal/ginweave"
	"go.otherlode.dev/go/internal/grpcweave"
	"go.otherlode.dev/go/internal/httpweave"
	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/muxweave"
	"go.otherlode.dev/go/internal/weave"
)

var wrapped bool

var goTools = map[string]bool{
	"addr2line": true, "asm": true, "buildid": true, "cgo": true, "compile": true, "covdata": true,
	"cover": true, "doc": true, "fix": true, "link": true, "nm": true, "objdump": true, "pack": true,
	"pprof": true, "preprofile": true, "test2json": true, "trace": true, "vet": true,
}

func toolexec(toolPath string, args []string) int {
	tool := strings.TrimSuffix(filepath.Base(toolPath), ".exe")
	if tool == "go" && isCovData(args) {
		return run(toolPath, args)
	}
	if !goTools[tool] {
		return fatalf("otherlode-go must be the only -toolexec tool, but it was asked to run %s; it cannot run beside another one, such as otelc or Orchestrion", toolPath)
	}
	if len(args) == 1 && args[0] == "-V=full" {
		return versionFull(toolPath, tool)
	}
	var err error
	switch tool {
	case "compile":
		args, err = compileArgs(toolPath, args)
	case "link":
		err = checkLink(args)
	}
	if err != nil {
		return fatalf("%v", err)
	}
	return run(toolPath, args)
}

func isCovData(args []string) bool {
	// Only the exact shapes match: a chained tool can put "tool covdata"
	// before its own arguments.
	switch {
	case len(args) == 5:
		return slices.Equal(args[:4], []string{"tool", "covdata", "percent", "-i"})
	case len(args) == 7:
		return slices.Equal(args[:4], []string{"tool", "covdata", "textfmt", "-i"}) && args[5] == "-o"
	}
	return false
}

func run(toolPath string, args []string) int {
	cmd := exec.Command(toolPath, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		return fatalf("running %s: %v", toolPath, err)
	}
	return 0
}

// versionFull answers the go command's -V=full with the tool's own line plus
// a digest of everything that changes what otherlode-go emits, since the
// go command keys its build cache on that line.
func versionFull(toolPath, tool string) int {
	out, err := exec.Command(toolPath, "-V=full").Output()
	if err != nil {
		return fatalf("running %s -V=full: %v", toolPath, err)
	}
	line := strings.TrimSpace(string(out))
	if tool == "compile" || tool == "link" {
		if v, devel := develToolchain(line); devel {
			return fatalf("%s is a development Go toolchain, which otherlode-go does not support; use a Go release", v)
		}
		d, err := settingsDigest()
		if err != nil {
			return fatalf("%v", err)
		}
		line += " otherlode-go=" + d
	}
	fmt.Println(line)
	return 0
}

func settingsDigest() (string, error) {
	h := sha256.New()
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(self)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	for _, k := range []string{includeEnv, excludeEnv, listFlagsEnv, overlayEnv} {
		v, set := os.LookupEnv(k)
		fmt.Fprintf(h, "\x00%s=%t:%s", k, set, v)
	}
	fmt.Fprintf(h, "\x00wrapped=%t", wrapped)
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

func importPath() (string, bool) {
	full := os.Getenv("TOOLEXEC_IMPORTPATH")
	path, rest, _ := strings.Cut(full, " [")
	return path, rest == strings.TrimSuffix(path, "_test")+".test]"
}

func compileArgs(toolPath string, raw []string) ([]string, error) {
	args, resp, err := expandArgs(raw)
	if err != nil {
		return nil, err
	}
	c := parseCompile(args)
	if c.std {
		if path, variant := importPath(); path == "net/http" && !variant && c.pkg == path {
			dir := filepath.Join(filepath.Dir(c.out), "otherlode")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			if args, err = weaveHTTP(toolPath, c, args, dir); err != nil {
				return nil, err
			}
			return writeArgs(dir, args, resp)
		}
		if path, variant := importPath(); path == exitweave.Path && !variant && c.pkg == path {
			dir := filepath.Join(filepath.Dir(c.out), "otherlode")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			res, err := exitweave.Weave(exitweave.Input{Args: args, Files: c.files, Line: releaseLine(toolPath, exitLine), Dir: dir})
			if err != nil {
				return nil, err
			}
			return writeArgs(dir, res.Args, resp)
		}
		return raw, nil
	}
	path, variant := importPath()
	ginPkg := path == ginweave.Path && !variant && c.pkg == path
	echoPkg := path == echo4weave.Path && !variant && c.pkg == path
	echo5Pkg := path == echo5weave.Path && !variant && c.pkg == path
	chi5Pkg := path == chiweave.Path && !variant && c.pkg == path
	chi1Pkg := path == chiweave.Path1 && !variant && c.pkg == path
	muxPkg := path == muxweave.Path && !variant && c.pkg == path
	grpcPkg := path == grpcweave.Path && !variant && c.pkg == path
	r := loadRules()
	if len(r.include) == 0 {
		return nil, errors.New(noRulesMessage())
	}
	_, external := externalTest(os.Getenv("TOOLEXEC_IMPORTPATH"))
	testMain := isTestMain(c, args, variant)
	isMain := c.pkg == "main" && !variant && !testMain
	woven := !testMain && r.matchPackage(path, external)
	if (ginPkg || echoPkg || echo5Pkg || chi5Pkg || chi1Pkg || muxPkg || grpcPkg) && !woven {
		dir := filepath.Join(filepath.Dir(c.out), "otherlode")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		switch {
		case ginPkg:
			args, err = weaveGin(c, args, dir)
		case echoPkg:
			args, err = weaveEcho4(c, args, dir)
		case echo5Pkg:
			args, err = weaveEcho5(c, args, dir)
		case muxPkg:
			args, err = weaveMux(c, args, dir)
		case grpcPkg:
			args, err = weaveGrpc(c, args, dir)
		default:
			args, err = weaveChi(c, args, dir, path)
		}
		if err != nil {
			return nil, err
		}
		return writeArgs(dir, args, resp)
	}
	if !woven && !isMain && !testMain {
		return raw, nil
	}
	dir := filepath.Join(filepath.Dir(c.out), "otherlode")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		return nil, err
	}
	if woven {
		if args, err = weavePackage(toolPath, c, args, path, external, dir, r); err != nil {
			return nil, err
		}
		if ginPkg {
			if args, err = stampGin(args, dir, "gin is inside the include rules, which weave its source, so its routes are not counted"); err != nil {
				return nil, err
			}
		}
		if echoPkg {
			if args, err = stampEcho4(args, dir, "echo is inside the include rules, which weave its source, so its routes are not counted"); err != nil {
				return nil, err
			}
		}
		if echo5Pkg {
			if args, err = stampEcho5(args, dir, "echo is inside the include rules, which weave its source, so its routes are not counted"); err != nil {
				return nil, err
			}
		}
		if chi5Pkg || chi1Pkg {
			if args, err = stampChi(args, dir, path, "chi is inside the include rules, which weave its source, so its routes are not counted"); err != nil {
				return nil, err
			}
		}
		if grpcPkg {
			if args, err = stampGrpc(args, dir, "grpc-go is inside the include rules, which weave its source, so its methods are not counted"); err != nil {
				return nil, err
			}
		}
		if muxPkg {
			if args, err = stampMux(args, dir, "gorilla/mux is inside the include rules, which weave its source, so its routes are not counted"); err != nil {
				return nil, err
			}
		}
	}
	if isMain || testMain {
		gen, err := mainTable(toolPath, c, path, testMain, woven, r, dir)
		if err != nil {
			return nil, err
		}
		args = append(args, gen)
	}
	return writeArgs(dir, args, resp)
}

var httpLine, exitLine string

func isTestMain(c compileCfg, args []string, variant bool) bool {
	if c.pkg != "main" || variant {
		return false
	}
	return slices.ContainsFunc(c.files, func(i int) bool {
		b := filepath.Base(args[i])
		return b == "_testmain.go" || b == "_testmain.cover.go"
	})
}

func releaseLine(toolPath, override string) string {
	if override != "" {
		return override
	}
	major, minor := compilerRelease(toolPath)
	return fmt.Sprintf("go%d.%d", major, minor)
}

func weaveHTTP(toolPath string, c compileCfg, args []string, dir string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := httpweave.Weave(httpweave.Input{
		Args: args, Files: c.files, Line: releaseLine(toolPath, httpLine), Race: c.race, Dir: dir,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weaveGin(c compileCfg, args []string, dir string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := ginweave.Weave(ginweave.Input{
		Args: args, Files: c.files, Race: c.race, Dir: dir,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weaveEcho4(c compileCfg, args []string, dir string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := echo4weave.Weave(echo4weave.Input{
		Args: args, Files: c.files, Race: c.race, Dir: dir,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weaveEcho5(c compileCfg, args []string, dir string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := echo5weave.Weave(echo5weave.Input{
		Args: args, Files: c.files, Race: c.race, Dir: dir,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weaveChi(c compileCfg, args []string, dir, path string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := chiweave.Weave(chiweave.Input{
		Args: args, Files: c.files, Race: c.race, Dir: dir, Path: path,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weaveMux(c compileCfg, args []string, dir string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := muxweave.Weave(muxweave.Input{
		Args: args, Files: c.files, Race: c.race, Dir: dir,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weaveGrpc(c compileCfg, args []string, dir string) ([]string, error) {
	files, _ := readImportcfg(c.importcfg)
	res, err := grpcweave.Weave(grpcweave.Input{
		Args: args, Files: c.files, Race: c.race, Dir: dir,
		Imports: func(p string) bool { _, ok := files[p]; return ok },
	})
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func stampGrpc(args []string, dir, reason string) ([]string, error) {
	res, err := grpcweave.Stamp(grpcweave.Input{Args: args, Dir: dir}, reason)
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func stampMux(args []string, dir, reason string) ([]string, error) {
	res, err := muxweave.Stamp(muxweave.Input{Args: args, Dir: dir}, reason)
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func stampChi(args []string, dir, path, reason string) ([]string, error) {
	res, err := chiweave.Stamp(chiweave.Input{Args: args, Dir: dir, Path: path}, reason)
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func stampEcho5(args []string, dir, reason string) ([]string, error) {
	res, err := echo5weave.Stamp(echo5weave.Input{Args: args, Dir: dir}, reason)
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func stampEcho4(args []string, dir, reason string) ([]string, error) {
	res, err := echo4weave.Stamp(echo4weave.Input{Args: args, Dir: dir}, reason)
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func stampGin(args []string, dir, reason string) ([]string, error) {
	res, err := ginweave.Stamp(ginweave.Input{Args: args, Dir: dir}, reason)
	if err != nil {
		return nil, err
	}
	return res.Args, nil
}

func weavePackage(toolPath string, c compileCfg, args []string, path string, external bool, dir string, r rules) ([]string, error) {
	var inputs []weave.Input
	var slots []int
	pkgName := ""
	var tests []testFile
	for _, i := range c.files {
		name := args[i]
		if filepath.Base(name) == "_cgo_gotypes.go" {
			return writeGen(args, dir, pkgNameOf(args[c.files[0]]), &manifest.Package{Path: path, Skip: "cgo package, not woven",
				FileReferences: importReferences(args, c.files, path, c.cover, r, stdChecker(toolPath))})
		}
		if pkgName == "" {
			pkgName = pkgNameOf(name)
		}
		src, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if external || strings.HasSuffix(name, "_test.go") {
			tests = append(tests, testFile{name, skipReason(name, src)})
			inputs = append(inputs, weave.Input{Name: name, Src: src, Entry: true, Skip: tests[len(tests)-1].reason})
			slots = append(slots, i)
			continue
		}
		coverOutput := c.cover && filepath.Dir(name) == filepath.Dir(c.out)
		if !coverOutput && namesGoFile(src) {
			return nil, fmt.Errorf("%s starts with a //line directive, so another tool may have rewritten it; otherlode-go weaves only source that no other tool rewrote, so it cannot run beside otelc or Orchestrion", name)
		}
		in := weave.Input{Name: name, Src: src}
		if coverOutput {
			if orig := lineFile(src); orig != "" {
				in.Name = orig
				if in.Orig, err = os.ReadFile(orig); err != nil {
					return nil, fmt.Errorf("%s is cover output of %s, which cannot be read: %w", name, orig, err)
				}
				if namesGoFile(in.Orig) {
					return nil, fmt.Errorf("%s starts with a //line directive, so another tool may have rewritten it; otherlode-go weaves only source that no other tool rewrote, so it cannot run beside otelc or Orchestrion", orig)
				}
			}
		}
		inputs = append(inputs, in)
		slots = append(slots, i)
	}
	if external && skipExternal(path, tests) != nil {
		// The table in main declares this package's manifest, so the package
		// must declare no generated name.
		return args, nil
	}
	if len(inputs) == 0 {
		return writeGen(args, dir, pkgName, &manifest.Package{Path: path})
	}
	fset := token.NewFileSet()
	files, importmap := readImportcfg(c.importcfg)
	imp := importer.ForCompiler(fset, "gc", func(p string) (io.ReadCloser, error) {
		if m, ok := importmap[p]; ok {
			p = m
		}
		f, ok := files[p]
		if !ok {
			return nil, fmt.Errorf("no export data for %q", p)
		}
		return os.Open(f)
	})
	major, minor := compilerRelease(toolPath)
	res, err := safeWeave(inputs, weave.Options{
		Path: path, Race: c.race, ScopedRanges: major > 1 || minor >= 27,
		GoVersion: c.lang, Assembly: c.symabis, Fset: fset, Importer: imp,
		InRules: r.match, Std: stdChecker(toolPath),
	}, major, minor)
	if err != nil {
		return nil, err
	}
	for k, i := range slots {
		if res.Files[k] == nil {
			continue
		}
		p := filepath.Join(dir, "src", filepath.Base(args[i]))
		if err := os.WriteFile(p, res.Files[k], 0o644); err != nil {
			return nil, err
		}
		args[i] = p
	}
	gen := filepath.Join(dir, "otherlode_gen.go")
	if err := os.WriteFile(gen, res.Gen, 0o644); err != nil {
		return nil, err
	}
	return append(args, gen), nil
}

type testFile struct{ name, reason string }

func skipReason(name string, src []byte) string {
	if strings.ContainsAny(filepath.Base(name), "\r\n") {
		return "has a line break in its name"
	}
	if namesGoFile(src) {
		return "starts with a //line directive, so another tool may have rewritten it"
	}
	if id := weave.ReservedIdentifier(name, src); id != "" {
		return "uses the identifier " + id + ", which the weave reserves"
	}
	return ""
}

func skipExternal(path string, tests []testFile) *manifest.Package {
	var first *testFile
	for i := range tests {
		if tests[i].reason != "" {
			first = &tests[i]
			break
		}
	}
	if first == nil {
		return nil
	}
	p := &manifest.Package{Path: path}
	for _, t := range tests {
		reason := t.reason
		if reason == "" {
			reason = "not woven, since the package's file " + filepath.Base(first.name) + " is skipped"
		}
		p.Skipped = append(p.Skipped, manifest.Skipped{Class: path + "/" + filepath.Base(t.name), Reason: reason})
	}
	return p
}

func importReferences(args []string, files []int, path string, cover bool, r rules, std func(string) bool) []manifest.ClassReferences {
	var out []manifest.ClassReferences
	for _, i := range files {
		name := args[i]
		if strings.HasSuffix(name, "_test.go") || strings.HasPrefix(filepath.Base(name), "_cgo_") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			continue
		}
		set := map[string]bool{}
		for _, is := range f.Imports {
			p, err := strconv.Unquote(is.Path.Value)
			if err == nil && p != "C" && p != path && !under(p, modulePath) && !r.match(p) && !std(p) {
				set[p] = true
			}
		}
		if len(set) == 0 {
			continue
		}
		base := filepath.Base(name)
		if orig, ok := strings.CutSuffix(base, ".cgo1.go"); ok {
			base = orig + ".go"
		}
		if orig, ok := strings.CutSuffix(base, ".cover.go"); ok && cover {
			base = orig + ".go"
		}
		out = append(out, manifest.ClassReferences{Class: path + "/" + base, References: slices.Sorted(maps.Keys(set))})
	}
	return out
}

func stdChecker(toolPath string) func(string) bool {
	src := filepath.Join(filepath.Dir(toolPath), "..", "..", "..", "src")
	seen := map[string]bool{}
	return func(path string) bool {
		v, ok := seen[path]
		if !ok {
			st, err := os.Stat(filepath.Join(src, filepath.FromSlash(path)))
			v = err == nil && st.IsDir()
			seen[path] = v
		}
		return v
	}
}

func writeGen(args []string, dir, pkgName string, p *manifest.Package) ([]string, error) {
	src := fmt.Sprintf("// Code generated by otherlode-go. DO NOT EDIT.\n\npackage %s\n\nvar %s [0]uint64\n\nvar %s = %s\n",
		pkgName, weave.Counters, weave.Manifest, strconv.Quote(manifest.Encode(p)))
	gen := filepath.Join(dir, "otherlode_gen.go")
	if err := os.WriteFile(gen, []byte(src), 0o644); err != nil {
		return nil, err
	}
	return append(args, gen), nil
}

func pkgNameOf(file string) string {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.PackageClauseOnly)
	if err != nil {
		return "main"
	}
	return f.Name.Name
}

func safeWeave(in []weave.Input, o weave.Options, major, minor int) (res *weave.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("reading %s failed: %v", o.Path, p)
			if tm, tn := parseRelease(runtime.Version()); tm < major || (tm == major && tn < minor) {
				err = fmt.Errorf("otherlode-go was built with %s, which cannot read packages compiled by go%d.%d; build otherlode-go with go%d.%d or newer (%v)", runtime.Version(), major, minor, major, minor, p)
			}
		}
	}()
	return weave.Weave(in, o)
}

// compilerRelease returns the major and minor release of the compiler, or
// the newest release this tool knows when it cannot tell.
func compilerRelease(toolPath string) (int, int) {
	out, err := exec.Command(toolPath, "-V=full").Output()
	if err == nil {
		f := strings.Fields(string(out))
		if len(f) >= 3 {
			if m, n := parseRelease(f[2]); m > 0 {
				return m, n
			}
		}
	}
	return 1, 1 << 20
}

func parseRelease(v string) (int, int) {
	v = strings.TrimPrefix(v, "go")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return 0, 0
	}
	major, err1 := strconv.Atoi(parts[0])
	minorStr := parts[1]
	for i, ch := range minorStr {
		if ch < '0' || ch > '9' {
			minorStr = minorStr[:i]
			break
		}
	}
	minor, err2 := strconv.Atoi(minorStr)
	if err1 != nil || err2 != nil {
		return 0, 0
	}
	return major, minor
}

func readImportcfg(path string) (files, importmap map[string]string) {
	files, importmap = map[string]string{}, map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		verb, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		k, v, _ := strings.Cut(rest, "=")
		switch verb {
		case "packagefile":
			files[k] = v
		case "importmap":
			importmap[k] = v
		}
	}
	return
}

func develToolchain(versionLine string) (string, bool) {
	f := strings.Fields(versionLine)
	if len(f) > 2 && strings.Contains(f[2], "devel") {
		return f[2], true
	}
	return "", false
}

func namesGoFile(src []byte) bool {
	return bytes.HasPrefix(src, []byte("//line ")) && strings.HasSuffix(lineFile(src), ".go")
}

func lineFile(src []byte) string {
	first, _, _ := bytes.Cut(src, []byte("\n"))
	name, ok := strings.CutPrefix(strings.TrimSpace(string(first)), "//line ")
	if !ok {
		return ""
	}
	for range 2 {
		if i := strings.LastIndexByte(name, ':'); i > 0 && strings.Trim(name[i+1:], "0123456789") == "" && i+1 < len(name) {
			name = name[:i]
		}
	}
	return name
}
