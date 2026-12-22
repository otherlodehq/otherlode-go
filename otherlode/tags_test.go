package otherlode

import (
	"reflect"
	"strings"
	"testing"
	"unsafe"
)

type taggedRouter struct{}

func (taggedRouter) Route() {}

type genericRouter[T any] struct{}

func (genericRouter[T]) Route() {}

func genericHandler[T any]() {}

func TestAnEcho5RouterTypeNameCarriesNoStructTag(t *testing.T) {
	for _, router := range []any{
		struct {
			taggedRouter
			X int `json:"secret \"quoted\""`
		}{},
		&genericRouter[struct {
			A int `k:"secret"`
		}]{},
	} {
		e := newFakeSeam()
		e.state, e.detail = seamRouter, reflect.TypeOf(router).String()
		sink, clock := &fakeSink{}, int64(1000)
		echo5Run(t, e, nil, sink, &clock).flush()
		d := disabledOf(sink.take()[0])
		if len(d) != 1 {
			t.Fatalf("disabled %v", d)
		}
		if reason := d[0].Str(2); strings.Contains(reason, "secret") || !strings.Contains(reason, "int }") {
			t.Errorf("reason %q", reason)
		}
	}
}

func TestHandlerNamesOfGenericCodeCarryNoStructTag(t *testing.T) {
	type tagged = struct {
		A int `k:"secret"`
	}
	var h any = &genericRouter[tagged]{}
	typ := (*[2]unsafe.Pointer)(unsafe.Pointer(&h))[0]
	words := []struct {
		kind       int
		name, file string
	}{{}, {}}
	words[0].kind, words[0].name, words[0].file = nameWords(0, typ)
	words[1].kind, words[1].name, words[1].file = nameWords(reflect.ValueOf(genericHandler[tagged]).Pointer(), nil)
	if !strings.Contains(words[0].name, "secret") {
		t.Fatalf("the type name has no tag to drop: %q", words[0].name)
	}
	n := &namer{}
	for _, w := range words {
		for _, kind := range []int{w.kind, 3} {
			class, method, _ := n.handler(kind, w.name, w.file)
			if class == "" || strings.Contains(class+method, "secret") {
				t.Errorf("kind %d of %q: %q %q", kind, w.name, class, method)
			}
		}
	}
}

func TestAFailedRegistrationsReasonCarriesNoStructTag(t *testing.T) {
	g := newFakeSeam()
	g.state = seamFailed
	func() {
		defer func() { g.detail = recover().(error).Error() }()
		var router any = struct {
			A int `k:"secret"`
		}{}
		_ = router.(taggedRouter)
	}()
	if !strings.Contains(g.detail, "secret") {
		t.Fatalf("the panic has no tag to drop: %q", g.detail)
	}
	sink, clock := &fakeSink{}, int64(1000)
	ginRun(t, g, nil, sink, &clock).flush()
	d := disabledOf(sink.take()[0])
	if len(d) != 1 {
		t.Fatalf("disabled %v", d)
	}
	if reason := d[0].Str(2); strings.Contains(reason, "secret") || !strings.Contains(reason, "int }, not ") {
		t.Errorf("reason %q", reason)
	}
}
