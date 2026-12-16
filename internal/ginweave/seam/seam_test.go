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
		"/files/*path":      "/files/*",
		"/static/*filepath": "/static/*",
		"/a/*":              "/a/*",
		"/api/v1/items/:id": "/api/v1/items/{id}",
		"/Orders":           "/Orders",
		"/a/b.txt":          "/a/b.txt",
		"/{x}":              "/{x}",
		"/a/:":              "/a/{}",
	} {
		if got := otherlodeGinRoute(path, true); got != want {
			t.Errorf("%q: got %q, want %q", path, got, want)
		}
	}
}

func TestAnEscapedColonIsLiteralOnlyWhereTheReleaseReadsIt(t *testing.T) {
	for _, c := range []struct {
		path    string
		escaped bool
		want    string
	}{
		{"/a/\\:verb", true, "/a/:verb"},
		{"/a/\\:verb", false, "/a/\\{verb}"},
		{"/a/b\\c", false, "/a/b\\c"},
	} {
		if got := otherlodeGinRoute(c.path, c.escaped); got != c.want {
			t.Errorf("%q escaped %v: got %q, want %q", c.path, c.escaped, got, c.want)
		}
	}
}
