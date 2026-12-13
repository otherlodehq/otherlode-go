// Package textfmt formats counts as text.
package textfmt

import "strconv"

// Items returns "1 item" or "n items".
func Items(n int) string {
	if n == 1 {
		return "1 item"
	}
	return strconv.Itoa(n) + " items"
}
