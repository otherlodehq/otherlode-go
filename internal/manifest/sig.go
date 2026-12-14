package manifest

import "strings"

const (
	sigQualifier = '\x03'
	sigResults   = '\x01'
	sigSeparator = "\x00"
)

// TypeParam stands for a type parameter inside a canonical signature.
const TypeParam = "?"

// JoinSig builds a canonical signature. Qual is the import path that
// qualifies an unexported method name, and empty for an exported one. A
// variadic final parameter starts with "...".
func JoinSig(qual string, params, results []string) string {
	return qual + string(rune(sigQualifier)) + strings.Join(params, sigSeparator) + string(rune(sigResults)) + strings.Join(results, sigSeparator)
}

// SplitSig is the inverse of JoinSig.
func SplitSig(sig string) (qual string, params, results []string) {
	qual, rest, _ := strings.Cut(sig, string(rune(sigQualifier)))
	ps, rs, _ := strings.Cut(rest, string(rune(sigResults)))
	if ps != "" {
		params = strings.Split(ps, sigSeparator)
	}
	if rs != "" {
		results = strings.Split(rs, sigSeparator)
	}
	return qual, params, results
}

// SigMatch reports whether two canonical signatures can describe the same
// method. They match when equal. A signature that names a type parameter
// matches any other with the same qualifier, parameter count, result count
// and variadic form.
func SigMatch(a, b string) bool {
	if a == b {
		return true
	}
	if !strings.Contains(a, TypeParam) && !strings.Contains(b, TypeParam) {
		return false
	}
	qa, pa, ra := SplitSig(a)
	qb, pb, rb := SplitSig(b)
	if qa != qb || len(pa) != len(pb) || len(ra) != len(rb) {
		return false
	}
	return len(pa) == 0 || strings.HasPrefix(pa[len(pa)-1], "...") == strings.HasPrefix(pb[len(pb)-1], "...")
}
