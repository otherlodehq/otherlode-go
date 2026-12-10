package otherlode

import (
	"strings"
	"testing"
	"time"
)

func load(env map[string]string, mainPath string) (config, []string) {
	var logs []string
	c := loadConfig(func(k string) string { return env[k] }, mainPath, func(s string) { logs = append(logs, s) })
	return c, logs
}

func TestDefaults(t *testing.T) {
	c, logs := load(nil, "example.com/shop/cmd/orders-api")
	if !c.enabled || c.serviceName != "orders-api" || c.exportURL != "http://localhost:4319" || c.flushInterval != 60*time.Second ||
		c.token != "" || c.serviceVersion != nil || c.environment != nil || c.serviceNamespace != nil || c.testRun {
		t.Fatalf("config %+v", c)
	}
	if len(c.instanceID) != 36 || len(logs) != 0 {
		t.Fatalf("instance %q logs %q", c.instanceID, logs)
	}
}

func TestServiceNameOrder(t *testing.T) {
	cases := []struct {
		env  map[string]string
		main string
		want string
	}{
		{map[string]string{"OTHERLODE_SERVICE_NAME": "a", "OTEL_SERVICE_NAME": "b", "OTEL_RESOURCE_ATTRIBUTES": "service.name=c"}, "x/d", "a"},
		{map[string]string{"OTEL_SERVICE_NAME": "b", "OTEL_RESOURCE_ATTRIBUTES": "service.name=c"}, "x/d", "b"},
		{map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "service.name=c"}, "x/d", "c"},
		{nil, "x/d", "d"},
		{nil, "orders", "orders"},
		{nil, "", "unknown_service:go"},
		{map[string]string{"OTHERLODE_SERVICE_NAME": "  "}, "x/d", "d"},
		{map[string]string{"OTHERLODE_SERVICE_NAME": ".."}, "x/d", "d"},
	}
	for _, tc := range cases {
		if c, _ := load(tc.env, tc.main); c.serviceName != tc.want {
			t.Errorf("env %v main %q: service %q, want %q", tc.env, tc.main, c.serviceName, tc.want)
		}
	}
}

func TestOtelResourceAttributes(t *testing.T) {
	c, _ := load(map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "service.namespace=shop, service.version=1.2%2C3,deployment.environment=old,deployment.environment.name=prod"}, "x")
	if *c.serviceNamespace != "shop" || *c.serviceVersion != "1.2,3" || *c.environment != "prod" {
		t.Fatalf("config %+v", c)
	}
	c, logs := load(map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "service.name=a,bad"}, "x/d")
	if c.serviceName != "d" || len(logs) != 1 {
		t.Fatalf("service %q logs %q", c.serviceName, logs)
	}
}

func TestTestRunSetsEnvironment(t *testing.T) {
	c, _ := load(map[string]string{"OTHERLODE_TEST_RUN": "TRUE"}, "x")
	if !c.testRun || c.environment == nil || *c.environment != "test" {
		t.Fatalf("config %+v", c)
	}
	c, _ = load(map[string]string{"OTHERLODE_TEST_RUN": "true", "OTHERLODE_ENVIRONMENT": "ci"}, "x")
	if *c.environment != "ci" {
		t.Fatalf("environment %q", *c.environment)
	}
}

func TestEnabledFalseTurnsOff(t *testing.T) {
	if c, _ := load(map[string]string{"OTHERLODE_ENABLED": "false"}, "x"); c.enabled {
		t.Fatal("enabled")
	}
	c, logs := load(map[string]string{"OTHERLODE_ENABLED": "nope"}, "x")
	if !c.enabled || len(logs) != 1 {
		t.Fatalf("enabled %v logs %q", c.enabled, logs)
	}
}

func TestFlushInterval(t *testing.T) {
	for raw, want := range map[string]time.Duration{"1": time.Second, "86400": 86400 * time.Second, "0": 60 * time.Second, "86401": 60 * time.Second, "x": 60 * time.Second} {
		if c, _ := load(map[string]string{"OTHERLODE_FLUSH_INTERVAL_SECONDS": raw}, "x"); c.flushInterval != want {
			t.Errorf("%q: %v", raw, c.flushInterval)
		}
	}
}

