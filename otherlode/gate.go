package otherlode

import (
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

const (
	gateSkipped      = "a package or class is skipped"
	gateDropped      = "a class is reported without its call edges"
	gateUnresolved   = "a call edge names a function the manifests do not declare"
	gateUnlabelled   = "an initialiser reference names a function the manifests do not declare"
	gateLinkname     = "a //go:linkname target names no function with a probe"
	gateImporters    = "a package outside the include rules imports one inside them"
	gateOverlay      = "the build used -overlay"
	gateUnwrapped    = "the build did not run through the otherlode-go command"
	gateTestBinary   = "this is a test binary"
	gateReportPassed = "pass"
)

// Test fixtures of the build tool link to gateReport by name.
var gateReport string

type gateReason struct {
	why      string
	packages []string
}

type gate struct {
	pass    bool
	reasons []gateReason
}

func (g gate) String() string {
	if g.pass {
		return gateReportPassed
	}
	return "fail: " + g.failures()
}

func (g gate) failures() string {
	parts := make([]string, len(g.reasons))
	for i, r := range g.reasons {
		parts[i] = r.why
		if len(r.packages) > 0 {
			parts[i] += ": " + strings.Join(r.packages, ", ")
		}
	}
	return strings.Join(parts, "; ")
}

func (g gate) hasReason(why string) bool {
	for _, r := range g.reasons {
		if r.why == why {
			return true
		}
	}
	return false
}

func (r *run) computeGate(t *linkedTable) gate {
	var g gate
	fail := func(why string, packages ...string) { g.reasons = append(g.reasons, gateReason{why, packages}) }
	for _, s := range r.skipped {
		if _, bodyless := manifest.Bodyless(s.reason); !bodyless {
			fail(gateSkipped)
			break
		}
	}
	if r.edges.dropped > 0 {
		fail(gateDropped)
	}
	if r.edges.unresolved > 0 {
		fail(gateUnresolved)
	}
	if r.edges.unlabelled > 0 {
		fail(gateUnlabelled)
	}
	if r.edges.linknameMisses > 0 {
		fail(gateLinkname)
	}
	if importers := splitRules(t.importers); len(importers) > 0 {
		fail(gateImporters, importers...)
	}
	if t.overlay {
		fail(gateOverlay)
	}
	if !t.wrapped {
		fail(gateUnwrapped)
	}
	if t.test != "" {
		fail(gateTestBinary)
	}
	g.pass = len(g.reasons) == 0
	return g
}
