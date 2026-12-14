package main

import "net/http"

func n1(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n2(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n3(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n4(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n5(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n6(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n7(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n8(m *http.ServeMux) { m.Handle("/nine", factory()) }
func n9(m *http.ServeMux) { m.Handle("/nine", factory()) }

func nine() {
	for _, n := range []func(*http.ServeMux){n1, n2, n3, n4, n5, n6, n7, n8, n9} {
		m := http.NewServeMux()
		n(m)
		get(m, "/nine")
	}
}
