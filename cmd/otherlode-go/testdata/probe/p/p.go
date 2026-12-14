package p

import "net/http"

func Plain(w http.ResponseWriter, r *http.Request) {}

func Register(mux *http.ServeMux) { mux.HandleFunc("/plain", Plain) }
