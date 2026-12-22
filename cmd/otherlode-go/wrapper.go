package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func wrap(sub string, args []string) int {
	chdir, _ := splitChdir(args)
	value, fromEnv, err := goflagsValue(chdir)
	if err != nil {
		return fatalf("go env failed, so GOFLAGS cannot be read: %v", err)
	}
	goflags, err := splitGOFLAGS(value)
	if err != nil {
		return fatalf("GOFLAGS cannot be read: %v", err)
	}
	for i, fields := range [][]string{goflags, args} {
		for _, a := range fields {
			if a == "-toolexec" || a == "--toolexec" || strings.HasPrefix(a, "-toolexec=") || strings.HasPrefix(a, "--toolexec=") {
				source := "the build flags"
				if i == 0 {
					source = "the GOFLAGS that go env -w set"
					if fromEnv {
						source = "GOFLAGS"
					}
				}
				return fatalf("otherlode-go runs the build as its -toolexec tool and cannot run beside another one, such as otelc or Orchestrion; remove %s from %s", a, source)
			}
		}
	}
	if len(loadRules().include) == 0 {
		return fatalf("%s", noRulesMessage())
	}
	if v := strings.TrimSpace(os.Getenv("OTHERLODE_STATIC_BASELINE_ENABLED")); sub == "build" && v != "" && !strings.EqualFold(v, "false") {
		fmt.Fprintf(os.Stderr, "otherlode-go: warning: OTHERLODE_STATIC_BASELINE_ENABLED is '%s', but this release of otherlode-go has no static baseline, so the build links none\n", v)
	}
	self, err := os.Executable()
	if err != nil {
		return fatalf("finding its own executable: %v", err)
	}
	goArgs, err := goArgs(sub, self, args)
	if err != nil {
		return fatalf("%v", err)
	}
	cmd := exec.Command("go", goArgs...)
	cmd.Env = append(os.Environ(), listFlagsEnv+"="+strings.Join(listFlags(args), "\n"), overlayEnv+"="+overlayFlag(goflags, args))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		return fatalf("running go %s: %v", sub, err)
	}
	return 0
}

func goflagsValue(chdir []string) (string, bool, error) {
	fromEnv := os.Getenv("GOFLAGS") != ""
	out, err := exec.Command("go", append(append([]string{"env"}, chdir...), "-json", "GOFLAGS")...).Output()
	var env struct{ GOFLAGS string }
	if err == nil {
		err = json.Unmarshal(out, &env)
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		err = errors.New(strings.TrimSpace(string(ee.Stderr)))
	}
	return env.GOFLAGS, fromEnv, err
}

func splitGOFLAGS(s string) ([]string, error) {
	isSpace := func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }
	var out []string
	s = strings.TrimLeftFunc(s, isSpace)
	for s != "" {
		if q := s[0]; q == '\'' || q == '"' {
			i := strings.IndexByte(s[1:], q) + 1
			if i <= 0 {
				return nil, fmt.Errorf("unterminated %c string", q)
			}
			out, s = append(out, s[1:i]), s[i+1:]
		} else {
			i := strings.IndexFunc(s, isSpace)
			if i < 0 {
				i = len(s)
			}
			out, s = append(out, s[:i]), s[i:]
		}
		s = strings.TrimLeftFunc(s, isSpace)
	}
	return out, nil
}

func overlayFlag(goflags, args []string) string {
	// Never stop at -args: it can be another flag's value, before an -overlay the go command reads.
	flags := append(append([]string{}, goflags...), args...)
	for i, f := range flags {
		if !strings.HasPrefix(f, "-") {
			continue
		}
		a := strings.TrimPrefix(strings.TrimPrefix(f, "-"), "-")
		switch {
		case a == "overlay" && i+1 < len(flags) && flags[i+1] != "":
			return "1"
		case strings.HasPrefix(a, "overlay=") && a != "overlay=":
			return "1"
		}
	}
	return ""
}

// listFlags returns the build flags that change which files and packages a
// build compiles.
func listFlags(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") {
			a = a[1:]
		}
		if a == "-args" || a == "-" {
			break
		}
		for _, f := range []string{"-tags", "-mod", "-modfile"} {
			switch {
			case a == f && i+1 < len(args):
				out = append(out, f+"="+args[i+1])
				i++
			case strings.HasPrefix(a, f+"="):
				out = append(out, a)
			}
		}
		for _, f := range []string{"-race", "-msan", "-asan"} {
			if a == f || strings.HasPrefix(a, f+"=") {
				out = append(out, a)
			}
		}
	}
	return out
}

func noRulesMessage() string {
	msg := includeEnv + " is not set; set it to the comma-separated import paths whose code should be counted"
	if out, err := exec.Command("go", "list", "-m", "-json=false").Output(); err == nil {
		if mod, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); mod != "" {
			msg += ", such as " + includeEnv + "=" + mod
		}
	}
	return msg
}

func goArgs(sub, self string, args []string) ([]string, error) {
	switch {
	case !strings.ContainsAny(self, " \t\n\r") && !strings.HasPrefix(self, "'") && !strings.HasPrefix(self, "\""):
	case !strings.Contains(self, "\""):
		self = "\"" + self + "\""
	case !strings.Contains(self, "'"):
		self = "'" + self + "'"
	default:
		return nil, fmt.Errorf("its own path %s holds both quote characters, which -toolexec cannot pass", self)
	}
	chdir, args := splitChdir(args)
	out := append([]string{sub}, chdir...)
	return append(append(out, "-toolexec="+self+" "+wrappedArg), args...), nil
}

func splitChdir(args []string) (chdir, rest []string) {
	// The go command accepts -C only as the first flag.
	n := 0
	switch {
	case len(args) > 0 && (strings.HasPrefix(args[0], "-C=") || strings.HasPrefix(args[0], "--C=")):
		n = 1
	case len(args) > 1 && (args[0] == "-C" || args[0] == "--C"):
		n = 2
	}
	return args[:n], args[n:]
}
