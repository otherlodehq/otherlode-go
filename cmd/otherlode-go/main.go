// Command otherlode-go builds a Go application with Otherlode's probes.
//
// Usage:
//
//	otherlode-go build [build flags] [packages]
//	otherlode-go test [build and test flags] [packages]
//	otherlode-go version
//
// It runs the go command with itself as the -toolexec tool. Set
// OTHERLODE_INCLUDE_PACKAGES to the import paths to count.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

var goCommands = []string{
	"bug", "clean", "doc", "env", "fix", "fmt", "generate", "get", "install", "list", "mod", "run", "telemetry", "tool", "vet", "work",
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "build", "test":
		os.Exit(wrap(os.Args[1], os.Args[2:]))
	case "version":
		fmt.Println("otherlode-go", shownVersion(toolVersion()))
		return
	case "help", "-h", "-help", "--help":
		usage()
	}
	args := os.Args[1:]
	if args[0] == wrappedArg && len(args) > 1 {
		wrapped, args = true, args[1:]
	}
	if !wrapped && (strings.HasPrefix(args[0], "-") || slices.Contains(goCommands, args[0]) || !slices.ContainsFunc(args, filepath.IsAbs)) {
		fmt.Fprintf(os.Stderr, "otherlode-go: %q is not a command of otherlode-go; to run your app, build it and start the binary\n", args[0])
		usage()
	}
	os.Exit(toolexec(args[0], args[1:]))
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: otherlode-go build|test [flags] [packages]\n       otherlode-go version")
	os.Exit(2)
}

func fatalf(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "otherlode-go: "+format+"\n", a...)
	return 1
}

func toolVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return versionOf(bi)
}

func versionOf(bi *debug.BuildInfo) string {
	m := bi.Main
	if m.Replace != nil {
		m = *m.Replace
	}
	// A build from a vendor directory has a version and no sum, as a
	// checkout with VCS stamps does.
	stamped := slices.ContainsFunc(bi.Settings, func(s debug.BuildSetting) bool { return s.Key == "vcs" })
	if m.Version == "(devel)" || m.Sum == "" && stamped {
		return ""
	}
	return m.Version
}

func shownVersion(v string) string {
	if v == "" {
		return "a development build"
	}
	return v
}
