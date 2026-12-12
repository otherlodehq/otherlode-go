package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/pbtest"
)

var (
	toolBin  string
	workDir  string
	repoRoot string
)

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "otherlode-go-e2e")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)
		workDir = dir
		repoRoot, _ = filepath.Abs("../..")
		toolBin = filepath.Join(dir, "otherlode-go")
		cmd := exec.Command("go", "build", "-o", toolBin, ".")
		cmd.Env = goEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "building otherlode-go: %v\n%s", err, out)
			return 1
		}
		return m.Run()
	}())
}

// goEnv pins the toolchain to the one running the tests, with a private
// build cache and nothing from the caller's Go or Otherlode settings.
func goEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "OTHERLODE_") || strings.HasPrefix(k, "OTEL_") || strings.HasPrefix(k, "GO") {
			if k != "GOPATH" && k != "GOMODCACHE" && k != "GOROOT" {
				continue
			}
		}
		env = append(env, kv)
	}
	env = append(env, "GOTOOLCHAIN="+runtime.Version(), "GOCACHE="+filepath.Join(workDir, "gocache"), "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=mod")
	return append(env, extra...)
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), name)
	err := os.CopyFS(dst, os.DirFS(filepath.Join("testdata", name)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dst, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(f, "\nreplace go.otherlode.dev/go => %s\n", repoRoot)
	f.Close()
	return dst
}

func runIn(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func buildWith(t *testing.T, dir string, extraEnv []string, args ...string) string {
	t.Helper()
	out, err := runIn(dir, goEnv(extraEnv...), toolBin, args...)
	if err != nil {
		t.Fatalf("otherlode-go %v: %v\n%s", args, err, out)
	}
	return out
}

type payload struct {
	path string
	msg  pbtest.Msg
}

type collector struct {
	mu   sync.Mutex
	got  []payload
	note chan struct{}
}

func newCollector(t *testing.T) (*collector, string) {
	c := &collector{note: make(chan struct{}, 1000)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		m, err := pbtest.Parse(b)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		c.mu.Lock()
		c.got = append(c.got, payload{r.URL.Path, m})
		c.mu.Unlock()
		w.WriteHeader(202)
		c.note <- struct{}{}
	}))
	t.Cleanup(srv.Close)
	return c, srv.URL
}

func (c *collector) waitFor(t *testing.T, done func([]payload) bool) []payload {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for {
		c.mu.Lock()
		got := slices.Clone(c.got)
		c.mu.Unlock()
		if done(got) {
			return got
		}
		select {
		case <-c.note:
		case <-deadline:
			t.Fatalf("timed out; got %d payloads", len(got))
		}
	}
}

func startApp(t *testing.T, bin string, env []string, args ...string) *bytes.Buffer {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); cmd.Wait() })
	return &out
}

func appEnv(url string, extra ...string) []string {
	return append([]string{"OTHERLODE_EXPORT_URL=" + url, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "OTHERLODE_SERVICE_INSTANCE_ID=i-1"}, extra...)
}

type probeKey struct{ class, method string }

// hitsAfterFirstComplete returns each probe's last reported total once a
// delta batch with flush_complete has arrived after the manifest.
func hitsAfterFirstComplete(got []payload) (map[probeKey]int64, map[probeKey]pbtest.Msg, bool) {
	probes := map[int64]map[int64]probeKey{}
	locs := map[probeKey]pbtest.Msg{}
	hits := map[probeKey]int64{}
	complete := false
	for _, p := range got {
		switch p.path {
		case "/v1/otherlode/manifest":
			for _, l := range p.msg.Msgs(3) {
				if l.Uint(3) != 1 {
					continue
				}
				if probes[l.Int(1)] == nil {
					probes[l.Int(1)] = map[int64]probeKey{}
				}
				k := probeKey{l.Str(4), l.Str(5)}
				probes[l.Int(1)][l.Int(2)] = k
				locs[k] = l
			}
		case "/v1/otherlode/deltas":
			for _, d := range p.msg.Msgs(2) {
				if d.Uint(3) == 1 {
					hits[probes[d.Int(1)][d.Int(2)]] = d.Int(5)
				}
			}
			if p.msg.Uint(8) == 1 && len(locs) > 0 {
				complete = true
			}
		}
	}
	return hits, locs, complete
}

type branchKey struct {
	class  string
	method string
	branch int64
}

