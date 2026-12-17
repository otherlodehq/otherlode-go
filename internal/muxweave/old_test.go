package muxweave

import (
	"strings"
	"testing"
)

func TestAnUnreadMuxReleaseIsStampedWithTheDeclarationThatDiffered(t *testing.T) {
	want := map[string]string{
		"v1.6.2": "the body of type Route in gorilla/mux does not match the one otherlode-go read for " + readRange,
	}
	for _, v := range []string{"v1.2.0", "v1.3.0", "v1.4.0", "v1.5.0", "v1.6.0", "v1.6.1", "v1.6.2"} {
		t.Run(v, func(t *testing.T) {
			res, in := weaveOf(t, v, false, nil)
			t.Logf("%s: %s", v, res.Reason)
			if w, ok := want[v]; ok && res.Reason != w {
				t.Fatalf("reason %q, want %q", res.Reason, w)
			}
			if !strings.HasSuffix(res.Reason, readRange) {
				t.Fatalf("reason %q", res.Reason)
			}
			checkStamp(t, res, in)
		})
	}
}
