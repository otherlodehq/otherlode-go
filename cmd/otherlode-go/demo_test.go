package main

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/pbtest"
)

func demoCopy(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "demo")
	if err := os.CopyFS(dst, os.DirFS(filepath.Join(repoRoot, "demo"))); err != nil {
		t.Fatal(err)
	}
	mod := filepath.Join(dst, "go.mod")
	src, err := os.ReadFile(mod)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^replace go\.otherlode\.dev/go => .*$`)
	if !re.Match(src) {
		t.Fatalf("demo go.mod has no replace line:\n%s", src)
	}
	out := re.ReplaceAllLiteral(src, []byte("replace go.otherlode.dev/go => "+repoRoot))
	if err := os.WriteFile(mod, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestDemoEndToEnd(t *testing.T) {
	dir := demoCopy(t)
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/demo"}, "build", "-o", "app", ".")
	col, url := newCollector(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "app"))
	cmd.Env = appEnv(url)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("demo did not exit 0 within 30s: %v\n%s", err, out)
	}

	col.mu.Lock()
	got := append([]payload(nil), col.got...)
	col.mu.Unlock()
	hits, locs, complete := hitsAfterFirstComplete(got)
	if !complete {
		t.Fatalf("no deltas payload marks the run complete; %d payloads", len(got))
	}

	const (
		main  = "example.com/demo/main.go"
		shop  = "example.com/demo/shop"
		store = "example.com/demo/store"
	)
	called := []probeKey{
		{main, "main"},
		{main, "catalogHandler"},
		{main, "orderHandler"},
		{main, "main.func1"},
		{shop + ".Catalog", "Add"},
		{shop + ".Catalog", "Len"},
		{shop + "/pricing.go", "Total"},
		{shop + ".Catalog", "Price"},
		{store + "/keys.go", "Keys[...]"},
		{store + "/keys.go", "Keys[...].func1"},
		{main, "flushInterval"},
		{shop + "/catalog.go", "NewCatalog"},
		{shop + ".Catalog", "Price.func1"},
	}
	never := []probeKey{
		{main, "refundHandler"},
		{main, "main.func2"},
		{shop + ".Catalog", "Remove"},
		{shop + ".Catalog", "Names"},
		{shop + ".Audit", "Record"},
		{shop + ".Audit", "Entries"},
		{shop + "/pricing.go", "Discount"},
		{shop + "/pricing.go", "Refund"},
		{shop + ".Catalog", "Pick"},
		{shop + "/client_gen.go", "NewClient"},
	}
	for _, k := range called {
		if _, ok := locs[k]; !ok {
			t.Errorf("manifest lacks %v (have %v)", k, locs)
		} else if hits[k] == 0 {
			t.Errorf("%v has no hits", k)
		}
	}
	for _, k := range never {
		if _, ok := locs[k]; !ok {
			t.Errorf("manifest lacks %v (have %v)", k, locs)
		} else if hits[k] != 0 {
			t.Errorf("%v has %d hits, want none", k, hits[k])
		}
	}
	if n := hits[probeKey{main, "catalogHandler"}]; n != 3 {
		t.Errorf("catalogHandler has %d hits, want 3 (the last request's flush is missing)", n)
	}

	for _, p := range got {
		r := p.msg.Msg(1)
		if p.path == "/v1/otherlode/manifest" {
			r = p.msg.Msg(14)
		}
		if r.Uint(12) != 2 {
			t.Errorf("%s platform %d, want 2", p.path, r.Uint(12))
		}
	}
	names := map[uint64]string{}
	for _, p := range got {
		if p.path == "/v1/otherlode/manifest" {
			for _, l := range p.msg.Msgs(3) {
				names[l.Uint(1)] = l.Str(4)
			}
		}
	}
	classes := 0
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, c := range p.msg.Msgs(8) {
			classes++
			name := names[c.Uint(1)]
			want := uint64(1)
			if strings.HasSuffix(name, ".go") {
				want = 2
			}
			if name == "" || c.Uint(8) != want {
				t.Errorf("class %q go kind %d, want %d", name, c.Uint(8), want)
			}
		}
	}
	if classes == 0 {
		t.Error("no class locations")
	}
	checkDemoBranches(t, got)
	checkDemoGenerated(t, got)
	checkDemoPackages(t, got)
	checkDemoDependencies(t, got)
}

func checkDemoDependencies(t *testing.T, got []payload) {
	t.Helper()
	const goModule, buildInfo = 4, 3
	locations, ids, mapped, referenced := map[string]string{}, map[uint64]string{}, map[string]string{}, map[string]bool{}
	listed := false
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		listed = listed || p.msg.Uint(15) == 1
		for _, d := range p.msg.Msgs(10) {
			ident := d.Msgs(2)
			if len(ident) != 1 || ident[0].Str(1) != "" || ident[0].Str(3) != "" || d.Uint(3) != goModule || d.Uint(5) != buildInfo {
				t.Errorf("dependency %v", d)
				continue
			}
			locations[ident[0].Str(2)] = d.Str(4)
			ids[d.Uint(1)] = ident[0].Str(2)
		}
		for _, e := range p.msg.Msgs(12) {
			mapped[e.Str(1)] = ids[e.Uint(2)]
		}
		for _, l := range p.msg.Msgs(3) {
			for _, r := range l.Strs(17) {
				referenced[l.Str(5)+" "+r] = true
			}
		}
	}
	want := map[string]string{}
	for _, m := range []string{"ledger", "textfmt", "units", "wire"} {
		want["example.com/"+m] = "example.com/" + m + " => ./deps/" + m
	}
	if !listed || !maps.Equal(locations, want) {
		t.Errorf("listed %v, locations %v, want %v", listed, locations, want)
	}
	wantMapped := map[string]string{"example.com/ledger": "example.com/ledger", "example.com/textfmt": "example.com/textfmt", "example.com/wire": "example.com/wire"}
	if !maps.Equal(mapped, wantMapped) {
		t.Errorf("mappings %v, want %v", mapped, wantMapped)
	}
	for _, r := range []string{"refundHandler example.com/ledger", "catalogHandler example.com/textfmt", "NewClient example.com/wire"} {
		if !referenced[r] {
			t.Errorf("no probe of %s", r)
		}
	}
}

type demoOutcome struct {
	role    uint64
	ran     bool
	routine uint64
}

func checkDemoBranches(t *testing.T, got []payload) {
	t.Helper()
	const (
		taken, fallThrough, caseRole, defaultRole, loopBody = 1, 2, 3, 4, 5
		errorReturn                                         = 4
		pricing                                             = "example.com/demo/shop/pricing.go"
	)
	want := map[string][]demoOutcome{
		"Total":    {{taken, true, 0}, {fallThrough, false, 0}},
		"Shipping": {{caseRole, false, 0}, {caseRole, true, 0}, {defaultRole, false, 0}},
		"Describe": {{caseRole, true, 0}, {caseRole, false, 0}, {defaultRole, false, 0}},
		"Coupons":  {{loopBody, false, 0}},
		"Lines":    {{loopBody, true, 0}},
		"Wait":     {{caseRole, true, 0}, {caseRole, false, 0}},
		"ParseQty": {{taken, true, 0}, {fallThrough, false, errorReturn}},
	}
	_, hits := branchProbesAndHits(got)
	sites := map[string][]pbtest.Msg{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			if l.Uint(3) == 1 && l.Str(4) == pricing {
				sites[l.Str(5)] = l.Msgs(20)
			}
		}
	}
	for method, outcomes := range want {
		if len(sites[method]) != 1 {
			t.Errorf("%s has %d branch sites, want 1", method, len(sites[method]))
			continue
		}
		var have []demoOutcome
		for _, o := range sites[method][0].Msgs(4) {
			have = append(have, demoOutcome{o.Uint(2), hits[branchKey{pricing, method, o.Int(1)}] > 0, o.Uint(7)})
		}
		if !slices.Equal(have, outcomes) {
			t.Errorf("%s outcomes = %v, want %v", method, have, outcomes)
		}
	}
}

func checkDemoGenerated(t *testing.T, got []payload) {
	t.Helper()
	const (
		kindMethod, kindBranch = 1, 2
		goGeneratedFile        = 14
		shop                   = "example.com/demo/shop"
	)
	tier := probeKey{shop + ".Tier", "String"}
	channel := probeKey{shop + ".Channel", "String"}
	client := probeKey{shop + "/client_gen.go", "NewClient"}
	marked := map[uint64]map[probeKey]int{kindMethod: {}, kindBranch: {}}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			kind := l.Uint(3)
			if kind != kindMethod && kind != kindBranch {
				continue
			}
			k := probeKey{l.Str(4), l.Str(5)}
			if k == tier || k == channel || k == client {
				marked[kind][k]++
				if !l.Has(16) || l.Uint(16) != goGeneratedFile {
					t.Errorf("generated probe %v (kind %d) has mark %d, want GO_GENERATED_FILE", k, kind, l.Uint(16))
				}
			} else if l.Has(16) {
				t.Errorf("hand-written probe %v (kind %d) has mark %d, want none", k, kind, l.Uint(16))
			}
		}
	}
	for _, k := range []probeKey{tier, channel} {
		if marked[kindMethod][k] != 1 || marked[kindBranch][k] != 2 {
			t.Errorf("%v has %d method and %d branch probes, want 1 and 2", k, marked[kindMethod][k], marked[kindBranch][k])
		}
	}
	if marked[kindMethod][client] != 1 || marked[kindBranch][client] != 0 {
		t.Errorf("%v has %d method and %d branch probes, want 1 and 0", client, marked[kindMethod][client], marked[kindBranch][client])
	}
	hits, _, _ := hitsAfterFirstComplete(got)
	if hits[tier] == 0 {
		t.Errorf("%v has no hits", tier)
	}
	if hits[channel] != 0 {
		t.Errorf("%v has %d hits, want none", channel, hits[channel])
	}
}

func checkDemoPackages(t *testing.T, got []payload) {
	t.Helper()
	const catalog = "example.com/demo/shop.Catalog"
	names := map[uint64]string{}
	for _, p := range got {
		if p.path == "/v1/otherlode/manifest" {
			for _, l := range p.msg.Msgs(3) {
				names[l.Uint(1)] = l.Str(4)
			}
		}
	}
	var have []string
	found := false
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, c := range p.msg.Msgs(8) {
			if names[c.Uint(1)] != catalog {
				continue
			}
			found = true
			for _, pkg := range c.Msgs(9) {
				have = append(have, pkg.Str(1)+" "+pkg.Str(2))
			}
		}
	}
	want := []string{"example.com/demo/shop shop", "math/rand/v2 rand"}
	if !found || !slices.Equal(have, want) {
		t.Errorf("%s packages = %q, want %q", catalog, have, want)
	}
}
