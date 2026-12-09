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
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "build", "test":
		os.Exit(wrap(os.Args[1], os.Args[2:]))
	case "version":
		fmt.Println("otherlode-go", toolVersion())
		return
	}
	if filepath.IsAbs(os.Args[1]) || strings.ContainsRune(os.Args[1], filepath.Separator) {
		os.Exit(toolexec(os.Args[1], os.Args[2:]))
	}
	usage()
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
	if !ok || bi.Main.Sum == "" {
		return ""
	}
	return bi.Main.Version
}

func shownVersion(v string) string {
	if v == "" {
		return "a development build"
	}
	return v
}
