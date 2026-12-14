package main

import "net/http"

func r1(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r2(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r3(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r4(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r5(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r6(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r7(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r8(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }
func r9(mux *http.ServeMux) { mux.HandleFunc("/cap", hello) }

func registerAll() {
	for _, r := range []func(*http.ServeMux){r1, r2, r3, r4, r5, r6, r7, r8, r9} {
		m := http.NewServeMux()
		r(m)
		get(m, "/cap")
	}
}
