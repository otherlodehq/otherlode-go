package main

import "testing"

func TestRuntimeVersion(t *testing.T) {
	cases := []struct {
		p    listed
		want string
	}{
		{listed{modVer: "v0.1.0"}, "v0.1.0"},
		{listed{modVer: "v0.1.0", replaced: true}, ""},
		{listed{modVer: "v0.1.0", replaced: true, replVer: "v0.2.0"}, "v0.2.0"},
		{listed{mainMod: true}, ""},
	}
	for _, tc := range cases {
		if got := runtimeVersion(tc.p); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.p, got, tc.want)
		}
	}
}
