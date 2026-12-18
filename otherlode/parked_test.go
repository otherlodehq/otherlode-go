package otherlode

import (
	"strings"
	"testing"
)

func TestTheStaticBaselineSettingWarnsThatItIsNotAvailable(t *testing.T) {
	app, _ := startTable(t)
	app.test, app.wrapped = "", true
	testBinary := app
	testBinary.test = "example.com/a"
	noTable := app
	noTable.format = 0
	noEntries := app
	noEntries.entries = nil
	warning := func(v string) string {
		return "otherlode: warning: OTHERLODE_STATIC_BASELINE_ENABLED is '" + v + "', but this release of otherlode-go has no static baseline, so it sends none\n"
	}
	for _, tc := range []struct {
		name    string
		tbl     linkedTable
		env     map[string]string
		printed string
		off     bool
	}{
		{"true", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "true"}, warning("true"), false},
		{"spaces and case", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": " TRUE "}, warning("TRUE"), false},
		{"a bad value", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "maybe"}, warning("maybe"), false},
		{"false", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": " False"}, "", false},
		{"empty", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": ""}, "", false},
		{"unset", app, nil, "", false},
		{"a test binary", testBinary, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "true"}, "", false},
		{"an agent turned off", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "true", "OTHERLODE_ENABLED": "false"}, "", true},
		{"a refused export URL", app, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "true", "OTHERLODE_EXPORT_URL": "ftp://x"}, "", true},
		{"a binary with no table", noTable, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "true"}, "", true},
		{"a table with no entries", noEntries, map[string]string{"OTHERLODE_STATIC_BASELINE_ENABLED": "true"}, "", true},
	} {
		withTable(t, tc.tbl)
		out := quiet(t)
		args := []string{"app"}
		if tc.tbl.test != "" {
			args = []string{"x.test"}
		}
		r := start(env(tc.env), out, args)
		got := printed(t, out)
		if tc.off {
			if r != nil || strings.Contains(got, "STATIC_BASELINE") {
				t.Errorf("%s: run %v, printed %q", tc.name, r, got)
			}
			continue
		}
		if r == nil || got != tc.printed {
			t.Errorf("%s: run %v, printed %q, want %q", tc.name, r, got, tc.printed)
		}
	}
}
