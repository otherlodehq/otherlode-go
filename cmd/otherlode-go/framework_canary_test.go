package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

type frameworkModule struct {
	name, path, override, nextMajor string
	pinned                          []string
	dir                             func(*testing.T, string) string
	build                           func(*testing.T, string, ...string) string
	want                            func(string) func([]payload) bool
	check                           func(*testing.T, string, []payload, string)
}

func canaryProxy() string {
	if p := os.Getenv("OTHERLODE_CANARY_GOPROXY"); p != "" {
		return p
	}
	return "https://proxy.golang.org,direct"
}

func canaryGo(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := runIn(dir, goEnv("GOPROXY="+canaryProxy()), "go", args...)
	if err != nil {
		t.Fatalf("canary: go %v failed, so no release was built: %v\n%s", args, err, out)
	}
	return out
}

func canaryRelease(t *testing.T, m frameworkModule) string {
	t.Helper()
	if v := os.Getenv(m.override); v != "" {
		return v
	}
	var info struct{ Version string }
	if err := json.Unmarshal([]byte(canaryGo(t, ".", "list", "-m", "-json", m.path+"@latest")), &info); err != nil || info.Version == "" {
		t.Fatalf("canary: no latest release of %s: %v", m.path, err)
	}
	return info.Version
}

func canaryDisabled(got []payload, module string) string {
	var out []string
	for _, d := range disabledIn(got) {
		if d.Str(1) != module {
			continue
		}
		kind := fmt.Sprint(d.Uint(4))
		if d.Uint(4) == 5 {
			kind = "HOOK_UNMATCHED"
		}
		out = append(out, kind+": "+d.Str(2))
	}
	return strings.Join(out, "; ")
}

func canaryNextMajor(t *testing.T, path string) {
	out, err := runIn(".", goEnv("GOPROXY="+canaryProxy()), "go", "list", "-m", path+"@latest")
	switch {
	case err == nil:
		t.Logf("canary: warning: %s is released, and no endpoint module counts it", strings.TrimSpace(out))
	case !strings.Contains(out, "no matching versions"):
		t.Logf("canary: could not check for %s: %s", path, strings.TrimSpace(out))
	}
}

func TestFrameworkCanary(t *testing.T) {
	if os.Getenv("OTHERLODE_FRAMEWORK_CANARY") != "1" {
		t.Skip("set OTHERLODE_FRAMEWORK_CANARY=1 to build the endpoint modules against the newest framework releases")
	}
	mods := []frameworkModule{
		{"gin", "github.com/gin-gonic/gin", "OTHERLODE_CANARY_GIN", "github.com/gin-gonic/gin/v2", ginReleases, ginDir,
			func(t *testing.T, dir string, flags ...string) string { return buildGinIn(t, toolBin, dir, flags...) },
			func(string) func([]payload) bool { return ginCounted },
			func(t *testing.T, _ string, got []payload, out string) {
				checkGinCounts(t, got, out)
				if !t.Failed() {
					checkGinNaming(t, got)
				}
			}},
		{"echo-4", "github.com/labstack/echo/v4", "OTHERLODE_CANARY_ECHO4", "", echo4Releases, echo4Dir,
			func(t *testing.T, dir string, flags ...string) string { return buildEchoIn(t, toolBin, dir, flags...) },
			func(v string) func([]payload) bool { return echoCounted(echo4Want(v)) },
			func(t *testing.T, v string, got []payload, out string) {
				checkEchoCounts(t, v, got, out)
				if !t.Failed() {
					checkEchoNaming(t, v, got)
				}
			}},
		{"echo-5", "github.com/labstack/echo/v5", "OTHERLODE_CANARY_ECHO5", "github.com/labstack/echo/v6", echo5Releases, echo5Dir,
			func(t *testing.T, dir string, flags ...string) string { return buildEchoIn(t, toolBin, dir, flags...) },
			func(v string) func([]payload) bool { return echo5Counted(echo5Want(v)) },
			func(t *testing.T, v string, got []payload, out string) {
				checkEcho5Counts(t, v, got, out)
				if !t.Failed() {
					checkEcho5Naming(t, v, got)
				}
			}},
		{"chi-5", "github.com/go-chi/chi/v5", "OTHERLODE_CANARY_CHI5", "github.com/go-chi/chi/v6", chi5Releases, chi5Dir,
			func(t *testing.T, dir string, flags ...string) string {
				return buildEchoRule(t, toolBin, dir, chi5Rule, flags...)
			},
			func(string) func([]payload) bool { return chi5Counted(chi5Want()) },
			func(t *testing.T, _ string, got []payload, out string) {
				checkChi5Counts(t, got, out)
				if !t.Failed() {
					checkChi5Naming(t, got)
				}
			}},
		{"gorilla-mux", "github.com/gorilla/mux", "OTHERLODE_CANARY_MUX", "", muxReleases,
			func(t *testing.T, v string) string { return muxDir(t, v, "main.go") },
			func(t *testing.T, dir string, flags ...string) string {
				return buildEchoRule(t, toolBin, dir, muxRule, flags...)
			},
			func(string) func([]payload) bool { return muxCounted(muxWant()) },
			func(t *testing.T, _ string, got []payload, out string) {
				checkMuxCounts(t, got, out)
				if !t.Failed() {
					checkMuxNaming(t, got)
				}
			}},
		{"grpc-go", "google.golang.org/grpc", "OTHERLODE_CANARY_GRPC", "", grpcReleases, grpcDir,
			func(t *testing.T, dir string, flags ...string) string {
				return buildEchoRule(t, toolBin, dir, grpcRule, flags...)
			},
			func(string) func([]payload) bool { return grpcCounted(grpcWant()) },
			func(t *testing.T, _ string, got []payload, out string) {
				checkGrpcCounts(t, got, out)
				if !t.Failed() {
					checkGrpcNaming(t, got)
				}
			}},
	}
	for _, m := range mods {
		t.Run(m.name, func(t *testing.T) {
			release := canaryRelease(t, m)
			t.Logf("canary: %s %s", m.name, release)
			if m.nextMajor != "" {
				canaryNextMajor(t, m.nextMajor)
			}
			dir := m.dir(t, m.pinned[len(m.pinned)-1])
			canaryGo(t, dir, "mod", "edit", "-require="+m.path+"@"+release)
			canaryGo(t, dir, "mod", "tidy")
			for _, flags := range [][]string{nil, {"-race"}} {
				build := "plain"
				if len(flags) > 0 {
					build = strings.Join(flags, " ")
				}
				var stop time.Time
				want := m.want(release)
				got, out := runGinApp(t, m.build(t, dir, flags...), func(p []payload) bool {
					if stop.IsZero() {
						stop = time.Now().Add(35 * time.Second)
					}
					return want(p) || time.Now().After(stop)
				})
				if d := canaryDisabled(got, m.name); d != "" {
					t.Fatalf("canary: %s %s (%s build) is disabled, %s\napp output:\n%s", m.name, release, build, d, out)
				}
				if strings.Contains(out, "DATA RACE") {
					t.Fatalf("canary: %s %s (%s build) race report:\n%s", m.name, release, build, out)
				}
				m.check(t, release, got, out)
				if t.Failed() {
					t.Fatalf("canary: %s %s (%s build) failed its oracle checks", m.name, release, build)
				}
			}
		})
	}
}
