package gomod

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEscapePath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"github.com/foo/bar", "github.com/foo/bar"},
		{"github.com/Azure/azure-sdk-for-go", "github.com/!azure/azure-sdk-for-go"},
		{"github.com/BurntSushi/toml", "github.com/!burnt!sushi/toml"},
		{"example.com/a/v2", "example.com/a/v2"},
		{"gopkg.in/yaml.v3", "gopkg.in/yaml.v3"},
		{"example.com/a+b", ""},
		{"github.com/!azure/x", ""},
		{"", ""},
		{"nodot/x", ""},
		{"example.com//x", ""},
		{"example.com/x/", ""},
		{"example.com/é", ""},
		{"example.com/a b", ""},
		{"example.com/CON", ""},
		{"example.com/.hidden", ""},
		{"example.com/x/v1", ""},
		{"-example.com/x", ""},
	}
	for _, tc := range cases {
		got, err := EscapePath(tc.in)
		if tc.want == "" {
			if err == nil {
				t.Errorf("EscapePath(%q) = %q, want an error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("EscapePath(%q) = %q, %v, want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestEscapeVersion(t *testing.T) {
	cases := []struct{ in, want string }{
		{"v1.2.3", "v1.2.3"},
		{"v1.2.3-RC.1", "v1.2.3-!r!c.1"},
		{"v0.0.0-20200101000000-abcdefabcdef", "v0.0.0-20200101000000-abcdefabcdef"},
		{"v2.0.0+incompatible", "v2.0.0+incompatible"},
		{"v1.0.0-!x", ""},
		{"", ""},
		{"v1.0.0/", ""},
		{"a/b", ""},
		{"v1.0.0.", ""},
		{"..", ""},
		{"v1é", ""},
	}
	for _, tc := range cases {
		got, err := EscapeVersion(tc.in)
		if tc.want == "" {
			if err == nil {
				t.Errorf("EscapeVersion(%q) = %q, want an error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("EscapeVersion(%q) = %q, %v, want %q", tc.in, got, err, tc.want)
		}
	}
}

func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '!' && i+1 < len(s) {
			i++
			b.WriteByte(s[i] - 'a' + 'A')
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func TestEscapeMatchesModuleCacheNames(t *testing.T) {
	n := 0
	for _, root := range corpusRoots(t) {
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			if strings.HasPrefix(rel, "cache") || strings.HasPrefix(rel, "golang.org/toolchain") {
				return filepath.SkipDir
			}
			i := strings.LastIndex(d.Name(), "@")
			if i < 0 {
				return nil
			}
			escPath := filepath.ToSlash(filepath.Join(filepath.Dir(rel), d.Name()[:i]))
			if filepath.Dir(rel) == "." {
				escPath = d.Name()[:i]
			}
			escVersion := d.Name()[i+1:]
			gotPath, err := EscapePath(unescape(escPath))
			if err != nil || gotPath != escPath {
				t.Errorf("EscapePath(%q) = %q, %v, want %q", unescape(escPath), gotPath, err, escPath)
			}
			gotVersion, err := EscapeVersion(unescape(escVersion))
			if err != nil || gotVersion != escVersion {
				t.Errorf("EscapeVersion(%q) = %q, %v, want %q", unescape(escVersion), gotVersion, err, escVersion)
			}
			n++
			return filepath.SkipDir
		})
	}
	t.Logf("checked %d module cache directories", n)
	if n == 0 {
		t.Skip("no module cache directories found")
	}
}
