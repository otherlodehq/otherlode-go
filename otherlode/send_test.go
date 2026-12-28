package otherlode

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestARefusalSaysWhy(t *testing.T) {
	for name, c := range map[string]struct{ contentType, body, want string }{
		"JSON":           {"application/json", `{"error":"this route needs an ingest key"}` + "\n", ": this route needs an ingest key"},
		"plain text":     {"text/plain; charset=utf-8", "unauthorized\nmore", ": unauthorized"},
		"no body":        {"", "", ""},
		"a page":         {"text/html", "<html>no</html>", ""},
		"other JSON":     {"application/json", `{"error":{"code":3}}`, ""},
		"control bytes":  {"application/json", `{"error":"a\u001b[31mb"}`, ": a?[31mb"},
		"a long message": {"text/plain", strings.Repeat("x", 5000), ": " + strings.Repeat("x", 200)},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", c.contentType)
				w.WriteHeader(403)
				io.WriteString(w, c.body)
			}))
			defer srv.Close()
			err := newHTTPSender(srv.URL, "", func(string) {}).send(deltaPath, nil)
			if want := "unexpected status 403 from " + srv.URL + deltaPath + c.want; err == nil || err.Error() != want {
				t.Fatalf("got %v, want %s", err, want)
			}
		})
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

func TestKnownNoticesSayWhatIsNotTrackedAndWhere(t *testing.T) {
	rec := &recorder{headers: []http.Header{{"Otherlode-Notice": {"service-over-cap, environment-not-tracked"}}}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, warned := testSender(srv.URL)
	if err := s.send("/p", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Otherlode stores this service's payloads but does not track the service, because your plan tracks no more services. See https://otherlode.dev/docs/server/scope#your-plan-tracks-a-fixed-number-of-services",
		"Otherlode stores this environment's payloads but does not track the environment, because the service already has as many environments as Otherlode tracks. See https://otherlode.dev/docs/server/scope#a-service-watches-at-most-10-environments",
	}
	if !slices.Equal(*warned, want) {
		t.Fatalf("warned %q", *warned)
	}
}

func TestANoticeIsLoggedAtMostOnceAnHour(t *testing.T) {
	over := http.Header{"Otherlode-Notice": {"service-over-cap"}}
	other := http.Header{"Otherlode-Notice": {"something-new"}}
	rec := &recorder{headers: []http.Header{over, over, other, over, over}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s, _, warned := testSender(srv.URL)
	now := time.Unix(0, 0)
	s.notices.now = func() time.Time { return now }
	for i, step := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {time.Minute, 1}, {0, 2}, {58 * time.Minute, 2}, {time.Minute, 3}} {
		now = now.Add(step.after)
		if err := s.send("/p", nil); err != nil {
			t.Fatal(err)
		}
		if len(*warned) != step.want {
			t.Fatalf("send %d: warned %q, want %d", i, *warned, step.want)
		}
	}
}

func TestNoticesRememberALimitedNumberOfValues(t *testing.T) {
	n := newNotices()
	logged := 0
	for i := range 1000 {
		n.report([]string{fmt.Sprintf("n-%d", i)}, func(string) { logged++ })
	}
	if logged != maxNotices+1 || len(n.last) != maxNotices+1 {
		t.Fatalf("logged %d, remembered %d", logged, len(n.last))
	}
	n.report([]string{"service-over-cap"}, func(string) { logged++ })
	if logged != maxNotices+2 {
		t.Fatal("a known notice was dropped")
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

func TestHTTPDateReadsWhatJavaReads(t *testing.T) {
	want := time.Date(2027, 12, 10, 10, 0, 0, 0, time.UTC)
	for v, at := range map[string]time.Time{
		"Fri, 10 Dec 2027 10:00:00 GMT":   want,
		"fri, 10 dec 2027 10:00:00 gmt":   want,
		"10 Dec 2027 10:00:00 GMT":        want,
		"Fri, 10 Dec 2027 10:00 GMT":      want,
		"Fri, 10 Dec 2027 9:00:00 -0100":  want,
		"Fri, 10 Dec 2027 15:00:00 +0500": want,
		"Thu, 9 Dec 2027 24:00:00 GMT":    want.Add(-10 * time.Hour),
	} {
		if got, ok := parseHTTPDate(v); !ok || !got.Equal(at) {
			t.Errorf("%q: got %v %v", v, got, ok)
		}
	}
	for _, v := range []string{
		"Fri, 10 Dec 2027 10:00:00 EST", "Fri, 10 Dec 2027 10:00:00 UTC", "Fri, 10 Dec 2027 10:00:00 GMT+5",
		"Fri, 10 Dec 2027 10:00:00 +05", "Fri, 10 Dec 2027 10:00:00 +2000", "Mon, 10 Dec 2027 10:00:00 GMT",
		"Fri, 10 Dec 2027 10:00:00.5 GMT", "Fri,  10 Dec 2027 10:00:00 GMT", "Fri, 10  Dec 2027 10:00:00 GMT",
		"Fri, 10 Dec 27 10:00:00 GMT", "Fri, 10 Dec 2027 10:00:00 Z", "31 Feb 2027 10:00:00 GMT",
		"Fri, 10 Dec 2027 10:00:60 GMT", "Fri, 10 Dec 2027 24:00:01 GMT",
	} {
		if got, ok := parseHTTPDate(v); ok {
			t.Errorf("%q read as %v", v, got)
		}
	}
}

func TestStopCutsTheBackoffOfASendInFlight(t *testing.T) {
	rec := &recorder{statuses: []int{503, 503, 503, 503, 503}}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s := newHTTPSender(srv.URL, "", func(string) {})
	done := make(chan error, 1)
	go func() { done <- s.send("/p", nil) }()
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	s.stop()
	if err := <-done; err == nil {
		t.Fatal("the send succeeded")
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the send ended %v after the stop", took)
	}
	if err := s.send("/p", nil); err == nil || len(rec.requests) > 2 {
		t.Fatalf("a stopped sender sent again: %v after %d requests", err, len(rec.requests))
	}
}

func TestStopCancelsARequestWaitingForAnAnswer(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	s := newHTTPSender(srv.URL, "", func(string) {})
	done := make(chan error, 1)
	go func() { done <- s.send("/p", nil) }()
	time.Sleep(100 * time.Millisecond)
	s.stop()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the send succeeded")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the send did not end")
	}
}

func TestSendOnceIgnoresAStop(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	s := newHTTPSender(srv.URL, "", func(string) {})
	s.stop()
	if err := s.sendOnce("/p", nil); err != nil {
		t.Fatal(err)
	}
}
