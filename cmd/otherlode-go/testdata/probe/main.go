package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	_ "go.otherlode.dev/go/otherlode"
)

func hello(w http.ResponseWriter, r *http.Request) {}

func post(h http.Handler, target string) {
	req := httptest.NewRequest("POST", target, nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://other.example")
	h.ServeHTTP(httptest.NewRecorder(), req)
}

func get(h http.Handler, target string) {
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", target, nil))
}

func main() {
	mux := http.NewServeMux()
	switch os.Args[1] {
	case "bypass":
		mux.HandleFunc("POST /hook", hello)
		cop := http.NewCrossOriginProtection()
		cop.AddInsecureBypassPattern("POST /hook")
		cop.AddInsecureBypassPattern("/bypass-only/")
		h := cop.Handler(mux)
		for range 3 {
			post(h, "/hook")
		}
	case "names":
		names(mux)
		get(mux, "/factory")
		get(mux, "/strip/x")
		get(mux, "/maxbytes")
	case "cap":
		registerAll()
	}
	fmt.Println("ready")
	select {}
}
