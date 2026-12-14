package yaml

import "net/http"

func Handle(w http.ResponseWriter, r *http.Request) {}

type Doc struct{}

func (Doc) ServeHTTP(w http.ResponseWriter, r *http.Request) {}

func Register(mux *http.ServeMux) {
	mux.HandleFunc("/y/func", Handle)
	mux.Handle("/y/struct", Doc{})
}