func branchProbesAndHits(got []payload) (map[branchKey]pbtest.Msg, map[branchKey]int64) {
	type id struct{ class, probe int64 }
	keys := map[id]branchKey{}
	locs := map[branchKey]pbtest.Msg{}
	hits := map[branchKey]int64{}
	for _, p := range got {
		switch p.path {
		case "/v1/otherlode/manifest":
			for _, l := range p.msg.Msgs(3) {
				if l.Uint(3) == 2 {
					k := branchKey{l.Str(4), l.Str(5), l.Int(8)}
					keys[id{l.Int(1), l.Int(2)}] = k
					locs[k] = l
				}
			}
		case "/v1/otherlode/deltas":
			for _, d := range p.msg.Msgs(2) {
				if d.Uint(3) == 2 {
					hits[keys[id{d.Int(1), d.Int(2)}]] = d.Int(5)
				}
			}
		}
	}
	return locs, hits
}

func TestBasicEndToEnd(t *testing.T) {
	dir := fixture(t, "basic")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	out := startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, locs, _ := hitsAfterFirstComplete(got)

	wantProbes := []probeKey{
		{"example.com/basic/main.go", "main"},
		{"example.com/basic/shop.Service", "Place"},
		{"example.com/basic/shop.Service", "Place.func1"},
		{"example.com/basic/shop.Service", "Cancel"},
		{"example.com/basic/shop.Service", "Describe"},
		{"example.com/basic/shop/total.go", "Total"},
		{"example.com/basic/shop/total.go", "unused"},
		{"example.com/basic/shop/total.go", "Boom"},
	}
	if len(locs) != len(wantProbes) {
		t.Errorf("manifest has %d probes: %v", len(locs), locs)
	}
	for _, k := range wantProbes {
		if _, ok := locs[k]; !ok {
			t.Errorf("manifest lacks %v", k)
		}
	}
	if l := locs[probeKey{"example.com/basic/shop.Service", "Place"}]; l.Str(6) != "func(string) error" || l.Int(7) != 7 || !slices.Equal(l.Strs(23), []string{"id"}) {
		t.Errorf("Place location %v", l)
	}
	wantHits := map[probeKey]int64{
		{"example.com/basic/main.go", "main"}:             1,
		{"example.com/basic/shop.Service", "Place"}:       1,
		{"example.com/basic/shop.Service", "Place.func1"}: 1,
		{"example.com/basic/shop/total.go", "Total"}:      1,
	}
	if !mapsEqual(hits, wantHits) {
		t.Errorf("hits %v, want %v\napp output:\n%s", hits, wantHits, out)
	}
	checkBranches(t, got)
	checkGeneratedMarks(t, got)
	res := got[0].msg.Msg(14)
	if res.Uint(12) != 2 {
		t.Errorf("manifest platform %d, want 2", res.Uint(12))
	}
	for _, p := range got {
		r := p.msg.Msg(14)
		if p.path != "/v1/otherlode/manifest" {
			r = p.msg.Msg(1)
		}
		if r.Uint(12) != 2 {
			t.Errorf("%s platform %d, want 2", p.path, r.Uint(12))
		}
	}
	names := map[uint64]string{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			names[l.Uint(1)] = l.Str(4)
		}
	}
	nClasses := 0
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, c := range p.msg.Msgs(8) {
			nClasses++
			name := names[c.Uint(1)]
			want := uint64(2)
			if !strings.HasSuffix(name, ".go") {
				want = 1
			}
			if name == "" || c.Uint(8) != want {
				t.Errorf("class %q go kind %d, want %d", name, c.Uint(8), want)
			}
		}
	}
	if nClasses != 3 {
		t.Errorf("%d class locations, want 3", nClasses)
	}
	if got[0].path != "/v1/otherlode/manifest" || res.Str(1) != "basic" || res.Str(3) != "i-1" || res.Int(10) != 1 || res.Str(5) == "" {
		t.Errorf("first payload %s resource %v", got[0].path, res)
	}
}

func checkGeneratedMarks(t *testing.T, got []payload) {
	t.Helper()
	marked := map[string]int{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			want := l.Str(5) == "Describe"
			if l.Has(16) != want || (want && l.Uint(16) != 14) {
				t.Errorf("probe %s %s (kind %d): field 16 present %v, value %d", l.Str(4), l.Str(5), l.Uint(3), l.Has(16), l.Uint(16))
			}
			if want {
				marked[map[uint64]string{1: "method", 2: "branch"}[l.Uint(3)]]++
			}
		}
	}
	if marked["method"] != 1 || marked["branch"] != 2 {
		t.Errorf("marked probes %v, want one method and two branch probes", marked)
	}
}

