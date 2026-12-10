package otherlode

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu       sync.Mutex
	statuses []int
	headers  []http.Header
	requests []*http.Request
	bodies   [][]byte
	extra    func(w http.ResponseWriter)
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, _ := io.ReadAll(req.Body)
	r.requests = append(r.requests, req)
	r.bodies = append(r.bodies, b)
	i := len(r.requests) - 1
	status := 202
	if i < len(r.statuses) {
		status = r.statuses[i]
	}
	if i < len(r.headers) {
		for k, v := range r.headers[i] {
			w.Header()[k] = v
		}
	}
	w.WriteHeader(status)
}

func testSender(url string) (*httpSender, *[]time.Duration, *[]string) {
	var slept []time.Duration
	var warned []string
	s := newHTTPSender(url, "tok-1", func(m string) { warned = append(warned, m) })
	s.sleep = func(d time.Duration) { slept = append(slept, d) }
	return s, &slept, &warned
}

func TestSendPostsProtobufWithToken(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, _ := testSender(srv.URL)
	if err := s.send("/v1/otherlode/deltas", []byte{1, 2}); err != nil {
		t.Fatal(err)
	}
	r := rec.requests[0]
	if r.Method != "POST" || r.URL.Path != "/v1/otherlode/deltas" || r.Header.Get("Content-Type") != "application/x-protobuf" ||
		r.Header.Get("Authorization") != "Bearer tok-1" || string(rec.bodies[0]) != "\x01\x02" {
		t.Fatalf("request %v %v %v", r.Method, r.URL, r.Header)
	}
}

func TestSendRetriesWithBackoff(t *testing.T) {
	rec := &recorder{statuses: []int{503, 429, 408, 202}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, slept, _ := testSender(srv.URL)
	if err := s.send("/p", nil); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond}
	if len(*slept) != 3 || (*slept)[0] != want[0] || (*slept)[1] != want[1] || (*slept)[2] != want[2] {
		t.Fatalf("slept %v", *slept)
	}
}

func TestSendGivesUpAfterFiveAttempts(t *testing.T) {
	rec := &recorder{statuses: []int{500, 500, 500, 500, 500, 202}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, _ := testSender(srv.URL)
	err := s.send("/p", nil)
	var se *sendError
	if !errors.As(err, &se) || se.refused || len(rec.requests) != 5 {
		t.Fatalf("err %v after %d requests", err, len(rec.requests))
	}
}

func TestSendRefusesOther4xxAtOnce(t *testing.T) {
	rec := &recorder{statuses: []int{400}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, _ := testSender(srv.URL)
	var se *sendError
	if err := s.send("/p", nil); !errors.As(err, &se) || !se.refused || len(rec.requests) != 1 {
		t.Fatalf("err %v", err)
	}
}

func TestSendOther2xxIsNotStoredAndNotRefused(t *testing.T) {
	rec := &recorder{statuses: []int{200}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, _ := testSender(srv.URL)
	var se *sendError
	if err := s.send("/p", nil); !errors.As(err, &se) || se.refused || len(rec.requests) != 1 {
		t.Fatalf("err %v", err)
	}
}

func TestSendRetryAfter(t *testing.T) {
	rec := &recorder{statuses: []int{503, 503}, headers: []http.Header{{"Retry-After": {"1"}}, {"Retry-After": {"3"}}}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, slept, _ := testSender(srv.URL)
	err := s.send("/p", nil)
	if err == nil || len(rec.requests) != 2 || len(*slept) != 1 || (*slept)[0] != time.Second {
		t.Fatalf("err %v requests %d slept %v", err, len(rec.requests), *slept)
	}
}

func TestSendLogsNotices(t *testing.T) {
	rec := &recorder{headers: []http.Header{{"Otherlode-Notice": {"plan-limit\xe9"}}}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, warned := testSender(srv.URL)
	if err := s.send("/p", nil); err != nil {
		t.Fatal(err)
	}
	if len(*warned) != 1 || !strings.Contains((*warned)[0], "plan-limit?") {
		t.Fatalf("warned %q", *warned)
	}
}

func TestSendNetworkErrorRetries(t *testing.T) {
	s, slept, _ := testSender("http://127.0.0.1:1")
	if err := s.send("/p", nil); err == nil || len(*slept) != 4 {
		t.Fatalf("err %v slept %v", err, *slept)
	}
}

func TestSendNeverFollowsRedirects(t *testing.T) {
	target := &recorder{}
	tsrv := httptest.NewServer(target)
	defer tsrv.Close()
	rec := &recorder{statuses: []int{307}, headers: []http.Header{{"Location": {tsrv.URL + "/v1/otherlode/deltas"}}}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, _ := testSender(srv.URL)
	var se *sendError
	if err := s.send("/v1/otherlode/deltas", []byte{1}); !errors.As(err, &se) || se.refused {
		t.Fatalf("err %v", err)
	}
	if len(target.requests) != 0 || len(rec.requests) != 1 {
		t.Fatalf("redirect followed: %d %d", len(target.requests), len(rec.requests))
	}
}

func TestHugeRetryAfterStopsRetrying(t *testing.T) {
	rec := &recorder{statuses: []int{503, 503}, headers: []http.Header{{"Retry-After": {"99999999999999999999999"}}}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, _ := testSender(srv.URL)
	if err := s.send("/p", nil); err == nil || len(rec.requests) != 1 {
		t.Fatalf("err %v requests %d", err, len(rec.requests))
	}
}

func TestRetryAfterReadsOnlyHTTPDates(t *testing.T) {
	if d := parseRetryAfter("Sunday, 06-Nov-94 08:49:37 GMT"); d != 0 {
		t.Fatalf("RFC 850 date read as %v", d)
	}
}

func TestRetryAfterReadsRFC1123Forms(t *testing.T) {
	future := time.Now().Add(time.Hour).UTC()
	for _, layout := range []string{"Mon, 02 Jan 2006 15:04:05 GMT", "Mon, 2 Jan 2006 15:04:05 GMT", "02 Jan 2006 15:04:05 GMT", "Mon, 02 Jan 2006 15:04:05 -0700", "Mon, 02 Jan 2006 15:04 GMT"} {
		if d := parseRetryAfter(future.Format(layout)); d < 50*time.Minute {
			t.Errorf("%s read as %v", layout, d)
		}
	}
}
