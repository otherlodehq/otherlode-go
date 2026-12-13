// Package wire is a stand-in for a generated client's runtime library.
package wire

// Conn is a connection to a remote service.
type Conn struct{ Target string }

// Dial returns a connection to target.
func Dial(target string) *Conn {
	return &Conn{Target: target}
}
