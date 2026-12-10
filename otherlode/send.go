package otherlode

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	deltaPath    = "/v1/otherlode/deltas"
	manifestPath = "/v1/otherlode/manifest"
)

type sendError struct {
	msg     string
	refused bool
}

func (e *sendError) Error() string { return e.msg }

type httpSender struct {
	base           string
	token          string
	client         *http.Client
	maxAttempts    int
	initialBackoff time.Duration
	maxBackoff     time.Duration
	maxRetryAfter  time.Duration
	sleep          func(time.Duration)
	warn           func(string)
}

func newHTTPSender(base, token string, warn func(string)) *httpSender {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		MaxIdleConns:          2,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	}
	return &httpSender{
		base:  base,
		token: token,
		client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		maxAttempts:    5,
		initialBackoff: 200 * time.Millisecond,
		maxBackoff:     30 * time.Second,
		maxRetryAfter:  2 * time.Second,
		sleep:          time.Sleep,
		warn:           warn,
	}
}

// send returns nil only when the receiver answered 202.
func (s *httpSender) send(path string, body []byte) error {
	uri := s.base + path
	backoff := s.initialBackoff
	var last error
	for attempt := 1; attempt <= s.maxAttempts; attempt++ {
		status, retryAfter, err := s.attempt(uri, body)
		switch {
		case err != nil:
			last = &sendError{msg: fmt.Sprintf("sending to %s failed: %v", uri, err)}
		case status == http.StatusAccepted:
			return nil
		case status >= 200 && status < 300:
			return &sendError{msg: fmt.Sprintf("%s answered %d, not 202, so the payload counts as not stored", uri, status)}
		case status < 500 && status != 408 && status != 429:
			return &sendError{msg: fmt.Sprintf("unexpected status %d from %s", status, uri), refused: status >= 400 && status < 500}
		default:
			last = &sendError{msg: fmt.Sprintf("unexpected status %d from %s", status, uri)}
			if retryAfter > s.maxRetryAfter {
				return last
			}
		}
		if attempt < s.maxAttempts {
			if err == nil && retryAfter > 0 {
				s.sleep(retryAfter)
			} else {
				s.sleep(backoff)
			}
			backoff = min(2*backoff, s.maxBackoff)
		}
	}
	return last
}

func (s *httpSender) attempt(uri string, body []byte) (int, time.Duration, error) {
	req, err := http.NewRequest(http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		for _, n := range resp.Header.Values("Otherlode-Notice") {
			s.warn("notice from the receiver: " + printable(n))
		}
	}
	return resp.StatusCode, parseRetryAfter(resp.Header.Get("Retry-After")), nil
}

var retryAfterDates = []string{
	"Mon, 2 Jan 2006 15:04:05 MST", "Mon, 2 Jan 2006 15:04 MST", "2 Jan 2006 15:04:05 MST", "2 Jan 2006 15:04 MST",
	"Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04 -0700", "2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04 -0700",
}

func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if strings.Trim(v, "0123456789") == "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n > int64(24*time.Hour/time.Second) {
			n = int64(24 * time.Hour / time.Second)
		}
		return time.Duration(n) * time.Second
	}
	for _, layout := range retryAfterDates {
		if t, err := time.Parse(layout, v); err == nil {
			if d := time.Until(t); d > 0 {
				return d
			}
			return 0
		}
	}
	return 0
}

func printable(s string) string {
	if len(s) > 200 {
		s = s[:200]
	}
	b := []byte(s)
	for i, c := range b {
		if c < ' ' || c > '~' {
			b[i] = '?'
		}
	}
	return string(b)
}