func checkBranches(t *testing.T, got []payload) {
	t.Helper()
	locs, hits := branchProbesAndHits(got)
	const (
		service = "example.com/basic/shop.Service"
		total   = "example.com/basic/shop/total.go"
	)
	var place, sum pbtest.Msg
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			switch {
			case l.Uint(3) == 1 && l.Str(4) == service && l.Str(5) == "Place":
				place = l
			case l.Uint(3) == 1 && l.Str(4) == total && l.Str(5) == "Total":
				sum = l
			}
		}
	}
	if len(place.Msgs(20)) != 1 || len(sum.Msgs(20)) != 1 {
		t.Fatalf("branch sites: Place %v, Total %v", place.Msgs(20), sum.Msgs(20))
	}
	roles := func(site pbtest.Msg) (out []uint64) {
		for _, o := range site.Msgs(4) {
			out = append(out, o.Uint(2))
		}
		return out
	}
	if r := roles(place.Msgs(20)[0]); !slices.Equal(r, []uint64{1, 2}) {
		t.Errorf("Place if outcome roles %v, want TAKEN then FALL_THROUGH", r)
	}
	if r := roles(sum.Msgs(20)[0]); !slices.Equal(r, []uint64{5}) {
		t.Errorf("Total loop outcome roles %v, want LOOP_BODY", r)
	}
	if place.Msgs(20)[0].Uint(3) != 9 || sum.Msgs(20)[0].Uint(3) != 5 || len(sum.Msgs(20)[0].Msgs(6)) == 0 {
		t.Errorf("sites %v %v", place.Msgs(20)[0], sum.Msgs(20)[0])
	}
	for _, l := range locs {
		if l.Uint(7) == 0 || l.Str(6) == "" || !l.Has(21) || !l.Has(8) {
			t.Errorf("branch probe %v", l)
		}
	}
	wantHits := map[branchKey]int64{
		{service, "Place", 0}:    1,
		{service, "Place", 1}:    0,
		{total, "Total", 0}:      2,
		{service, "Describe", 2}: 0,
		{service, "Describe", 3}: 0,
	}
	for k, want := range wantHits {
		if _, ok := locs[k]; !ok {
			t.Errorf("manifest lacks branch probe %v", k)
		}
		if hits[k] != want {
			t.Errorf("branch %v hits %d, want %d", k, hits[k], want)
		}
	}
	for k := range locs {
		if _, ok := wantHits[k]; !ok && k.class != "example.com/basic/main.go" {
			t.Errorf("unexpected branch probe %v", k)
		}
	}
}

func mapsEqual(a, b map[probeKey]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

var addr = regexp.MustCompile(`0x[0-9a-f]+|\{0x[^}]*\}|goroutine \d+`)

func panicTrace(t *testing.T, dir, bin string) string {
	t.Helper()
	out, err := runIn(dir, []string{"OTHERLODE_ENABLED=false"}, bin, "panic")
	if err == nil {
		t.Fatalf("%s did not panic:\n%s", bin, out)
	}
	return addr.ReplaceAllString(out, "X")
}

func TestStackTracesKeepLines(t *testing.T) {
	for _, trim := range []bool{false, true} {
		t.Run(fmt.Sprintf("trimpath=%v", trim), func(t *testing.T) {
			dir := fixture(t, "basic")
			args := []string{"build", "-o"}
			flags := []string{}
			if trim {
				flags = append(flags, "-trimpath")
			}
			buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, append(append(args, "woven"), append(flags, ".")...)...)
			if out, err := runIn(dir, goEnv(), "go", append(append([]string{"build", "-o", "plain"}, flags...), ".")...); err != nil {
				t.Fatalf("plain build: %v\n%s", err, out)
			}
			woven, plain := panicTrace(t, dir, "./woven"), panicTrace(t, dir, "./plain")
			if woven != plain {
				t.Fatalf("woven trace:\n%s\nplain trace:\n%s", woven, plain)
			}
			if !strings.Contains(woven, "shop/total.go:15") {
				t.Fatalf("trace lacks the panicking line:\n%s", woven)
			}
		})
	}
}

func TestBuildFailsWithoutIncludeRules(t *testing.T) {
	dir := fixture(t, "basic")
	out, err := runIn(dir, goEnv(), toolBin, "build", "-o", "app", ".")
	if err == nil || !strings.Contains(out, "OTHERLODE_INCLUDE_PACKAGES") || !strings.Contains(out, "example.com/basic") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestBuildFailsWithoutRuntimeImport(t *testing.T) {
	dir := fixture(t, "basic")
	main := filepath.Join(dir, "main.go")
	src, _ := os.ReadFile(main)
	os.WriteFile(main, bytes.Replace(src, []byte("\t_ \"go.otherlode.dev/go/otherlode\"\n"), nil, 1), 0o644)
	out, err := runIn(dir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/basic"), toolBin, "build", "-o", "app", ".")
	if err == nil || !strings.Contains(out, `import _ "go.otherlode.dev/go/otherlode"`) {
		t.Fatalf("err %v\n%s", err, out)
	}
}
