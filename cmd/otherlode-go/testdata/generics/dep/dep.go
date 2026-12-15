package dep

import (
	"fmt"
	"reflect"
)

type Ier interface{ M() }

type Runner interface{ Run() }

func runAny(v any) {
	if m, ok := v.(Ier); ok {
		m.M()
		return
	}
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.Slice {
		for i := 0; i < rv.Len(); i++ {
			runAny(rv.Index(i).Interface())
		}
	}
}

type MBox[X any] struct{ V X }

func (b MBox[X]) Run() { runAny(b.V) }

type Wrap[X any] struct{ V X }

func (w Wrap[X]) M() { runAny(w.V) }

func Take(r Runner) { r.Run() }

func Use[X fmt.Stringer](x X) string { return x.String() }
