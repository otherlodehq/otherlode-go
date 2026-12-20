package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/pbtest"
)

func TestExitCancelsAnInFlightScheduledSendAndTheFinalFlushStillLands(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		flags      []string
	}{
		{"manifest", "/v1/otherlode/manifest", nil},
		{"delta", "/v1/otherlode/deltas", nil},
		{"manifest race", "/v1/otherlode/manifest", []string{"-race"}},
		{"delta race", "/v1/otherlode/deltas", []string{"-race"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var got []payload
			seen := 0
			stalled := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				m, err := pbtest.Parse(b)
				if err != nil {
					w.WriteHeader(400)
					return
				}
				mu.Lock()
				got = append(got, payload{r.URL.Path, m})
				stall := false
				if r.URL.Path == tc.path {
					seen++
					stall = seen == 1
					if stall {
						stalled++
					}
				}
				mu.Unlock()
				if stall {
					select {
					case <-time.After(6 * time.Second):
					case <-r.Context().Done():
					}
				}
				w.WriteHeader(202)
			}))
			defer srv.Close()
			bin := testBin(t, ".", tc.flags...)
			env := trEnv(srv.URL, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "TR_CASE=sleep", "TR_SLEEP_MS=2500", "GORACE=atexit_sleep_ms=0")
			res := runBin(t, bin, env)
			time.Sleep(200 * time.Millisecond)
			mu.Lock()
			snap := append([]payload(nil), got...)
			st := stalled
			mu.Unlock()
			if st != 1 {
				t.Fatalf("no stalled scheduled send: %d", st)
			}
			if res.code != 0 || res.out != "PASS\n" || strings.Contains(res.out, "DATA RACE") {
				t.Fatalf("run %+v", res)
			}
			off := runBin(t, bin, disabled(env))
			if off.code != 0 || off.out != "PASS\n" {
				t.Fatalf("disabled run %+v", off)
			}
			if res.took > off.took+500*time.Millisecond {
				t.Errorf("took %v, off %v", res.took, off.took)
			}
			hits, _, complete := hitsAfterFirstComplete(snap)
			fin := finalFlushes(snap)
			var paths []string
			for _, p := range snap {
				paths = append(paths, p.path)
			}
			t.Logf("took %v payloads %v", res.took, paths)
			if hits[probeKey{"example.com/testrun/lib.go", addProbe}] != 1 || !complete || len(fin) != 1 || fin[0].msg.Uint(8) != 1 {
				t.Fatalf("hits %v complete %v final flushes %d", hits, complete, len(fin))
			}
		})
	}
}
