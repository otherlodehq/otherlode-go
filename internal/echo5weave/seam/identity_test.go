package seam

import "testing"

func TestRouteNormalisation(t *testing.T) {
	for path, want := range map[string]string{
		"/":                 "/",
		"/a":                "/a",
		"/a/":               "/a",
		"/a/:id":            "/a/{id}",
		"/a/:id/":           "/a/{id}",
		"/a/:id/b/:name":    "/a/{id}/b/{name}",
		"/user_:name":       "/user_{name}",
		"/files/*":          "/files/*",
		"/assets*":          "/assets*",
		"/api/v1/items/:id": "/api/v1/items/{id}",
		"/Orders":           "/Orders",
		"/a/b.txt":          "/a/b.txt",
		"/{x}":              "/{x}",
		"/a/:":              "/a/{}",
		"":                  "/",
		"a/:id":             "/a/{id}",
		"/a/\\:verb":        "/a/:verb",
		"/a/b:c":            "/a/b{c}",
		"/a/:x*y":           "/a/{x*y}",
		"/a/*/b":            "/a/*",
		"/a/x*y/z":          "/a/x*",
	} {
		for _, inline := range []bool{false, true} {
			if got := otherlodeEchoRoute(path, inline); got != want {
				t.Errorf("%q inline=%v: got %q, want %q", path, inline, got, want)
			}
		}
	}
}

func TestAnInlineVerbSplitsAParameterNameOnlyWhereTheReleaseReadsIt(t *testing.T) {
	for _, c := range []struct {
		path   string
		inline bool
		want   string
	}{
		{"/a/:name\\:verb", false, "/a/{name\\:verb}"},
		{"/a/:name\\:verb", true, "/a/{name}:verb"},
		{"/a/:x\\:y\\:z", false, "/a/{x\\:y\\:z}"},
		{"/a/:x\\:y\\:z", true, "/a/{x}:y:z"},
		{"/a/:x\\:y/b", false, "/a/{x\\:y}/b"},
		{"/a/:x\\:y/b", true, "/a/{x}:y/b"},
		{"/a/:x\\:y*z", false, "/a/{x\\:y*z}"},
		{"/a/:x\\:y*z", true, "/a/{x\\:y*z}"},
		{"/a/:x\\:y:z", true, "/a/{x\\:y:z}"},
		{"/a/:x*y\\:z", true, "/a/{x*y\\:z}"},
	} {
		if got := otherlodeEchoRoute(c.path, c.inline); got != c.want {
			t.Errorf("%q inline=%v: got %q, want %q", c.path, c.inline, got, c.want)
		}
	}
}