func TestExportURLAndTokenRefusals(t *testing.T) {
	refused := []map[string]string{
		{"OTHERLODE_EXPORT_URL": "ftp://host"},
		{"OTHERLODE_EXPORT_URL": "localhost:4319"},
		{"OTHERLODE_EXPORT_URL": "http://user:pw@host"},
		{"OTHERLODE_EXPORT_URL": "http://my_host:4319"},
		{"OTHERLODE_AUTH_TOKEN": "s3cr3t en"},
		{"OTHERLODE_AUTH_TOKEN": "s3cr3t", "OTHERLODE_EXPORT_URL": "http://ingest.otherlode.dev"},
	}
	for _, env := range refused {
		c, logs := load(env, "x")
		if c.refusal == "" || len(logs) != 0 {
			t.Errorf("%v: refusal %q logs %q", env, c.refusal, logs)
		}
		if strings.Contains(c.refusal, "s3cr3t") {
			t.Errorf("refusal prints the token: %q", c.refusal)
		}
	}
	c, _ := load(map[string]string{"OTHERLODE_EXPORT_URL": "https://ingest.otherlode.dev/"}, "x")
	if c.refusal != "" || c.exportURL != "https://ingest.otherlode.dev" {
		t.Fatalf("config %+v", c)
	}
}

func TestTokenWarnings(t *testing.T) {
	_, logs := load(map[string]string{"OTHERLODE_AUTH_TOKEN": "tok"}, "x")
	if len(logs) != 1 || !strings.Contains(logs[0], "http://localhost:4319") {
		t.Fatalf("logs %q", logs)
	}
	_, logs = load(map[string]string{"OTHERLODE_AUTH_TOKEN": "tok", "OTHERLODE_EXPORT_URL": "http://collector:4319"}, "x")
	if len(logs) != 1 || !strings.Contains(logs[0], "unencrypted") {
		t.Fatalf("logs %q", logs)
	}
	_, logs = load(map[string]string{"OTHERLODE_AUTH_TOKEN": "tok", "OTHERLODE_EXPORT_URL": "http://127.0.0.1:4319"}, "x")
	if len(logs) != 0 {
		t.Fatalf("logs %q", logs)
	}
}

func TestIdentityValueLimits(t *testing.T) {
	c, logs := load(map[string]string{"OTHERLODE_SERVICE_VERSION": strings.Repeat("v", 1025), "OTHERLODE_ENVIRONMENT": "a\x00b"}, "x")
	if c.serviceVersion != nil || c.environment != nil || len(logs) != 2 {
		t.Fatalf("config %+v logs %q", c, logs)
	}
}

func TestValuesStayUTF8(t *testing.T) {
	c, _ := load(map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "service.name=caf%E9,deployment.environment=a%20b%zz", "OTHERLODE_SERVICE_NAMESPACE": "x\xffy"}, "x")
	if c.serviceName != "caf�" || *c.environment != "a b%zz" || *c.serviceNamespace != "x�y" {
		t.Fatalf("name %q environment %q namespace %q", c.serviceName, *c.environment, *c.serviceNamespace)
	}
	if c, _ := load(map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "service.name=caf%C3%A9"}, "x"); c.serviceName != "café" {
		t.Fatalf("name %q", c.serviceName)
	}
}

func TestExportURLQueryAndFragmentRefused(t *testing.T) {
	for _, u := range []string{"https://h/base?x=1", "https://h/base?", "https://h/base#frag"} {
		if c, _ := load(map[string]string{"OTHERLODE_EXPORT_URL": u}, "x"); c.refusal == "" {
			t.Errorf("%s accepted", u)
		}
	}
}

func TestIllFormedBytesBecomeOneReplacementEach(t *testing.T) {
	for in, want := range map[string]string{
		"a\xff\xffb":     "a\uFFFD\uFFFDb",
		"a\xe2\x82b":     "a\uFFFDb",
		"a\xe0\x80b":     "a\uFFFD\uFFFDb",
		"a\xf0\x9f\x98":  "a\uFFFD",
		"a\xed\xa0\x80b": "a\uFFFDb",
		"\xed\xa0A":      "\uFFFDA",
		"ok é":           "ok é",
	} {
		if got := validUTF8(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
