package otherlode

import (
	"strings"
	"testing"
	"time"
)

func load(env map[string]string, mainPath string) (config, []string) {
	return loadTest(env, mainPath, "")
}

func loadTest(env map[string]string, mainPath, testPkg string) (config, []string) {
	var logs []string
	c := loadConfig(func(k string) string { return env[k] }, mainPath, testPkg, func(s string) { logs = append(logs, s) })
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

func TestFinalReportSetting(t *testing.T) {
	if c, logs := load(nil, "x"); !c.finalReport || len(logs) != 0 {
		t.Fatalf("default: final report %v logs %q", c.finalReport, logs)
	}
	if c, logs := load(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": "false"}, "x"); c.finalReport || len(logs) != 0 {
		t.Fatalf("false: final report %v logs %q", c.finalReport, logs)
	}
	if c, logs := load(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": " TRUE "}, "x"); !c.finalReport || len(logs) != 0 {
		t.Fatalf("true: final report %v logs %q", c.finalReport, logs)
	}
	c, logs := load(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": "nope"}, "x")
	if !c.finalReport || len(logs) != 1 || !strings.Contains(logs[0], "OTHERLODE_FINAL_REPORT_ENABLED must be true or false, not 'nope'") {
		t.Fatalf("invalid: final report %v logs %q", c.finalReport, logs)
	}
	if c, _ := loadTest(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": "false"}, "x", "example.com/a"); c.finalReport {
		t.Fatal("false in a test binary")
	}
	if c, logs := load(map[string]string{"OTHERLODE_FINAL_REPORT_ENABLED": ""}, "x"); !c.finalReport || len(logs) != 0 {
		t.Fatalf("empty: final report %v logs %q", c.finalReport, logs)
	}
	if c, logs := load(map[string]string{"OTHERLODE_FINAL_FLUSH": "false"}, "x"); !c.finalReport || len(logs) != 0 {
		t.Fatalf("old name: final report %v logs %q", c.finalReport, logs)
	}
	if c, _ := loadTest(map[string]string{"OTHERLODE_FINAL_FLUSH": "false"}, "x", "example.com/a"); !c.finalReport {
		t.Fatal("old name in a test binary")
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

func TestATestBinaryIsATestRunWhateverTheEnvironmentSays(t *testing.T) {
	for _, v := range []string{"", "false", "FALSE", "banana", "true"} {
		c, logs := loadTest(map[string]string{"OTHERLODE_TEST_RUN": v}, "example.com/shop.test", "example.com/shop")
		if !c.testRun || c.environment == nil || *c.environment != "test" || len(logs) != 0 {
			t.Errorf("OTHERLODE_TEST_RUN=%q: test run %v environment %v logs %q", v, c.testRun, c.environment, logs)
		}
	}
	c, _ := loadTest(map[string]string{"OTHERLODE_ENVIRONMENT": "ci"}, "example.com/shop.test", "example.com/shop")
	if *c.environment != "ci" {
		t.Errorf("environment %q", *c.environment)
	}
}

func TestATestBinaryKeepsTheServiceNameItWouldHave(t *testing.T) {
	c, logs := loadTest(nil, "example.com/shop.test", "example.com/shop")
	if c.serviceName != "shop.test" || len(logs) != 0 {
		t.Fatalf("service %q logs %q", c.serviceName, logs)
	}
	c, _ = loadTest(map[string]string{"OTHERLODE_SERVICE_NAME": "shop"}, "example.com/shop.test", "example.com/shop")
	if c.serviceName != "shop" {
		t.Fatalf("service %q", c.serviceName)
	}
}

func TestATestBinaryInstanceIDIsItsPackage(t *testing.T) {
	for _, tc := range []struct {
		pinned, want string
	}{
		{"", "example.com/shop"},
		{"  ", "example.com/shop"},
		{"ci-7", "ci-7/example.com/shop"},
		{" ci-7 ", "ci-7/example.com/shop"},
	} {
		c, logs := loadTest(map[string]string{"OTHERLODE_SERVICE_INSTANCE_ID": tc.pinned}, "example.com/shop.test", "example.com/shop")
		if c.instanceID != tc.want || len(logs) != 0 {
			t.Errorf("pinned %q: instance %q logs %q, want %q", tc.pinned, c.instanceID, logs, tc.want)
		}
	}
}

func TestAPinnedInstanceIDThatLeavesNoRoomForThePackageIsDropped(t *testing.T) {
	pinned := strings.Repeat("a", maxValueBytes-3)
	c, logs := loadTest(map[string]string{"OTHERLODE_SERVICE_INSTANCE_ID": pinned}, "example.com/shop.test", "example.com/shop")
	if c.instanceID != "example.com/shop" || len(logs) != 1 || !strings.Contains(logs[0], "OTHERLODE_SERVICE_INSTANCE_ID") {
		t.Fatalf("instance %q logs %q", c.instanceID, logs)
	}
}

func TestABinaryThatIsNoTestKeepsItsInstanceAndTestRunSettings(t *testing.T) {
	c, _ := load(map[string]string{"OTHERLODE_TEST_RUN": "false", "OTHERLODE_SERVICE_INSTANCE_ID": "i-1"}, "example.com/shop")
	if c.testRun || c.instanceID != "i-1" {
		t.Fatalf("test run %v instance %q", c.testRun, c.instanceID)
	}
}
