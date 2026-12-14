package p_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/probe/p"
)

func TestRegisterAndServe(t *testing.T) {
	if os.Getenv("PROBE_WAIT") == "" {
		t.Skip("set PROBE_WAIT to wait for a flush")
	}
	mux := http.NewServeMux()
	p.Register(mux)
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/plain", nil))
	time.Sleep(3 * time.Second)
}
