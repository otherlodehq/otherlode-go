package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

const grpcRule = "OTHERLODE_INCLUDE_PACKAGES=example.com/grpcapp"

var grpcReleases = []string{"v1.63.0", "v1.69.4", "v1.77.0", "v1.79.3", "v1.83.2", "v1.86.0"}

func grpcWant() map[string]int64 {
	want := map[string]int64{
		"POST /app.v1.Svc/Get": 3, "POST /app.v1.Svc/List": 4, "POST /app.v1.Svc/Upload": 5, "POST /app.v1.Svc/Chat": 6, "POST /app.v1.Svc/Never": 0,
		"POST /app.v1.Alias/Get": 2, "POST /app.v1.Alias/Chat": 1, "POST /app.v1.Alias/Never": 0, "POST /app.v1.Alias/List": 0, "POST /app.v1.Alias/Upload": 0,
		"POST /grpc.health.v1.Health/Check": 2,
		"POST /app.v1.Bare/M":               2, "POST /app.v1.St*r/M": 1, "POST /app.v1.{id}/M": 1,
		"POST /app.v1.Idle/M": 0, "POST /app.v1.Idle/S": 0, "POST /app.v1.Gate/Denied": 2, "POST /app.v1.Known/M": 1, "POST /app.v1.Http/M": 3,
	}
	for k := range 8 {
		want[fmt.Sprintf("POST /app.v1.Conc/K%d", k)] = int64(k + 1)
	}
	return want
}

func grpcDir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "grpcapp")
	for _, f := range []string{"main.go", "pb/pb.go"} {
		b, err := os.ReadFile(filepath.Join("testdata", "grpc", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dst, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join("testdata", "grpc", version, f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "go.mod" {
			b = append(b, "\nreplace go.otherlode.dev/go => "+repoRoot+"\n"...)
		}
		if err := os.WriteFile(filepath.Join(dst, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func grpcEndpoints(got []payload) map[string]*endpoint { return chiEndpoints(got, "grpc-go") }

func grpcCounted(want map[string]int64) func([]payload) bool { return chiCounted(want, "grpc-go") }

func checkGrpcCounts(t *testing.T, got []payload, out string) {
	t.Helper()
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled modules %v\napp output:\n%s", d, out)
	}
	want := grpcWant()
	eps := grpcEndpoints(got)
	for k, n := range want {
		e := eps[k]
		if e == nil {
			t.Errorf("no endpoint %q", k)
			continue
		}
		if e.hits != n {
			t.Errorf("endpoint %q has %d hits, want %d", k, e.hits, n)
		}
	}
	reflected := 0
	for k, e := range eps {
		own := strings.HasPrefix(k, "POST /grpc.health.v1.Health/") || strings.HasPrefix(k, "POST /grpc.reflection.")
		if _, ok := want[k]; !ok && !own {
			t.Errorf("endpoint %q is declared", k)
		} else if own && k != "POST /grpc.health.v1.Health/Check" && e.hits != 0 {
			t.Errorf("endpoint %q has %d hits", k, e.hits)
		}
		if strings.HasPrefix(k, "POST /grpc.reflection.") {
			reflected++
		}
	}
	if reflected == 0 {
		t.Error("no reflection method is declared")
	}
	for _, k := range []string{"POST /app.v1.Nope/X", "POST /app.v1.Known/Nope", "POST nomethod", "POST /nomethod"} {
		if eps[k] != nil {
			t.Errorf("endpoint %q is declared", k)
		}
	}
	all := endpointsIn(got)
	if h := all["* /app.v1.Http/*"]; h == nil || h.loc.Str(5) != "net-http" || h.hits != 3 {
		t.Errorf("the ServeHTTP route of net-http: %+v", h)
	}
	for k, e := range all {
		if e.loc.Str(5) != "grpc-go" && e.loc.Str(5) != "net-http" {
			t.Errorf("endpoint %q of module %q", k, e.loc.Str(5))
		}
	}
	ids := map[int64]string{}
	for k, e := range eps {
		if e.loc.Str(2) != "POST" || e.loc.Str(4) != e.loc.Str(3) || e.loc.Uint(6) != 1 || e.loc.Uint(10) != 1 || e.loc.Int(1) < 57344+2 || e.loc.Int(1) >= 57344+8192 {
			t.Errorf("endpoint %q location %v", k, e.loc)
		}
		if o, dup := ids[e.loc.Int(1)]; dup {
			t.Errorf("endpoints %q and %q share an id", k, o)
		}
		ids[e.loc.Int(1)] = k
	}
	if m := slotsLine.FindStringSubmatch(out); m == nil || m[1] != "0" || m[2] != "0" {
		t.Errorf("slot 0 and slot 1 counts %v, want 0 and 0; app output:\n%s", m, out)
	}
}

func checkGrpcNaming(t *testing.T, got []payload) {
	t.Helper()
	eps := grpcEndpoints(got)
	loc := func(k string) pbtest.Msg {
		if e := eps[k]; e != nil {
			return e.loc
		}
		t.Errorf("no endpoint %q", k)
		return pbtest.Msg{}
	}
	const impl, pb, main = "example.com/grpcapp.impl", "example.com/grpcapp/pb", "example.com/grpcapp"
	for k, w := range map[string]naming{
		"POST /app.v1.Svc/Get": {impl, "", pb}, "POST /app.v1.Svc/Never": {impl, "", pb}, "POST /app.v1.Svc/Chat": {impl, "", pb},
		"POST /app.v1.Alias/Get": {impl, "", main}, "POST /app.v1.Alias/Chat": {impl, "", main},
		"POST /grpc.health.v1.Health/Check": {"google.golang.org/grpc/health.Server", "", "google.golang.org/grpc/health/grpc_health_v1"},
		"POST /app.v1.St*r/M":               {impl, "", main}, "POST /app.v1.Conc/K3": {impl, "", main},
	} {
		l := loc(k)
		if l.Str(7) != w.class || l.Has(8) || l.Has(9) || l.Str(11) != w.registrant {
			t.Errorf("endpoint %q: class %q method %q registrant %q, want class %q, no method and registrant %q", k, l.Str(7), l.Str(8), l.Str(11), w.class, w.registrant)
		}
	}
	if l := loc("POST /app.v1.Bare/M"); l.Has(7) || l.Has(8) || l.Str(11) != main {
		t.Errorf("a nil implementation: class %q method %q registrant %q", l.Str(7), l.Str(8), l.Str(11))
	}
}

func TestGrpcMethodsAreDeclaredAndCounted(t *testing.T) {
	for _, v := range grpcReleases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, grpcDir(t, v), grpcRule)
			got, out := runGinApp(t, app, grpcCounted(grpcWant()))
			checkGrpcCounts(t, got, out)
			checkGrpcNaming(t, got)
		})
	}
}

func TestGrpcMethodsAreCountedUnderRace(t *testing.T) {
	for _, v := range []string{"v1.63.0", "v1.86.0"} {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, grpcDir(t, v), grpcRule, "-race")
			got, out := runGinApp(t, app, grpcCounted(grpcWant()))
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkGrpcCounts(t, got, out)
			checkGrpcNaming(t, got)
		})
	}
}

func grpcModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(out), "google.golang.org", "grpc@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("grpc-go %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download google.golang.org/grpc@%s", version, version)
	}
	return dir
}

func checkGrpcUnmatched(t *testing.T, got []payload, out, reason string) {
	t.Helper()
	var d []pbtest.Msg
	for _, m := range disabledIn(got) {
		if m.Str(1) == "grpc-go" {
			d = append(d, m)
		}
	}
	if len(d) != 1 || d[0].Uint(4) != 5 || !strings.Contains(d[0].Str(2), reason) {
		t.Fatalf("disabled %v, want grpc-go unmatched with %q", d, reason)
	}
	if eps := grpcEndpoints(got); len(eps) != 0 {
		t.Errorf("methods were declared: %v", eps)
	}
	if !strings.Contains(out, "ready") || strings.Contains(out, "error") {
		t.Errorf("the app did not serve:\n%s", out)
	}
}

func TestGrpcWithAChangedBodyStaysUnwovenAndServes(t *testing.T) {
	dir := grpcDir(t, "v1.86.0")
	copyWritable(t, grpcModuleCache(t, "v1.86.0"), filepath.Join(dir, "grpc"))
	p := filepath.Join(dir, "grpc", "server.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "\tservice := sm[:pos]\n", "\tservice := sm[:pos] + \"\"\n", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace google.golang.org/grpc => ./grpc\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildEchoRule(t, toolBin, dir, grpcRule), ginDisabled)
	checkGrpcUnmatched(t, got, out, "the body of Server.handleStream in grpc-go does not match")
}

func TestGrpcInACoverBuildStaysUnwovenAndServes(t *testing.T) {
	app := buildEchoRule(t, toolBin, grpcDir(t, "v1.86.0"), grpcRule, "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkGrpcUnmatched(t, got, out, "cover build")
}

func TestGrpcInsideTheIncludeRulesStaysUnwovenAndServes(t *testing.T) {
	app := buildEchoRule(t, toolBin, grpcDir(t, "v1.86.0"), grpcRule+",google.golang.org/grpc")
	got, out := runGinApp(t, app, ginDisabled)
	checkGrpcUnmatched(t, got, out, "inside the include rules")
}
