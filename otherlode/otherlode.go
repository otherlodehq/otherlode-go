// Package otherlode is the Otherlode runtime for Go. An application built
// with otherlode-go imports it for its side effects from package main:
//
//	import _ "go.otherlode.dev/go/otherlode"
//
// At start it reads its settings from the environment and, if it is
// enabled, reports the counts of the woven packages to the export URL.
package otherlode

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"
	"unsafe"
)

const (
	modulePath  = "go.otherlode.dev/go"
	tableFormat = 3
)

// tableEntry and linkedTable must match the layout of the table that
// otherlode-go generates in package main.
type tableEntry struct {
	path     string
	counters unsafe.Pointer
	manifest *string
}

type linkedTable struct {
	format  int
	include string
	exclude string
	scope   string
	entries []tableEntry
	http    func() unsafe.Pointer
	markers string
	dirs    string
	test    string
	exit    func(func())
}

var table linkedTable

var readBuildInfo = debug.ReadBuildInfo

func init() {
	start(os.Getenv, os.Stderr, os.Args)
}

func start(getenv func(string) string, out *os.File, args []string) (r *run) {
	warn := func(s string) { fmt.Fprintln(out, "otherlode: warning: "+s) }
	fail := func(s string) { fmt.Fprintln(out, "otherlode: error: "+s) }
	defer func() {
		if p := recover(); p != nil {
			fail("starting failed, so the agent is off: " + printable(toString(p)))
			r = nil
		}
	}()
	var mainPath, agentVersion string
	bi, ok := readBuildInfo()
	if ok {
		mainPath = bi.Path
		agentVersion = moduleVersion(bi)
	} else {
		bi = nil
	}
	testPkg := ""
	if table.format == tableFormat {
		testPkg = table.test
	}
	if testPkg != "" && fuzzWorker(args) {
		return nil
	}
	cfg := loadConfig(getenv, mainPath, testPkg, warn)
	if !cfg.enabled {
		return nil
	}
	switch {
	case table.format == 0 && strings.HasSuffix(mainPath, ".test"):
		return nil
	case table.format == 0:
		fail("this binary was not built with otherlode-go, so nothing is counted and the agent is off")
		return nil
	case table.format != tableFormat:
		fail(fmt.Sprintf("this binary was built by an otherlode-go whose table format is %d, not %d, so the agent is off", table.format, tableFormat))
		return nil
	case len(table.entries) == 0:
		fail("no package in this binary is inside the include rules it was built with (" + table.include + "), so the agent is off")
		return nil
	case cfg.refusal != "":
		fail(cfg.refusal + ", so the agent is off")
		return nil
	}
	for _, s := range []struct{ key, built string }{
		{"OTHERLODE_INCLUDE_PACKAGES", table.include},
		{"OTHERLODE_EXCLUDE_PACKAGES", table.exclude},
	} {
		if v, ok := os.LookupEnv(s.key); ok && v != s.built {
			warn(fmt.Sprintf("%s is '%s' here but '%s' when this binary was built; only the build's rules apply", s.key, v, s.built))
		}
	}
	res := resource{
		serviceName:       cfg.serviceName,
		serviceVersion:    cfg.serviceVersion,
		instanceID:        cfg.instanceID,
		environment:       cfg.environment,
		runID:             newUUID(),
		serviceNamespace:  cfg.serviceNamespace,
		testRun:           cfg.testRun,
		agentVersion:      agentVersion,
		flushIntervalSecs: int32(cfg.flushInterval / time.Second),
	}
	s := newHTTPSender(cfg.exportURL, cfg.token, warn)
	r = newRun(&table, res, s.send, func() int64 { return time.Now().UnixMilli() }, warn, bi)
	r.once = s.sendOnce
	r.stopSending = s.stop
	r.quiet = testPkg != "" && strings.TrimSpace(getenv("OTHERLODE_EXPORT_URL")) == ""
	go r.loop(cfg.flushInterval)
	if testPkg != "" && table.exit != nil {
		table.exit(r.exitHook)
	}
	return r
}

func fuzzWorker(args []string) bool {
	for _, a := range args[min(1, len(args)):] {
		switch a {
		case "-test.fuzzworker", "--test.fuzzworker", "-test.fuzzworker=true", "--test.fuzzworker=true":
			return true
		case "--":
			return false
		}
		if !strings.HasPrefix(a, "-") {
			return false
		}
	}
	return false
}
func moduleVersion(bi *debug.BuildInfo) string {
	m := &bi.Main
	if m.Path != modulePath {
		m = nil
		for _, d := range bi.Deps {
			if d.Path == modulePath {
				m = d
				break
			}
		}
	}
	if m == nil {
		return ""
	}
	if m.Replace != nil {
		m = m.Replace
	}
	if m.Version == "(devel)" {
		return ""
	}
	return m.Version
}
