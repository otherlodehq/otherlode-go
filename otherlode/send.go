package otherlode

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.otherlode.dev/go/internal/attach"
)

const (
	deltaPath    = attach.DeltaPath
	manifestPath = attach.ManifestPath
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
	notices        *notices
	ctx            context.Context
	stop           context.CancelFunc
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
	ctx, stop := context.WithCancel(context.Background())
	s := &httpSender{
		ctx:   ctx,
		stop:  stop,
		base:  base,
		token: token,
		client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		maxAttempts:    5,
		initialBackoff: 200 * time.Millisecond,
		maxBackoff:     30 * time.Second,
		maxRetryAfter:  2 * time.Second,
		warn:           warn,
		notices:        newNotices(),
	}
	s.sleep = func(d time.Duration) {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-s.ctx.Done():
		}
	}
	return s
}

func (s *httpSender) sendOnce(path string, body []byte) error {
	once := *s
	once.maxAttempts = 1
	once.ctx = context.Background()
	once.warn = func(string) {}
	return once.send(path, body)
}

// send returns nil only when the receiver answered 202.
func (s *httpSender) send(path string, body []byte) error {
	uri := s.base + path
	backoff := s.initialBackoff
	var last error
	for attempt := 1; attempt <= s.maxAttempts; attempt++ {
		if s.ctx.Err() != nil {
			return &sendError{msg: "sending to " + uri + " stopped"}
		}
		status, reason, retryAfter, err := s.attempt(uri, body)
		switch {
		case err != nil:
			last = &sendError{msg: fmt.Sprintf("sending to %s failed: %v", uri, err)}
		case status == http.StatusAccepted:
			return nil
		case status >= 200 && status < 300:
			return &sendError{msg: fmt.Sprintf("%s answered %d, not 202, so the payload counts as not stored", uri, status)}
		case status < 500 && status != 408 && status != 429:
			return &sendError{msg: fmt.Sprintf("unexpected status %d from %s%s", status, uri, reason), refused: status >= 400 && status < 500}
		default:
			last = &sendError{msg: fmt.Sprintf("unexpected status %d from %s%s", status, uri, reason)}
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

func (s *httpSender) attempt(uri string, body []byte) (int, string, time.Duration, error) {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodPost, uri, bytes.NewReader(body))
	if err != nil {
		return 0, "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, "", 0, err
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		s.notices.report(resp.Header.Values("Otherlode-Notice"), s.warn)
	}
	return resp.StatusCode, refusalReason(resp.Header.Get("Content-Type"), answer), parseRetryAfter(resp.Header.Get("Retry-After")), nil
}

func refusalReason(contentType string, body []byte) string {
	var reason string
	media, _, _ := mime.ParseMediaType(contentType)
	switch media {
	case "application/json":
		_, value, _ := strings.Cut(string(body), `"error":`)
		quoted, err := strconv.QuotedPrefix(strings.TrimSpace(value))
		if err != nil {
			return ""
		}
		reason, _ = strconv.Unquote(quoted)
	case "text/plain":
		reason, _, _ = strings.Cut(strings.TrimSpace(string(body)), "\n")
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return ""
	}
	return ": " + printable(reason)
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
	if t, ok := parseHTTPDate(v); ok {
		if d := time.Until(t); d > 0 {
			return d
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

func parseHTTPDate(v string) (time.Time, bool) {
	p := dateParser{s: v}
	weekday := -1
	if len(v) > 3 && v[3] == ',' {
		weekday = p.word([]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"})
		if weekday < 0 || !p.lit(", ") {
			return time.Time{}, false
		}
	}
	day := p.num(1, 2)
	month := -1
	if p.lit(" ") {
		month = p.word([]string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"})
	}
	if day < 1 || month < 0 || !p.lit(" ") {
		return time.Time{}, false
	}
	year := p.num(4, 4)
	if year < 0 || !p.lit(" ") {
		return time.Time{}, false
	}
	hour := p.num(1, 2)
	if hour < 0 || !p.lit(":") {
		return time.Time{}, false
	}
	minute, second := p.num(2, 2), 0
	if p.lit(":") {
		second = p.num(2, 2)
	}
	if minute < 0 || second < 0 || !p.lit(" ") {
		return time.Time{}, false
	}
	offset, ok := p.zone()
	if !ok || p.s != "" || minute > 59 || second > 59 || hour > 24 || hour == 24 && (minute > 0 || second > 0) {
		return time.Time{}, false
	}
	date := time.Date(year, time.Month(month+1), day, 0, 0, 0, 0, time.FixedZone("", offset))
	if date.Day() != day || weekday >= 0 && int(date.Weekday()) != weekday {
		return time.Time{}, false
	}
	return date.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute + time.Duration(second)*time.Second), true
}

type dateParser struct{ s string }

func (p *dateParser) lit(want string) bool {
	if !strings.HasPrefix(p.s, want) {
		return false
	}
	p.s = p.s[len(want):]
	return true
}

func (p *dateParser) word(words []string) int {
	if len(p.s) < 3 {
		return -1
	}
	for i, w := range words {
		if strings.EqualFold(p.s[:3], w) {
			p.s = p.s[3:]
			return i
		}
	}
	return -1
}

func (p *dateParser) num(minDigits, maxDigits int) int {
	n, v := 0, 0
	for n < maxDigits && n < len(p.s) && p.s[n] >= '0' && p.s[n] <= '9' {
		v = v*10 + int(p.s[n]-'0')
		n++
	}
	if n < minDigits {
		return -1
	}
	p.s = p.s[n:]
	return v
}

func (p *dateParser) zone() (int, bool) {
	if len(p.s) >= 3 && strings.EqualFold(p.s[:3], "gmt") {
		p.s = p.s[3:]
		return 0, true
	}
	if len(p.s) < 5 || (p.s[0] != '+' && p.s[0] != '-') {
		return 0, false
	}
	sign := 1
	if p.s[0] == '-' {
		sign = -1
	}
	p.s = p.s[1:]
	hh, mm := p.num(2, 2), p.num(2, 2)
	if hh < 0 || mm < 0 || mm > 59 || hh*60+mm > 18*60 {
		return 0, false
	}
	return sign * (hh*3600 + mm*60), true
}
