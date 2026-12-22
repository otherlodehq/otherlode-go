package manifest

import (
	"strconv"
	"strings"
)

// DropTags returns a type's string without its struct tags.
func DropTags(typ string) string {
	// In a type's string, only a struct tag is quoted, and a space precedes it.
	for {
		i := strings.IndexByte(typ, '"')
		if i < 1 {
			return typ
		}
		tag, err := strconv.QuotedPrefix(typ[i:])
		if err != nil {
			return typ[:i-1]
		}
		typ = typ[:i-1] + typ[i+len(tag):]
	}
}
