package weave

import (
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

// canonSig is the form of a method signature that interface satisfaction
// compares. Identical types give equal strings. Types that differ only in
// struct tags, or in the package of an unexported field, may give equal ones.
func canonSig(name string, pkg *types.Package, sig *types.Signature) string {
	qual := ""
	if !token.IsExported(name) && pkg != nil {
		qual = pkg.Path()
	}
	var params, results []string
	ps := sig.Params()
	for i := 0; i < ps.Len(); i++ {
		t := ps.At(i).Type()
		if sig.Variadic() && i == ps.Len()-1 {
			if s, ok := t.(*types.Slice); ok {
				params = append(params, "..."+canonType(s.Elem()))
				continue
			}
		}
		params = append(params, canonType(t))
	}
	rs := sig.Results()
	for i := 0; i < rs.Len(); i++ {
		results = append(results, canonType(rs.At(i).Type()))
	}
	if sig.TypeParams().Len() > 0 {
		params = append([]string{manifest.TypeParam}, params...)
	}
	return manifest.JoinSig(qual, params, results)
}

func canonType(t types.Type) string {
	var b strings.Builder
	writeCanon(&b, t, 0)
	return b.String()
}

const maxCanonDepth = 24

func writeCanon(b *strings.Builder, t types.Type, depth int) {
	if depth > maxCanonDepth {
		b.WriteString(manifest.TypeParam)
		return
	}
	depth++
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		b.WriteString(types.Typ[t.Kind()].Name())
	case *types.Named:
		if p := t.Obj().Pkg(); p != nil {
			b.WriteString(p.Path())
			b.WriteByte('.')
		}
		b.WriteString(t.Obj().Name())
		if args := t.TypeArgs(); args.Len() > 0 {
			b.WriteByte('[')
			for i := 0; i < args.Len(); i++ {
				if i > 0 {
					b.WriteByte(',')
				}
				writeCanon(b, args.At(i), depth)
			}
			b.WriteByte(']')
		}
	case *types.TypeParam:
		b.WriteString(manifest.TypeParam)
	case *types.Pointer:
		b.WriteByte('*')
		writeCanon(b, t.Elem(), depth)
	case *types.Slice:
		b.WriteString("[]")
		writeCanon(b, t.Elem(), depth)
	case *types.Array:
		b.WriteString("[" + strconv.FormatInt(t.Len(), 10) + "]")
		writeCanon(b, t.Elem(), depth)
	case *types.Map:
		b.WriteString("map[")
		writeCanon(b, t.Key(), depth)
		b.WriteByte(']')
		writeCanon(b, t.Elem(), depth)
	case *types.Chan:
		switch t.Dir() {
		case types.SendOnly:
			b.WriteString("chan<- ")
		case types.RecvOnly:
			b.WriteString("<-chan ")
		default:
			b.WriteString("chan ")
		}
		writeCanon(b, t.Elem(), depth)
	case *types.Signature:
		b.WriteString("func(")
		for i := 0; i < t.Params().Len(); i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			pt := t.Params().At(i).Type()
			if s, ok := pt.(*types.Slice); ok && t.Variadic() && i == t.Params().Len()-1 {
				b.WriteString("...")
				pt = s.Elem()
			}
			writeCanon(b, pt, depth)
		}
		b.WriteString(")(")
		for i := 0; i < t.Results().Len(); i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanon(b, t.Results().At(i).Type(), depth)
		}
		b.WriteByte(')')
	case *types.Struct:
		b.WriteString("struct{")
		for i := 0; i < t.NumFields(); i++ {
			f := t.Field(i)
			if f.Embedded() {
				b.WriteByte('~')
			}
			b.WriteString(f.Name())
			b.WriteByte(' ')
			writeCanon(b, f.Type(), depth)
			b.WriteByte(';')
		}
		b.WriteByte('}')
	case *types.Interface:
		b.WriteString("interface{")
		var ms []string
		for i := 0; i < t.NumMethods(); i++ {
			m := t.Method(i)
			name := m.Name()
			if !token.IsExported(name) && m.Pkg() != nil {
				name = m.Pkg().Path() + "." + name
			}
			ms = append(ms, name+canonSig(m.Name(), m.Pkg(), m.Type().(*types.Signature)))
		}
		slices.Sort(ms)
		b.WriteString(strings.Join(ms, ";"))
		var terms []string
		for i := 0; i < t.NumEmbeddeds(); i++ {
			e := types.Unalias(t.EmbeddedType(i))
			if _, ok := e.Underlying().(*types.Interface); ok {
				if n, ok := e.(*types.Named); !ok || n.Obj().Name() != "comparable" || n.Obj().Pkg() != nil {
					continue
				}
			}
			terms = append(terms, canonType(e))
		}
		slices.Sort(terms)
		b.WriteString("|" + strings.Join(terms, ";"))
		b.WriteByte('}')
	case *types.Union:
		for i := 0; i < t.Len(); i++ {
			if i > 0 {
				b.WriteByte('|')
			}
			if t.Term(i).Tilde() {
				b.WriteByte('~')
			}
			writeCanon(b, t.Term(i).Type(), depth)
		}
	default:
		b.WriteString(manifest.TypeParam)
	}
}
