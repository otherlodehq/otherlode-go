package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func checkEveryHitMethodHasACaller(t *testing.T, got []payload, mainPkg string) {
	t.Helper()
	hits, locs, complete := hitsAfterFirstComplete(got)
	if !complete {
		t.Fatalf("no deltas payload marks the run complete; %d payloads", len(got))
	}
	type target struct{ class, method, descriptor string }
	listed := map[string]map[string]bool{}
	names := map[uint64]string{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			names[l.Uint(1)] = l.Str(4)
		}
		for _, c := range p.msg.Msgs(8) {
			s := listed[names[c.Uint(1)]]
			if s == nil {
				s = map[string]bool{}
				listed[names[c.Uint(1)]] = s
			}
			for _, n := range c.Strs(3) {
				s[n] = true
			}
		}
	}
	direct := map[target]bool{}
	virtual := map[target]bool{}
	for _, l := range locs {
		for _, e := range l.Msgs(14) {
			k := target{e.Str(1), e.Str(2), e.Str(3)}
			switch {
			case e.Uint(4) == 1:
				virtual[k] = true
			case k != target{l.Str(4), l.Str(5), l.Str(6)}:
				direct[k] = true
			}
		}
	}
	checked := 0
	var rows []string
	for k, l := range locs {
		if hits[k] == 0 {
			continue
		}
		lambda := l.Uint(19) == 1
		file := strings.HasSuffix(k.class, ".go")
		if !lambda && file && (k.method == "init" || strings.HasPrefix(k.method, "init.")) {
			continue
		}
		if !lambda && file && k.method == "main" && strings.HasPrefix(k.class, mainPkg+"/") && !strings.Contains(k.class[len(mainPkg)+1:], "/") {
			continue
		}
		checked++
		self := target{k.class, k.method, l.Str(6)}
		reached := direct[self] || l.Has(27)
		for iface := range listed[k.class] {
			reached = reached || virtual[target{iface, k.method, l.Str(6)}]
		}
		if !reached {
			rows = append(rows, fmt.Sprintf("%s %s %s (%d hits)", k.class, k.method, l.Str(6), hits[k]))
		}
	}
	t.Logf("%d hit methods checked of %d method probes", checked, len(locs))
	if checked < 5 {
		t.Errorf("only %d hit methods checked", checked)
	}
	for _, r := range rows {
		t.Errorf("a method that ran has no edge into it and no label: %s", r)
	}
}

func TestEveryMethodTheDemoRunsHasACallerOrALabel(t *testing.T) {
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
	got := slices.Clone(col.got)
	col.mu.Unlock()
	checkEveryHitMethodHasACaller(t, got, "example.com/demo")
}

func TestEveryMethodTheEdgesFixtureRunsHasACallerOrALabel(t *testing.T) {
	dir := fixture(t, "edges")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/edges", "OTHERLODE_EXCLUDE_PACKAGES=example.com/edges/out"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	checkEveryHitMethodHasACaller(t, got, "example.com/edges")
}

func TestEveryMethodTheGenericsFixtureRunsHasACallerOrALabel(t *testing.T) {
	checkEveryHitMethodHasACaller(t, genFixture(t), genMod)
}

func TestEveryMethodTheAdversarialFixtureRunsHasACallerOrALabel(t *testing.T) {
	const mod = "example.com/adversarial"
	dir := fixture(t, "adversarial")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + mod, "OTHERLODE_EXCLUDE_PACKAGES=" + mod + "/dep"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, locs, _ := hitsAfterFirstComplete(got)
	targets := 0
	for k := range locs {
		if strings.HasPrefix(k.class, mod+"/t.") {
			targets++
			if hits[k] == 0 {
				t.Errorf("target %s %s did not run", k.class, k.method)
			}
		}
	}
	if targets < 40 {
		t.Errorf("only %d target methods in package t", targets)
	}
	checkEveryHitMethodHasACaller(t, got, mod)
}
