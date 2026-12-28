package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

const (
	includeEnv   = "OTHERLODE_INCLUDE_PACKAGES"
	excludeEnv   = "OTHERLODE_EXCLUDE_PACKAGES"
	listFlagsEnv = "OTHERLODE_GO_LIST_FLAGS"
	overlayEnv   = "OTHERLODE_GO_OVERLAY"
	wrappedArg   = "--otherlode-wrapped"
	modulePath   = "go.otherlode.dev/go"
	runtimePath  = modulePath + "/otherlode"
)

type rules struct {
	rawInclude, rawExclude string
	include, exclude       []string
}

func loadRules() rules {
	r := rules{rawInclude: os.Getenv(includeEnv), rawExclude: os.Getenv(excludeEnv)}
	r.include = splitRules(r.rawInclude)
	r.exclude = splitRules(r.rawExclude)
	return r
}

func splitRules(raw string) []string {
	var out []string
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimRight(strings.TrimSpace(s), "/"); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func under(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// match reports whether path is inside the rules. The module that holds
// the runtime is never inside.
func (r rules) match(path string) bool {
	if under(path, modulePath) {
		return false
	}
	in := false
	for _, p := range r.include {
		if under(path, p) {
			in = true
			break
		}
	}
	return in && !r.excludes(path)
}

func (r rules) excludes(path string) bool {
	return slices.ContainsFunc(r.exclude, func(p string) bool { return under(path, p) })
}

func warnUnmatched(toolPath string, r rules, pkgs []listed) {
	for _, rule := range r.include {
		if slices.ContainsFunc(pkgs, func(p listed) bool { return under(p.path, rule) }) {
			continue
		}
		hint := ""
		switch {
		case strings.ContainsAny(rule, "; \t\n"):
			hint = "; separate the paths with commas"
		case strings.Contains(rule, "..."):
			hint = "; leave out the dots, since a path covers every package below it"
		case strings.HasPrefix(rule, ".") || strings.HasPrefix(rule, "/"):
			hint = "; use the import path in place of a directory"
		default:
			cmd, err := listCommand(toolPath, append([]string{"list"}, listFlagArgs()...), rule+"/...")
			if err != nil {
				continue
			}
			if out, err := cmd.Output(); err != nil || len(out) > 0 {
				continue
			}
		}
		fmt.Fprintf(os.Stderr, "otherlode-go: warning: %s names '%s', which matches no package in this build, so it counts nothing%s\n", includeEnv, strings.Join(strings.Fields(rule), " "), hint)
	}
}

func externalTest(full string) (string, bool) {
	path, rest, ok := strings.Cut(full, " [")
	if !ok {
		return "", false
	}
	tested, ok := strings.CutSuffix(path, "_test")
	if !ok || rest != tested+".test]" {
		return "", false
	}
	return tested, true
}

func (r rules) matchPackage(path string, external bool) bool {
	if external {
		path = strings.TrimSuffix(path, "_test")
	}
	return r.match(path)
}
