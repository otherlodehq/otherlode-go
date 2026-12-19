package otherlode

import (
	"crypto/rand"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultServiceName = "unknown_service:go"
	defaultExportURL   = "http://localhost:4319"
	testRunEnvironment = "test"
	maxValueBytes      = 1024
	maxFlushSeconds    = 86400
)

type config struct {
	enabled           bool
	serviceName       string
	serviceNamespace  *string
	serviceVersion    *string
	instanceID        string
	environment       *string
	exportURL         string
	token             string
	flushInterval     time.Duration
	testRun           bool
	finalReport       bool
	callEdgesRecorded bool
	staticBaseline    string
	refusal           string
}

func loadConfig(getenv func(string) string, mainPath, testPkg string, warn func(string)) config {
	get := func(k string) string { return strings.TrimSpace(getenv(k)) }
	c := config{
		enabled:       parseBool(warn, "OTHERLODE_ENABLED", get("OTHERLODE_ENABLED"), true),
		testRun:       true,
		finalReport:   parseBool(warn, "OTHERLODE_FINAL_REPORT_ENABLED", get("OTHERLODE_FINAL_REPORT_ENABLED"), true),
		flushInterval: parseInterval(warn, get("OTHERLODE_FLUSH_INTERVAL_SECONDS")),
	}
	if testPkg == "" {
		c.testRun = parseBool(warn, "OTHERLODE_TEST_RUN", get("OTHERLODE_TEST_RUN"), false)
		c.callEdgesRecorded = parseBool(warn, "OTHERLODE_CALL_EDGES_RECORDED", get("OTHERLODE_CALL_EDGES_RECORDED"), false)
		if v := get("OTHERLODE_STATIC_BASELINE_ENABLED"); v != "" && !strings.EqualFold(v, "false") {
			c.staticBaseline = v
		}
	}
	attrs := parseAttributes(warn, getenv("OTEL_RESOURCE_ATTRIBUTES"))
	pick := func(check func(func(string), string, string) *string, sources ...[2]string) *string {
		for _, s := range sources {
			if v := check(warn, s[0], s[1]); v != nil {
				return v
			}
		}
		return nil
	}
	c.serviceName = deref(pick(usable,
		[2]string{"OTHERLODE_SERVICE_NAME", get("OTHERLODE_SERVICE_NAME")},
		[2]string{"OTEL_SERVICE_NAME", get("OTEL_SERVICE_NAME")},
		[2]string{"service.name in OTEL_RESOURCE_ATTRIBUTES", attrs["service.name"]},
	))
	if c.serviceName == "" {
		c.serviceName = detectedServiceName(mainPath)
	}
	c.serviceNamespace = pick(usable,
		[2]string{"OTHERLODE_SERVICE_NAMESPACE", get("OTHERLODE_SERVICE_NAMESPACE")},
		[2]string{"service.namespace in OTEL_RESOURCE_ATTRIBUTES", attrs["service.namespace"]},
	)
	c.serviceVersion = pick(withinLimit,
		[2]string{"OTHERLODE_SERVICE_VERSION", get("OTHERLODE_SERVICE_VERSION")},
		[2]string{"service.version in OTEL_RESOURCE_ATTRIBUTES", attrs["service.version"]},
	)
	c.environment = pick(withinLimit,
		[2]string{"OTHERLODE_ENVIRONMENT", get("OTHERLODE_ENVIRONMENT")},
		[2]string{"deployment.environment.name in OTEL_RESOURCE_ATTRIBUTES", attrs["deployment.environment.name"]},
		[2]string{"deployment.environment in OTEL_RESOURCE_ATTRIBUTES", attrs["deployment.environment"]},
	)
	if c.environment == nil && c.testRun {
		env := testRunEnvironment
		c.environment = &env
	}
	c.instanceID = deref(pick(withinLimit, [2]string{"OTHERLODE_SERVICE_INSTANCE_ID", get("OTHERLODE_SERVICE_INSTANCE_ID")}))
	switch {
	case testPkg == "" && c.instanceID == "":
		c.instanceID = newUUID()
	case testPkg != "" && c.instanceID == "":
		c.instanceID = validUTF8(testPkg)
	case testPkg != "":
		if id := c.instanceID + "/" + validUTF8(testPkg); len(id) <= maxValueBytes {
			c.instanceID = id
		} else {
			warn(fmt.Sprintf("ignoring OTHERLODE_SERVICE_INSTANCE_ID, since it and the package path '%s' are longer than %d bytes together", testPkg, maxValueBytes))
			c.instanceID = validUTF8(testPkg)
		}
	}

	rawURL := get("OTHERLODE_EXPORT_URL")
	c.token = get("OTHERLODE_AUTH_TOKEN")
	c.exportURL, c.refusal = parseExportURL(rawURL)
	if c.refusal == "" && c.token != "" {
		c.refusal = tokenRefusal(c.token)
	}
	if c.refusal == "" && c.token != "" {
		u, _ := url.Parse(c.exportURL)
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		switch {
		case u.Scheme == "http" && (host == "otherlode.dev" || strings.HasSuffix(host, ".otherlode.dev")):
			c.refusal = "OTHERLODE_EXPORT_URL must use https for an otherlode.dev host while OTHERLODE_AUTH_TOKEN is set, since the token is an ingest key"
		case rawURL == "":
			warn("OTHERLODE_AUTH_TOKEN is set but OTHERLODE_EXPORT_URL is not, so the token goes to the default " + defaultExportURL)
		case u.Scheme == "http" && !loopback(host):
			warn("OTHERLODE_EXPORT_URL uses plain http, so the auth token is sent unencrypted")
		}
	}
	return c
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func detectedServiceName(mainPath string) string {
	if i := strings.LastIndexByte(mainPath, '/'); i >= 0 {
		mainPath = mainPath[i+1:]
	}
	if mainPath == "" || mainPath == "." || mainPath == ".." {
		return defaultServiceName
	}
	return mainPath
}

func usable(warn func(string), source, v string) *string {
	if v == "." || v == ".." {
		warn(fmt.Sprintf("ignoring '%s' from %s, since no URL path can name a service or namespace '%s'", v, source, v))
		return nil
	}
	return withinLimit(warn, source, v)
}

func withinLimit(warn func(string), source, v string) *string {
	v = validUTF8(v)
	switch {
	case v == "":
		return nil
	case strings.ContainsRune(v, 0):
		warn("ignoring the value from " + source + ", since it holds a NUL character")
		return nil
	case len(v) > maxValueBytes:
		warn(fmt.Sprintf("ignoring the value from %s, since it is longer than %d bytes in UTF-8", source, maxValueBytes))
		return nil
	}
	return &v
}

func parseBool(warn func(string), key, raw string, def bool) bool {
	switch strings.ToLower(raw) {
	case "":
		return def
	case "true":
		return true
	case "false":
		return false
	}
	warn(fmt.Sprintf("%s must be true or false, not '%s', so it stays %t", key, raw, def))
	return def
}

func parseInterval(warn func(string), raw string) time.Duration {
	if raw == "" {
		return 60 * time.Second
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || n > maxFlushSeconds {
		warn(fmt.Sprintf("OTHERLODE_FLUSH_INTERVAL_SECONDS must be a whole number from 1 to %d, so the interval stays 60", maxFlushSeconds))
		return 60 * time.Second
	}
	return time.Duration(n) * time.Second
}

func parseAttributes(warn func(string), raw string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	for _, entry := range strings.Split(raw, ",") {
		pair := strings.TrimSpace(entry)
		if pair == "" {
			continue
		}
		k, v, ok := strings.Cut(pair, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			warn("ignoring all of OTEL_RESOURCE_ATTRIBUTES, since its entry '" + pair + "' is not key=value; no service name, namespace, version or environment is read from it")
			return map[string]string{}
		}
		if v = strings.TrimSpace(percentDecode(strings.TrimSpace(v))); v != "" {
			out[k] = v
		}
	}
	return out
}

func parseExportURL(raw string) (string, string) {
	if raw == "" {
		return defaultExportURL, ""
	}
	trimmed := strings.TrimRight(raw, "/")
	_, rest, _ := strings.Cut(trimmed, "://")
	if strings.Contains(rest, "@") {
		return "", "OTHERLODE_EXPORT_URL must not hold an @ after the scheme, as a user name or password does; set the token with OTHERLODE_AUTH_TOKEN, and write an @ in a path as %40"
	}
	u, err := url.Parse(trimmed)
	if err == nil && strings.Contains(u.Hostname(), "_") {
		return "", fmt.Sprintf("OTHERLODE_EXPORT_URL's host '%s' has an underscore, which a URL host name cannot contain; use a host name or alias without one, or an IP address", u.Hostname())
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", "OTHERLODE_EXPORT_URL must be an absolute http or https URL"
	}
	if u.RawQuery != "" || u.ForceQuery {
		return "", "OTHERLODE_EXPORT_URL must not have a query string"
	}
	if u.Fragment != "" || strings.Contains(trimmed, "#") {
		return "", "OTHERLODE_EXPORT_URL must not have a fragment"
	}
	return trimmed, ""
}

func percentDecode(v string) string {
	if !strings.Contains(v, "%") {
		return v
	}
	out := make([]byte, 0, len(v))
	for i := 0; i < len(v); i++ {
		if v[i] == '%' && i+2 < len(v) {
			if b, err := strconv.ParseUint(v[i+1:i+3], 16, 8); err == nil {
				out = append(out, byte(b))
				i += 2
				continue
			}
		}
		out = append(out, v[i])
	}
	return validUTF8(string(out))
}

func tokenRefusal(token string) string {
	for i := 0; i < len(token); i++ {
		if token[i] < '!' || token[i] > '~' {
			return "OTHERLODE_AUTH_TOKEN holds a character outside visible ASCII (! to ~); set a token of visible ASCII characters only"
		}
	}
	return ""
}

func loopback(host string) bool {
	if host == "localhost" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.To4() != nil && ip.IsLoopback()
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func validUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r != utf8.RuneError || n > 1 {
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		b.WriteRune(utf8.RuneError)
		i += illFormed(s[i:])
	}
	return b.String()
}

func illFormed(s string) int {
	n, lo, hi := 0, byte(0x80), byte(0xBF)
	switch c := s[0]; {
	case c >= 0xC2 && c <= 0xDF:
		n = 2
	case c == 0xE0:
		n, lo = 3, 0xA0
	case c >= 0xE1 && c <= 0xEF:
		n = 3
	case c == 0xF0:
		n, lo = 4, 0x90
	case c == 0xF4:
		n, hi = 4, 0x8F
	case c >= 0xF1 && c <= 0xF3:
		n = 4
	default:
		return 1
	}
	k := 1
	for ; k < n && k < len(s); k++ {
		if s[k] < lo || s[k] > hi {
			break
		}
		lo, hi = 0x80, 0xBF
	}
	return k
}
