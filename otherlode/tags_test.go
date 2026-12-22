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

func (*genericRouter[T]) Get() {}

func (genericRouter[T]) Value() {}

func TestHandlerNamesOfGenericCodeCarryNoStructTag(t *testing.T) {
	type (
		plain = struct {
			A int `k:"secret"`
		}
		open = struct {
			A int `k:"api.secret[["`
		}
		closed = struct {
			A int `k:"api].secret"`
		}
		reversed = struct {
			A int `k:"a]secret[b"`
		}
		method = struct {
			A int `k:"a]).secret[b"`
		}
	)
	const class = "go.otherlode.dev/go/otherlode.genericRouter"
	n := &namer{index: map[string]map[string]string{class: {"Get": "()", "Value": "()"}}}
	for name, c := range map[string]struct {
		router          any
		fn, get, method func()
	}{
		"plain":    {&genericRouter[plain]{}, genericHandler[plain], (&genericRouter[plain]{}).Get, genericRouter[plain]{}.Value},
		"open":     {&genericRouter[open]{}, genericHandler[open], (&genericRouter[open]{}).Get, genericRouter[open]{}.Value},
		"closed":   {&genericRouter[closed]{}, genericHandler[closed], (&genericRouter[closed]{}).Get, genericRouter[closed]{}.Value},
		"reversed": {&genericRouter[reversed]{}, genericHandler[reversed], (&genericRouter[reversed]{}).Get, genericRouter[reversed]{}.Value},
		"method":   {&genericRouter[method]{}, genericHandler[method], (&genericRouter[method]{}).Get, genericRouter[method]{}.Value},
	} {
		kind, words, _ := nameWords(0, (*[2]unsafe.Pointer)(unsafe.Pointer(&c.router))[0])
		for _, kind := range []int{kind, 3} {
			if got, _, _ := n.handler(kind, words, ""); got != class {
				t.Errorf("%s: type %q, kind %d: class %q", name, words, kind, got)
			}
		}
		for want, f := range map[string]func(){"Get": c.get, "Value": c.method} {
			kind, words, _ := nameWords(reflect.ValueOf(f).Pointer(), nil)
			if got, method, _ := n.handler(kind, words, ""); got != class || method != want {
				t.Errorf("%s: method %q: %q %q", name, words, got, method)
			}
		}
		kind, words, file := nameWords(reflect.ValueOf(c.fn).Pointer(), nil)
		if got, method := n.functionClass(words, file); kind != 1 || !strings.HasSuffix(got, "/tags_test.go") || strings.Contains(method, "secret") {
			t.Errorf("%s: function %q: %q %q", name, words, got, method)
		}
	}
}

func TestFunctionNamesLoseTheirTypeArguments(t *testing.T) {
	for in, want := range map[string]string{
		"Handler":                            "Handler",
		"Handler[...]":                       "Handler",
		"Handler[...].func1":                 "Handler.func1",
		"(*Box[...]).Get":                    "(*Box).Get",
		"(*Box[...]).Map[...]":               "(*Box).Map",
		"(*Box[...]).Map[...].func2":         "(*Box).Map.func2",
		"Box[...].Map[...]":                  "Box.Map",
		"(*Box[...]secret[...]).Get":         "(*Box).Get",
		"(*Box[...]).secret[...]).Get":       "(*Box).Get",
		"Box[...]secret[...].Get":            "Box.Get",
		"Handler[...]).secret[...].func1":    "Handler.func1",
		`(*Box[struct { A "k:\"[\"" }]).Get`: "(*Box).Get",
	} {
		if got := dropTypeArgs(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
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
