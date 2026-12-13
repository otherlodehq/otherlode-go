package otherlode

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

type dependency struct {
	id       int32
	module   string
	version  string
	location string
}

type externalClass struct {
	name         string
	dependencyID int32
}

type nothingToProbe struct {
	name       string
	references []string
}

type modules struct {
	deps   []dependency
	byPath map[string]int32
}

func readModules(bi *debug.BuildInfo, scope []string, home string) *modules {
	m := &modules{byPath: map[string]int32{}}
	all := append([]*debug.Module{&bi.Main}, bi.Deps...)
	for _, d := range all {
		if d != nil && d.Path != "" {
			m.byPath[d.Path] = 0
		}
	}
	held := map[string]bool{bi.Main.Path: true, modulePath: true}
	for _, p := range scope {
		if path := m.moduleOf(p); path != "" {
			held[path] = true
		}
	}
	for _, d := range bi.Deps {
		if d == nil || d.Path == "" || held[d.Path] {
			continue
		}
		dep := dependency{id: int32(len(m.deps) + 1), module: d.Path, version: d.Version, location: d.Path + "@" + d.Version}
		if r := d.Replace; r != nil {
			dep.location = d.Path + " => " + replacementLocation(r, home)
			dep.version = ""
			if r.Version != "" && r.Version != "(devel)" {
				dep.version = r.Version
			}
		}
		m.deps = append(m.deps, dep)
		m.byPath[d.Path] = dep.id
	}
	return m
}

func replacementLocation(r *debug.Module, home string) string {
	if r.Version != "" && r.Version != "(devel)" {
		return r.Path + "@" + r.Version
	}
	return homeAsTilde(r.Path, home)
}

func homeAsTilde(dir, home string) string {
	if home == "" {
		return dir
	}
	if vol := filepath.VolumeName(home); home == vol+"/" || home == vol+string(filepath.Separator) {
		return dir
	}
	home = strings.TrimRight(home, "/"+string(filepath.Separator))
	if home == "" {
		return dir
	}
	if dir == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(dir, home); ok && (rest[0] == '/' || rest[0] == filepath.Separator) {
		return "~" + rest
	}
	return dir
}

func (m *modules) moduleOf(path string) string {
	for p := path; p != ""; {
		if _, ok := m.byPath[p]; ok {
			return p
		}
		i := strings.LastIndexByte(p, '/')
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return ""
}

func (m *modules) dependencyOf(path string) int32 {
	if mod := m.moduleOf(path); mod != "" {
		return m.byPath[mod]
	}
	return 0
}

func userHome() string {
	h, _ := os.UserHomeDir()
	return h
}

func (r *run) noteReferences(paths []string) {
	if r.refPaths == nil {
		r.refPaths = map[string]struct{}{}
	}
	for _, p := range paths {
		r.refPaths[p] = struct{}{}
	}
}

func (r *run) addFileReferences(p *manifest.Package) {
	for _, f := range p.FileReferences {
		r.nothing = append(r.nothing, nothingToProbe{name: f.Class, references: f.References})
		r.noteReferences(f.References)
	}
}

func (r *run) setBuild(bi *debug.BuildInfo, scope []string, home string) {
	if bi == nil {
		r.listing, r.listed = false, false
		r.deps, r.externals, r.nothing = nil, nil, nil
		r.warn("the dependency listing is not sent because the binary carries no build info")
		return
	}
	m := readModules(bi, scope, home)
	r.listing, r.deps, r.externals = true, m.deps, nil
	paths := make([]string, 0, len(r.refPaths))
	for p := range r.refPaths {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if id := m.dependencyOf(p); id != 0 {
			r.externals = append(r.externals, externalClass{name: p, dependencyID: id})
		}
	}
	r.fitListing()
}

func (r *run) fitListing() {
	budgetBytes := r.maxBytes - r.baseBytes(!r.skipDone, false)
	budgetElements := r.maxElements - 1
	if !r.skipDone {
		budgetElements -= len(r.skipped)
	}
	dropped := 0
	keep := func(item probeManifest, elements int) bool {
		bytes := len(item.marshal()) - len((&probeManifest{}).marshal())
		if bytes > budgetBytes || elements > budgetElements {
			return false
		}
		budgetBytes, budgetElements = budgetBytes-bytes, budgetElements-elements
		return true
	}
	deps := r.deps[:0:0]
	for _, d := range r.deps {
		if !keep(probeManifest{dependencies: []dependency{d}}, 2) {
			break
		}
		deps = append(deps, d)
	}
	dropped += len(r.deps) - len(deps)
	externals := r.externals[:0:0]
	for _, e := range r.externals {
		if int(e.dependencyID) > len(deps) {
			continue
		}
		if !keep(probeManifest{externals: []externalClass{e}}, 1) {
			break
		}
		externals = append(externals, e)
	}
	dropped += len(r.externals) - len(externals)
	nothing := r.nothing[:0:0]
	for _, n := range r.nothing {
		if !keep(probeManifest{nothing: []nothingToProbe{n}}, 1+len(n.references)) {
			break
		}
		nothing = append(nothing, n)
	}
	dropped += len(r.nothing) - len(nothing)
	r.deps, r.externals, r.nothing = deps, externals, nothing
	r.listed = dropped == 0
	if dropped > 0 {
		r.warn("the dependency listing is incomplete: " + strconv.Itoa(dropped) + " entries are left out because the listing exceeds the ingest limits on encoded bytes or elements")
	}
	r.leadElements = 2*len(deps) + len(externals)
	for _, n := range nothing {
		r.leadElements += 1 + len(n.references)
	}
}
