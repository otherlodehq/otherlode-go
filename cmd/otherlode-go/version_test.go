package main

import (
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
)

func TestVersionOfASourceBuildIsADevelopmentBuild(t *testing.T) {
	cmd := exec.Command(toolBin, "version")
	cmd.Env = goEnv()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if got, want := strings.TrimSpace(string(out)), "otherlode-go a development build"; got != want {
		t.Errorf("version printed %q, want %q", got, want)
	}
}

func TestTheVersionComesFromTheBuildInfo(t *testing.T) {
	stamped := []debug.BuildSetting{{Key: "GOOS", Value: "linux"}, {Key: "vcs", Value: "git"}}
	for name, c := range map[string]struct {
		main     debug.Module
		settings []debug.BuildSetting
		want     string
	}{
		"from the module cache":              {debug.Module{Version: "v0.1.0", Sum: "h1:x="}, nil, "v0.1.0"},
		"from a vendor directory":            {debug.Module{Version: "v0.1.0"}, nil, "v0.1.0"},
		"from a checkout":                    {debug.Module{Version: "v0.1.1-0.20261228000000-abcdefabcdef+dirty"}, stamped, ""},
		"from a checkout at a tag":           {debug.Module{Version: "v0.1.0"}, stamped, ""},
		"from a checkout without VCS stamps": {debug.Module{Version: "(devel)"}, nil, ""},
		"replaced by a directory":            {debug.Module{Version: "v0.1.0", Replace: &debug.Module{Path: "../otherlode-go", Version: "(devel)"}}, nil, ""},
		"replaced by a release":              {debug.Module{Version: "v0.1.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v0.2.0", Sum: "h1:x="}}, nil, "v0.2.0"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := versionOf(&debug.BuildInfo{Main: c.main, Settings: c.settings}); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestAnApplicationThatVendorsTheToolBuilds(t *testing.T) {
	dir := fixture(t, "basic")
	env := goEnv(append(releaseRuntime(t, dir, "v0.9.9"), "OTHERLODE_INCLUDE_PACKAGES=example.com/basic")...)
	run := func(env []string, name string, args ...string) string {
		t.Helper()
		out, err := runIn(dir, env, name, args...)
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return out
	}
	run(env, "go", "get", "-tool", modulePath+"/cmd/otherlode-go@v0.9.9")
	run(env, "go", "mod", "vendor")
	run(env, "git", "init", "-q")
	run(env, "git", "add", "-A")
	run(env, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "x")
	vendored := append(env, "GOFLAGS=-mod=vendor")
	if got, want := strings.TrimSpace(run(vendored, "go", "tool", "otherlode-go", "version")), "otherlode-go v0.9.9"; got != want {
		t.Errorf("version printed %q, want %q", got, want)
	}
	run(vendored, "go", "tool", "otherlode-go", "build", "-o", "app", ".")
}

func TestAnApplicationThatReplacesTheToolWithADirectoryBuilds(t *testing.T) {
	dir := fixture(t, "basic")
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/basic", "GOFLAGS=-mod=mod")
	for _, args := range [][]string{
		{"mod", "edit", "-tool=" + modulePath + "/cmd/otherlode-go"},
		{"tool", "otherlode-go", "build", "-o", "app", "."},
	} {
		if out, err := runIn(dir, env, "go", args...); err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, out)
		}
	}
}

func TestAnUnknownCommandPrintsTheUsage(t *testing.T) {
	const usage = "usage: otherlode-go build|test [flags] [packages]\n       otherlode-go version\n"
	unknown := func(name string) string {
		return "otherlode-go: \"" + name + "\" is not a command of otherlode-go; to run your app, build it and start the binary\n" + usage
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"run", "."}, unknown("run")},
		{[]string{"vet"}, unknown("vet")},
		{[]string{"run", "/abs/main.go"}, unknown("run")},
		{[]string{"-C", "/abs", "build", "."}, unknown("-C")},
		{[]string{"--help"}, usage},
		{nil, usage},
	} {
		cmd := exec.Command(toolBin, c.args...)
		cmd.Env = goEnv()
		out, err := cmd.CombinedOutput()
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 || string(out) != c.want {
			t.Errorf("%q: %v, printed %q, want %q", c.args, err, out, c.want)
		}
	}
}
