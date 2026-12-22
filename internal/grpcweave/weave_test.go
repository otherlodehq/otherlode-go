package grpcweave

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/fwweave"
	"go.otherlode.dev/go/internal/surfacetest"
)

const readRange = "grpc-go v1.63.0 to v1.86.0"

const wantSets = 6

func goldenSets(t *testing.T) []string {
	t.Helper()
	entries, err := golden.ReadDir("golden")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func firstOf(set string) string { first, _, _ := strings.Cut(set, "-"); return first }

func setIsUnary(set string) bool { return versionLess("v1.83.99", firstOf(set)) }

func goldenInput(t *testing.T, set string, race bool, mutate map[string]func(string) string, extra string) Input {
	t.Helper()
	var b strings.Builder
	b.WriteString("package grpc\n\n")
	for _, k := range read {
		body, err := golden.ReadFile("golden/" + set + "/" + fwweave.GoldenName(k))
		if err != nil {
			continue
		}
		s := string(body)
		if f := mutate[k]; f != nil {
			s = f(s)
		}
		if strings.HasPrefix(k, "type ") {
			b.WriteString("type ")
		}
		b.WriteString(s + "\n\n")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.go"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	names := []string{"server.go"}
	if extra != "" {
		if err := os.WriteFile(filepath.Join(dir, "extra.go"), []byte("package grpc\n\n"+extra), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, "extra.go")
	}
	return input(t, dir, names, race)
}

func weaveGolden(t *testing.T, set string, race bool, mutate map[string]func(string) string, extra string) (Result, Input) {
	t.Helper()
	in := goldenInput(t, set, race, mutate, extra)
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	return res, in
}

func replaceOnce(old, new string) func(string) string {
	return func(s string) string {
		if strings.Count(s, old) != 1 {
			panic("body does not hold " + old + " once")
		}
		return strings.Replace(s, old, new, 1)
	}
}

func checkStamp(t *testing.T, res Result, in Input) {
	t.Helper()
	if res.Reason == "" {
		t.Fatal("no reason")
	}
	added := res.Args[len(in.Args):]
	if len(added) != 2 {
		t.Fatalf("added %v", added)
	}
	b, err := os.ReadFile(added[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "version: 1") || !strings.Contains(string(b), `reason: "`) || !strings.HasPrefix(string(b), "package grpc\n") {
		t.Errorf("stamp:\n%s", b)
	}
	for _, i := range in.Files {
		if res.Args[i] != in.Args[i] {
			t.Errorf("%s was edited", in.Args[i])
		}
	}
}

func editedText(t *testing.T, res Result, in Input) string {
	t.Helper()
	var all strings.Builder
	for _, i := range in.Files {
		b, err := os.ReadFile(res.Args[i])
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func TestTheGoldenGeneratorFoundTheBodySets(t *testing.T) {
	sets := goldenSets(t)
	if len(sets) != wantSets {
		t.Fatalf("%d sets: %v", len(sets), sets)
	}
	for _, s := range sets {
		first, last, _ := strings.Cut(s, "-")
		if last == "" {
			last = first
		}
		if !strings.HasPrefix(first, "v1.") || !strings.HasPrefix(last, "v1.") {
			t.Errorf("set %q", s)
		}
	}
}

func TestEverySetHoldsItsReadBodiesAndLists(t *testing.T) {
	for _, s := range goldenSets(t) {
		for _, k := range read {
			if _, err := golden.ReadFile("golden/" + s + "/" + fwweave.GoldenName(k)); err != nil {
				t.Errorf("set %s lacks %s", s, k)
			}
		}
		for _, f := range []string{"callers.txt", "sites.txt"} {
			if _, ok := lines(f, s); !ok {
				t.Errorf("%s lacks %s", s, f)
			}
		}
	}
}

func TestEveryEditedDeclarationIsRead(t *testing.T) {
	for _, unary := range []bool{false, true} {
		for _, race := range []bool{false, true} {
			for _, e := range edits(race, unary) {
				if !slices.Contains(read, e.decl) {
					t.Errorf("%s is edited and not read", e.decl)
				}
			}
		}
	}
}

func TestEveryCallerIsRead(t *testing.T) {
	for _, s := range goldenSets(t) {
		callers, _ := lines("callers.txt", s)
		if len(callers) == 0 {
			t.Errorf("%s lists no caller", s)
		}
		for _, c := range callers {
			_, from, _ := strings.Cut(c, " <- ")
			if !slices.Contains(read, from) {
				t.Errorf("%s: %s is a caller and is not read", s, from)
			}
		}
		for _, k := range []string{"register <- Server.RegisterService"} {
			if !slices.Contains(callers, k) {
				t.Errorf("%s lacks the caller %q: %v", s, k, callers)
			}
		}
	}
}

func TestEverySetsEditsLandOnTheirLineAndKeepTheLineCount(t *testing.T) {
	for _, s := range goldenSets(t) {
		for _, race := range []bool{false, true} {
			res, in := weaveGolden(t, s, race, nil, "")
			if res.Reason != "" {
				t.Fatalf("%s race=%t: %s", s, race, res.Reason)
			}
			before, _ := os.ReadFile(in.Args[in.Files[0]])
			after, err := os.ReadFile(res.Args[in.Files[0]])
			if err != nil {
				t.Fatal(err)
			}
			first, rest, _ := strings.Cut(string(after), "\n")
			if !strings.HasPrefix(first, "//line "+in.Args[in.Files[0]]+":1") || strings.Count(rest, "\n") != strings.Count(string(before), "\n") {
				t.Errorf("%s: the edited file changed its line count", s)
			}
			want := 4
			if race {
				want = 5
			}
			if added := res.Args[len(in.Args):]; len(added) != want {
				t.Errorf("%s race=%t: %d files added: %v", s, race, len(added), added)
			}
			places := 4
			if setIsUnary(s) {
				places = 5
			}
			if n := strings.Count(string(after), "otherlode") - strings.Count(string(before), "otherlode"); n < places {
				t.Errorf("%s race=%t: %d otherlode words, want at least %d edits", s, race, n, places)
			}
		}
	}
}

func TestEveryEditHasOneAnchorInItsBodyInEverySet(t *testing.T) {
	for _, s := range goldenSets(t) {
		unary := setIsUnary(s)
		for _, e := range edits(false, unary) {
			body, err := golden.ReadFile("golden/" + s + "/" + fwweave.GoldenName(e.decl))
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(body), e.anchor); n != 1 {
				t.Errorf("%s: %d anchors %q in %s", s, n, e.anchor, e.decl)
			}
			if strings.Contains(e.text, "\n") {
				t.Errorf("%s: an edit of %s adds a line", s, e.decl)
			}
		}
	}
}

func TestTheHitIsInlineOnPlainBuildsAndTheNoraceCallOnRaceBuilds(t *testing.T) {
	for _, s := range goldenSets(t) {
		for _, race := range []bool{false, true} {
			res, in := weaveGolden(t, s, race, nil, "")
			all := editedText(t, res, in)
			hit := func(index string) string {
				if race {
					return "otherlodeHit(" + index + ")"
				}
				return "otherlodeHits[" + index + "]++"
			}
			var want []string
			if setIsUnary(s) {
				want = []string{
					"if sd, ok := srv.streams[method]; ok { if otherlodeO := uintptr(otherlodePtr(sd)) - srv.otherlodeSB; otherlodeO < srv.otherlodeSN { " +
						hit("srv.otherlodeSS[otherlodeO/otherlodeSSize]") + " } else { " + hit("srv.otherlodeUS[(uintptr(otherlodePtr(sd))-srv.otherlodeUB)/otherlodeSSize]") + " }",
				}
			} else {
				want = []string{
					"if md, ok := srv.methods[method]; ok { " + hit("srv.otherlodeMS[(uintptr(otherlodePtr(md))-srv.otherlodeMB)/otherlodeMSize]"),
					"if sd, ok := srv.streams[method]; ok { " + hit("srv.otherlodeSS[(uintptr(otherlodePtr(sd))-srv.otherlodeSB)/otherlodeSSize]"),
				}
			}
			for _, w := range want {
				if n := strings.Count(all, w); n != 1 {
					t.Errorf("%s race=%t: %d of %q", s, race, n, w)
				}
			}
			other := "otherlodeHit("
			if race {
				other = "otherlodeHits["
			}
			if strings.Contains(all, other) {
				t.Errorf("%s race=%t: holds %s", s, race, other)
			}
		}
	}
}

func TestTheServiceIsRegisteredOnTheLineBeforeItsStore(t *testing.T) {
	for _, s := range goldenSets(t) {
		res, in := weaveGolden(t, s, false, nil, "")
		all := editedText(t, res, in)
		if n := strings.Count(all, "\t}; otherlodeRegister(info, sd, ss)\n\ts.services[sd.ServiceName] = info\n"); n != 1 {
			t.Errorf("%s: %d registrations before the store", s, n)
		}
		if setIsUnary(s) {
			for _, w := range []string{"otherlodeUD: make([]StreamDesc, len(sd.Methods)),", "info.otherlodeUD[i] = *info.streams[d.MethodName]; info.streams[d.MethodName] = &info.otherlodeUD[i]"} {
				if n := strings.Count(all, w); n != 1 {
					t.Errorf("%s: %d of %q", s, n, w)
				}
			}
		}
	}
}

func TestADifferentBodyLeavesGrpcUnwovenWithAnExactReason(t *testing.T) {
	sets := goldenSets(t)
	set := sets[0]
	res, in := weaveGolden(t, set, false, map[string]func(string) string{"Server.handleStream": replaceOnce("service := sm[:pos]\n", "service := sm[:pos] //\n")}, "")
	want := "the body of Server.handleStream in grpc-go does not match the one otherlode-go read for " + readRange
	if res.Reason != want {
		t.Fatalf("reason %q, want %q", res.Reason, want)
	}
	checkStamp(t, res, in)
}

func TestEveryReadDeclarationNamesItselfWhenItsBodyDiffers(t *testing.T) {
	for _, s := range goldenSets(t) {
		for _, k := range read {
			res, _ := weaveGolden(t, s, false, map[string]func(string) string{k: func(b string) string { return strings.Replace(b, "{", "{ /* changed */", 1) }}, "")
			if !strings.Contains(res.Reason, k) || !strings.Contains(res.Reason, "does not match") || !strings.HasSuffix(res.Reason, readRange) {
				t.Errorf("%s %s: reason %q", s, k, res.Reason)
			}
		}
	}
}

func TestAMissingDeclarationIsNamed(t *testing.T) {
	res, _ := weaveGolden(t, goldenSets(t)[0], false, map[string]func(string) string{"Server.register": replaceOnce("register(", "register2(")}, "")
	if want := "grpc-go has no Server.register, which otherlode-go read in " + readRange; res.Reason != want {
		t.Fatalf("reason %q, want %q", res.Reason, want)
	}
}

func TestADeclarationTheSetsReadIsNamedWhenDeclaredTwice(t *testing.T) {
	for decl, src := range map[string]string{
		"Server.register":     "func (s *Server) register(sd *ServiceDesc, ss any) {}",
		"Server.handleStream": "func (s *Server) handleStream() {}",
		"type serviceInfo":    "type serviceInfo struct{}",
	} {
		res, _ := weaveGolden(t, goldenSets(t)[0], false, nil, src+"\n")
		if want := "grpc-go declares " + decl + " twice"; res.Reason != want {
			t.Errorf("%s: reason %q, want %q", decl, res.Reason, want)
		}
	}
	res, _ := weaveGolden(t, goldenSets(t)[0], false, nil, "func (s *Server) Extra() {}\n")
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestACoverBuildIsNamed(t *testing.T) {
	in := goldenInput(t, goldenSets(t)[0], false, nil, "")
	to := strings.TrimSuffix(in.Args[in.Files[0]], ".go") + ".cover.go"
	if err := os.Rename(in.Args[in.Files[0]], to); err != nil {
		t.Fatal(err)
	}
	in.Args[in.Files[0]] = to
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := "grpc-go was compiled in a cover build, which rewrites its files"; res.Reason != want {
		t.Fatalf("reason %q", res.Reason)
	}
	checkStamp(t, res, in)
}

func TestAnImportTheBuildLacksLeavesGrpcUnwoven(t *testing.T) {
	for _, p := range []string{"reflect", "runtime", "strings", "sync"} {
		in := goldenInput(t, goldenSets(t)[0], false, nil, "")
		in.Imports = func(q string) bool { return q != p }
		res, err := Weave(in)
		if err != nil {
			t.Fatal(err)
		}
		if want := "grpc-go does not import " + p + " in this build"; res.Reason != want {
			t.Fatalf("reason %q, want %q", res.Reason, want)
		}
		checkStamp(t, res, in)
	}
}

func TestADeclarationInAnotherFileIsFoundByContentNotByName(t *testing.T) {
	in := goldenInput(t, goldenSets(t)[0], false, nil, "")
	to := filepath.Join(filepath.Dir(in.Args[in.Files[0]]), "renamed_x.go")
	if err := os.Rename(in.Args[in.Files[0]], to); err != nil {
		t.Fatal(err)
	}
	in.Args[in.Files[0]] = to
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason != "" {
		t.Fatalf("reason %q", res.Reason)
	}
}

func TestANewCallerOfARegistrationOrDispatchFunctionLeavesGrpcUnwoven(t *testing.T) {
	for name, c := range map[string]struct{ src, in, callee string }{
		"register":       {"func (s *Server) extra() { s.register(nil, nil) }", "Server.extra", "register"},
		"processRPC":     {"func extra(s *Server) { s.processRPC() }", "func extra", "processRPC"},
		"unary":          {"func extra(s *Server) { s.processUnaryRPC() }", "func extra", "processUnaryRPC"},
		"streaming":      {"func extra(s *Server) { s.processStreamingRPC() }", "func extra", "processStreamingRPC"},
		"a method value": {"func extra(s *Server) { _ = s.register }", "func extra", "register"},
	} {
		t.Run(name, func(t *testing.T) {
			res, _ := weaveGolden(t, goldenSets(t)[0], false, nil, c.src+"\n")
			if !strings.Contains(res.Reason, c.in) || !strings.Contains(res.Reason, c.callee) || !strings.Contains(res.Reason, "did not read") {
				t.Fatalf("reason %q", res.Reason)
			}
		})
	}
}

func TestACompletenessCheckFindsAWriterOfTheMethodOrStreamMaps(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"streams store":         {"func (i *serviceInfo) extra() { i.streams = nil }", "store streams <- serviceInfo.extra"},
		"streams index":         {"func (i *serviceInfo) extra(d *StreamDesc) { i.streams[\"x\"] = d }", "store streams <- serviceInfo.extra"},
		"streams delete":        {"func (i *serviceInfo) extra() { delete(i.streams, \"x\") }", "store streams <- serviceInfo.extra"},
		"streams clear":         {"func (i *serviceInfo) extra() { clear(i.streams) }", "store streams <- serviceInfo.extra"},
		"methods store":         {"func extra(i *serviceInfo) { i.methods = nil }", "store methods <- func extra"},
		"methods index":         {"func extra(i *serviceInfo, d *MethodDesc) { i.methods[\"x\"] = d }", "store methods <- func extra"},
		"methods delete":        {"func extra(i *serviceInfo) { delete(i.methods, \"x\") }", "store methods <- func extra"},
		"serviceInfo lit":       {"func extra() *serviceInfo { return &serviceInfo{} }", "serviceInfo literal <- func extra"},
		"a writer in a closure": {"func extra(i *serviceInfo) { f := func() { i.streams = nil }; f() }", "store streams <- func extra"},
		"an alias of streams":   {"func extra(i *serviceInfo, d *StreamDesc) { m := i.streams; m[\"x\"] = d }", "alias streams <- func extra"},
		"a var alias":           {"func extra(i *serviceInfo) { var m = i.methods; _ = m }", "alias methods <- func extra"},
		"a returned map":        {"func (i *serviceInfo) extra() map[string]*StreamDesc { return i.streams }", "alias streams <- serviceInfo.extra"},
		"new serviceInfo":       {"func extra() *serviceInfo { return new(serviceInfo) }", "new serviceInfo <- func extra"},
		"a var serviceInfo":     {"func extra() *serviceInfo { var x serviceInfo; return &x }", "new serviceInfo <- func extra"},
		"an elided literal":     {"func extra() []*serviceInfo { return []*serviceInfo{{}} }", "serviceInfo literal <- func extra"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, s := range goldenSets(t) {
				res, _ := weaveGolden(t, s, false, nil, c.src+"\n")
				what, from, _ := strings.Cut(c.want, " <- ")
				if !strings.Contains(res.Reason, "grpc-go "+from+" has a service site ("+what+")") || !strings.HasSuffix(res.Reason, "which otherlode-go did not read") {
					t.Fatalf("%s: reason %q, want %q", s, res.Reason, c.want)
				}
			}
		})
	}
}

func TestGrpcInTheStampIsReasonedAndStandsAlone(t *testing.T) {
	in := goldenInput(t, goldenSets(t)[0], false, nil, "")
	res, err := Stamp(in, "grpc-go is inside the include rules")
	if err != nil {
		t.Fatal(err)
	}
	checkStamp(t, res, in)
}

func TestEveryRootSourceReleaseMatchesItsSetAndWeaves(t *testing.T) {
	sets := goldenSets(t)
	for _, v := range rootVersions(t) {
		dir, names := rootFiles(t, v)
		reason, set, _, _, err := plan(input(t, dir, names, false))
		if err != nil {
			t.Fatal(err)
		}
		if reason != "" {
			t.Errorf("%s: %s", v, reason)
			continue
		}
		first, last, _ := strings.Cut(set, "-")
		if last == "" {
			last = first
		}
		if versionLess(v, first) || versionLess(last, v) {
			t.Errorf("%s matched %s", v, set)
		}
		if !slices.Contains(sets, set) {
			t.Errorf("%s matched %s", v, set)
		}
		for _, race := range []bool{false, true} {
			res, err := Weave(input(t, dir, names, race))
			if err != nil || res.Reason != "" {
				t.Errorf("%s race=%t: %v %s", v, race, err, res.Reason)
			}
		}
	}
}

func weaveOf(t *testing.T, version string, race bool) (Result, Input) {
	t.Helper()
	dir, names := releaseFiles(t, version)
	in := input(t, dir, names, race)
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	return res, in
}

func TestEveryCachedReleaseIsWoven(t *testing.T) {
	for _, v := range grpcReleases {
		for _, race := range []bool{false, true} {
			res, in := weaveOf(t, v, race)
			if res.Reason != "" {
				t.Fatalf("%s race=%t: %s", v, race, res.Reason)
			}
			edited := 0
			for _, i := range in.Files {
				if res.Args[i] != in.Args[i] {
					edited++
				}
			}
			if edited != 1 {
				t.Errorf("%s race=%t: %d files edited", v, race, edited)
			}
		}
	}
}

func testModule(t *testing.T, version string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(grpcDir(t, version), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	directive := "go 1.19"
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "go ") {
			directive = l
		}
	}
	return "module " + Path + "\n\n" + directive + "\n\n" + `require (
	golang.org/x/net v0.60.0
	golang.org/x/sys v0.48.0
	golang.org/x/text v0.42.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459
	google.golang.org/protobuf v1.36.12
)
`
}

func goCommand(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOSUMDB=off")
	return cmd
}

func wovenModule(t *testing.T, v string, race bool) string {
	t.Helper()
	res, in := weaveOf(t, v, race)
	if res.Reason != "" {
		t.Fatalf("%s: %s", v, res.Reason)
	}
	dst := t.TempDir()
	if out, err := exec.Command("cp", "-r", grpcDir(t, v)+"/.", dst).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command("chmod", "-R", "u+w", dst).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.Remove(filepath.Join(dst, "go.sum")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "go.mod"), []byte(testModule(t, v)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, a := range res.Args[2:] {
		b, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(a)
		for _, i := range in.Files {
			if res.Args[i] == a {
				name = filepath.Base(in.Args[i])
			}
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func TestEveryWovenCachedReleaseCompiles(t *testing.T) {
	for _, v := range grpcReleases {
		for _, race := range []bool{false, true} {
			args := []string{"build", "-o", os.DevNull}
			if race {
				args = append(args, "-race")
			}
			cmd := goCommand(wovenModule(t, v, race), append(args, ".")...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s race=%t: %v\n%s", v, race, err, out)
			}
		}
	}
}

func TestTheWovenGlueKeepsItsRules(t *testing.T) {
	scenarios, err := os.ReadFile(filepath.Join("testdata", "glue_test.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range grpcReleases {
		for _, race := range []bool{false, true} {
			dir := wovenModule(t, v, race)
			if err := os.WriteFile(filepath.Join(dir, "otherlode_glue_test.go"), scenarios, 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{"test", "-count=1", "-timeout=5m", "-vet=off", "-run", "^TestOtherlode"}
			if race {
				args = append(args, "-race")
			}
			cmd := goCommand(dir, append(args, ".")...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s race=%t: %v\n%s", v, race, err, out)
			}
		}
	}
}

func TestTheWeaveAddsNothingAnApplicationCanSee(t *testing.T) {
	res, in := weaveOf(t, grpcReleases[len(grpcReleases)-1], false)
	if res.Reason != "" {
		t.Fatal(res.Reason)
	}
	var before, after []string
	for _, i := range in.Files {
		before, after = append(before, in.Args[i]), append(after, res.Args[i])
	}
	surfacetest.Check(t, before, append(after, res.Args[len(in.Args):]...))
}
