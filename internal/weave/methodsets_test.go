package weave

import (
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

func onlyThePackage(path string) bool { return path == edgesPath }

func typeOf(t *testing.T, m *manifest.Package, class string) manifest.Type {
	t.Helper()
	for _, ty := range m.Types {
		if ty.Class == class {
			return ty
		}
	}
	t.Fatalf("no type %s in %+v", class, m.Types)
	return manifest.Type{}
}

func declsOf(ty manifest.Type) map[string]string {
	out := map[string]string{}
	for _, m := range ty.Methods {
		out[m.Name] = m.Decl
	}
	return out
}

func sig(params []string, results ...string) string { return manifest.JoinSig("", params, results) }

const promotionSrc = `package p

type Inner struct{}

func (Inner) Deep()     {}
func (*Inner) PtrDeep() {}

type Mid struct{ Inner }

func (Mid) Own() {}

type Outer struct{ *Mid }

type Outer2 struct{ Outer }

type V struct{}

func (V) ValM()  {}
func (*V) PtrM() {}

type Shadow struct{ Inner }

func (Shadow) Deep() {}

type Named []Inner
`

func TestAMethodSetHoldsPointerAndValueReceiversAndNamesTheDeclaringClass(t *testing.T) {
	m := edgesOf(t, promotionSrc, Options{})
	const in = edgesPath + ".Inner"
	for class, want := range map[string]map[string]string{
		edgesPath + ".Inner":  {"Deep": in, "PtrDeep": in},
		edgesPath + ".V":      {"ValM": edgesPath + ".V", "PtrM": edgesPath + ".V"},
		edgesPath + ".Mid":    {"Own": edgesPath + ".Mid", "Deep": in, "PtrDeep": in},
		edgesPath + ".Outer":  {"Own": edgesPath + ".Mid", "Deep": in, "PtrDeep": in},
		edgesPath + ".Outer2": {"Own": edgesPath + ".Mid", "Deep": in, "PtrDeep": in},
		edgesPath + ".Shadow": {"Deep": edgesPath + ".Shadow", "PtrDeep": in},
	} {
		if got := declsOf(typeOf(t, m, class)); !mapsEqual(got, want) {
			t.Errorf("%s: got %v, want %v", class, got, want)
		}
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestATypeWithNoMethodsHoldsItsReachOnly(t *testing.T) {
	m := edgesOf(t, promotionSrc, Options{})
	if got := typeOf(t, m, edgesPath+".Named"); len(got.Methods) != 0 || !slices.Equal(got.Reach, []string{edgesPath + ".Inner"}) {
		t.Fatalf("got %+v", got)
	}
	if got := typeOf(t, m, edgesPath+".Outer").Reach; !slices.Equal(got, []string{edgesPath + ".Mid"}) {
		t.Fatalf("Outer reaches %q", got)
	}
}

const reachSrc = `package p

import (
	"net/http"
	"sync/atomic"
	"time"
)

type Leaf struct{}

func (Leaf) Run() {}

type Holder struct {
	a  *Leaf
	b  []map[string][2]Leaf
	c  chan *Mid
	d  func(Leaf)
	e  any
	f  time.Time
	g  atomic.Pointer[Gen]
	h  struct{ i Deep }
	r  *http.Request
	rr *Holder
}

type Mid struct{ m Leaf }
type Deep struct{}
type Gen struct{}

type G[E any] struct{ items []E; one Leaf }
`

func TestReachFollowsFieldsElementsAndTypeArgumentsButNotFunctionsOrInterfaces(t *testing.T) {
	m := edgesOf(t, reachSrc, Options{InRules: onlyThePackage})
	got := typeOf(t, m, edgesPath+".Holder").Reach
	want := []string{edgesPath + ".Leaf", edgesPath + ".Mid", edgesPath + ".Deep", edgesPath + ".Gen"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := typeOf(t, m, edgesPath+".G").Reach; !slices.Equal(got, []string{edgesPath + ".Leaf"}) {
		t.Fatalf("G reaches %q", got)
	}
}

const embeddedSrc = `package p

import (
	"io"
	"sync"
)

type I interface{ M() }

type WithIface struct {
	I
	io.Reader
}

type WithMutex struct{ sync.Mutex }

type unexp struct{}

func (unexp) hidden() {}

type Box[E any] struct{ v E }

func (b *Box[E]) Get() E     { return b.v }
func (b *Box[E]) Put(x E)    {}
func (b Box[E]) Len() int    { return 0 }

type Ints struct{ Box[int] }

func local() {
	type L struct{ unexp }
	_ = L{}
	_ = struct{ *Box[string] }{}
}
`

func TestAMethodFromAnEmbeddedInterfaceIsDynamicAndOneOutsideTheRulesHasNoBody(t *testing.T) {
	m := edgesOf(t, embeddedSrc, Options{InRules: onlyThePackage})
	if got := declsOf(typeOf(t, m, edgesPath+".WithIface")); !mapsEqual(got, map[string]string{"M": manifest.DynamicDecl, "Read": manifest.DynamicDecl}) {
		t.Errorf("WithIface: %v", got)
	}
	if got := declsOf(typeOf(t, m, edgesPath+".WithMutex")); !mapsEqual(got, map[string]string{"Lock": "", "Unlock": "", "TryLock": ""}) {
		t.Errorf("WithMutex: %v", got)
	}
}

func TestAMethodOfAGenericTypeNamesItsTypeParameterAndAnInstanceHasTheTypeArgument(t *testing.T) {
	m := edgesOf(t, embeddedSrc, Options{InRules: onlyThePackage})
	byName := map[string]manifest.Method{}
	for _, me := range typeOf(t, m, edgesPath+".Box").Methods {
		byName[me.Name] = me
	}
	if got, want := byName["Get"].Sig, sig(nil, manifest.TypeParam); got != want {
		t.Errorf("Box.Get sig %q, want %q", got, want)
	}
	if got, want := byName["Put"].Sig, sig([]string{manifest.TypeParam}); got != want {
		t.Errorf("Box.Put sig %q, want %q", got, want)
	}
	ints := map[string]manifest.Method{}
	for _, me := range typeOf(t, m, edgesPath+".Ints").Methods {
		ints[me.Name] = me
	}
	if got, want := ints["Get"].Sig, sig(nil, "int"); got != want {
		t.Errorf("Ints.Get sig %q, want %q", got, want)
	}
	if ints["Get"].Decl != edgesPath+".Box" {
		t.Errorf("Ints.Get decl %q", ints["Get"].Decl)
	}
}

func TestLocalAndUnnamedTypesHaveMethodSetsWithoutAClass(t *testing.T) {
	m := edgesOf(t, embeddedSrc, Options{InRules: onlyThePackage})
	var local, unnamed *manifest.Type
	for i, ty := range m.Types {
		if ty.Class != "" {
			continue
		}
		d := declsOf(ty)
		if _, ok := d["hidden"]; ok {
			local = &m.Types[i]
		}
		if _, ok := d["Get"]; ok {
			unnamed = &m.Types[i]
		}
	}
	if local == nil || unnamed == nil {
		t.Fatalf("local %v unnamed %v in %+v", local, unnamed, m.Types)
	}
	if got := declsOf(*unnamed)["Get"]; got != edgesPath+".Box" {
		t.Errorf("unnamed struct: Get declared by %q", got)
	}
}

func TestAnUnexportedMethodIsQualifiedByItsPackage(t *testing.T) {
	m := edgesOf(t, embeddedSrc, Options{InRules: onlyThePackage})
	for _, me := range typeOf(t, m, edgesPath+".unexp").Methods {
		if me.Name == "hidden" {
			if want := manifest.JoinSig(edgesPath, nil, nil); me.Sig != want {
				t.Fatalf("sig %q, want %q", me.Sig, want)
			}
			return
		}
	}
	t.Fatal("no method hidden")
}

const canonSrc = `package p

import (
	"context"
	"io"
)

type Bytes = []byte
type Fn = func(int) string
type Named func(int) string
type Any = interface{}

type I interface {
	M1(Bytes)
	M2(any)
	M3(rune) (int, error)
	M4(Fn)
	M5(interface {
		io.Reader
		Close() error
	})
	M6(int)
	M7(map[string]<-chan Bytes)
	M8(...Any)
	M9(Named)
	M10(Box[int])
	M11(ctx context.Context, p *struct{ A int "a" })
	M12() (a, b byte)
}

type Box[E any] struct{ v E }

type T struct{}

func (T) M1([]uint8)                       {}
func (T) M2(interface{})                   {}
func (T) M3(int32) (n int, err error)      { return }
func (T) M4(func(int) string)              {}
func (T) M5(interface {
	Close() error
	Read([]byte) (int, error)
})                                         {}
func (T) M6(string)                        {}
func (T) M7(map[string]<-chan []byte)      {}
func (T) M8(...interface{})                {}
func (T) M9(func(int) string)              {}
func (T) M10(Box[int])                     {}
func (T) M11(context.Context, *struct{ A int "a" }) {}
func (T) M12() (uint8, uint8)              { return 0, 0 }
`

func TestTheSameTypeSpelledTwoWaysHasOneCanonicalSignature(t *testing.T) {
	m := edgesOf(t, canonSrc, Options{InRules: onlyThePackage})
	impl := map[string]string{}
	for _, me := range typeOf(t, m, edgesPath+".T").Methods {
		impl[me.Name] = me.Sig
	}
	var iface manifest.Interface
	for _, i := range m.Interfaces {
		if i.Class == edgesPath+".I" {
			iface = i
		}
	}
	if len(iface.Methods) != 12 {
		t.Fatalf("interface has %d methods", len(iface.Methods))
	}
	for _, im := range iface.Methods {
		same := impl[im.Name] == im.Sig
		switch im.Name {
		case "M6", "M9":
			if same {
				t.Errorf("%s: different types have one canonical form %q", im.Name, im.Sig)
			}
		default:
			if !same {
				t.Errorf("%s: interface %q, implementer %q", im.Name, im.Sig, impl[im.Name])
			}
		}
	}
}

func TestAnInterfaceMethodKeepsTheDescriptorACallEdgeCarries(t *testing.T) {
	m := edgesOf(t, canonSrc, Options{InRules: onlyThePackage})
	for _, i := range m.Interfaces {
		if i.Class != edgesPath+".I" {
			continue
		}
		for _, me := range i.Methods {
			if me.Name == "M1" && me.Descriptor != "func(example.com/p.Bytes)" {
				t.Errorf("M1 descriptor %q", me.Descriptor)
			}
			if me.Name == "M2" && me.Descriptor != "func(any)" {
				t.Errorf("M2 descriptor %q", me.Descriptor)
			}
		}
	}
}

const ifaceSrc = `package p

import (
	"fmt"
	"io"
)

type Base interface{ Hello() string }

type Outer interface {
	Base
	io.Closer
	Close2() error
}

type Gen[T any] interface{ Get() T }

type Constraint interface{ ~int | ~string }

type WithComparable interface {
	comparable
	M()
}

type Empty interface{}

func use(r io.Reader, s fmt.Stringer, e error) {
	type local interface{ N() }
	var l local
	_ = l
	_, _, _ = r, s, e
}
`

func TestInterfacesAreFlattenedAndOnlyThoseAServerCanNameAreRecorded(t *testing.T) {
	m := edgesOf(t, ifaceSrc, Options{InRules: onlyThePackage})
	got := map[string][]string{}
	for _, i := range m.Interfaces {
		for _, me := range i.Methods {
			got[i.Class] = append(got[i.Class], me.Name+" "+me.Descriptor)
		}
		if len(i.Methods) == 0 {
			got[i.Class] = nil
		}
	}
	want := map[string][]string{
		edgesPath + ".Base":  {"Hello func() string"},
		edgesPath + ".Outer": {"Close func() error", "Close2 func() error", "Hello func() string"},
		"io.Reader":          {"Read func([]byte) (int, error)"},
		"io.Closer":          {"Close func() error"},
		"fmt.Stringer":       {"String func() string"},
		"error":              {"Error func() string"},
	}
	for class, w := range want {
		g, ok := got[class]
		if !ok {
			t.Errorf("no interface %s in %v", class, got)
			continue
		}
		if !slices.Equal(g, w) {
			t.Errorf("%s: got %q, want %q", class, g, w)
		}
	}
	for class := range got {
		if _, ok := want[class]; !ok {
			t.Errorf("unexpected interface %s %q", class, got[class])
		}
	}
	for _, i := range m.Interfaces {
		if strings.Contains(i.Class, "local") {
			t.Errorf("function-local interface recorded: %s", i.Class)
		}
	}
}
