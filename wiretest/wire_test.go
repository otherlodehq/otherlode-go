// Package wiretest checks the runtime's payloads against the published wire
// bindings and the collector's ingest handler. It is a module of its own so
// the agent's module keeps no dependency outside the standard library.
package wiretest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	pb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"
	"go.otherlode.dev/collector/ingest"
	"go.otherlode.dev/go/internal/wiredec"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type rawPayload struct {
	path string
	body []byte
}

type sink struct {
	mu        sync.Mutex
	manifests []*pb.ProbeManifest
	batches   []*pb.DeltaBatch
	raws      []rawPayload
	note      chan struct{}
}

func (s *sink) AcceptDeltaBatch(_ context.Context, b *pb.DeltaBatch) ([]ingest.Notice, error) {
	s.mu.Lock()
	s.batches = append(s.batches, proto.Clone(b).(*pb.DeltaBatch))
	s.mu.Unlock()
	s.note <- struct{}{}
	return nil, nil
}

func (s *sink) AcceptManifest(_ context.Context, m *pb.ProbeManifest) ([]ingest.Notice, error) {
	s.mu.Lock()
	s.manifests = append(s.manifests, proto.Clone(m).(*pb.ProbeManifest))
	s.mu.Unlock()
	s.note <- struct{}{}
	return nil, nil
}

func (s *sink) AcceptStaticBaseline(context.Context, *pb.StaticBaseline) ([]ingest.Notice, error) {
	return nil, fmt.Errorf("unexpected static baseline")
}

func (s *sink) AcceptClassListing(context.Context, *pb.ClassListing) ([]ingest.Notice, error) {
	return nil, fmt.Errorf("unexpected class listing")
}

func unknownIn(m protoreflect.Message) bool {
	if len(m.GetUnknown()) > 0 {
		return true
	}
	found := false
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsList() && fd.Message() != nil:
			for i := 0; i < v.List().Len() && !found; i++ {
				found = unknownIn(v.List().Get(i).Message())
			}
		case !fd.IsList() && !fd.IsMap() && fd.Message() != nil:
			found = unknownIn(v.Message())
		}
		return !found
	})
	return found
}

func goEnv(work string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "OTHERLODE_") || strings.HasPrefix(k, "OTEL_") || (strings.HasPrefix(k, "GO") && k != "GOPATH" && k != "GOMODCACHE" && k != "GOROOT") {
			continue
		}
		env = append(env, kv)
	}
	return append(append(env, "GOTOOLCHAIN="+runtime.Version(), "GOCACHE="+filepath.Join(work, "gocache"), "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=mod"), extra...)
}

func run(t *testing.T, dir string, env []string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

type collected struct {
	*sink
	statuses []int
}

// runFixture builds the named fixture with the agent, runs it against the
// collector's ingest handler and returns once a manifest and the first
// batches have arrived. It fails the test on any ingest answer but 202.
func runFixture(t *testing.T, name, include string, batches int) *collected {
	return runFixtureEnv(t, name, include, batches)
}

func runFixtureEnv(t *testing.T, name, include string, batches int, extraEnv ...string) *collected {
	work := t.TempDir()
	root, _ := filepath.Abs("..")
	tool := filepath.Join(work, "otherlode-go")
	run(t, filepath.Join(root, "cmd", "otherlode-go"), goEnv(work), "go", "build", "-o", tool, ".")
	app := filepath.Join(work, name)
	if err := os.CopyFS(app, os.DirFS(fixtureDir(root, name))); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(filepath.Join(app, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
	fmt.Fprintf(f, "\nreplace go.otherlode.dev/go => %s\n", root)
	f.Close()
	run(t, app, goEnv(work, "OTHERLODE_INCLUDE_PACKAGES="+include), tool, "build", "-o", "app", ".")

	s, srv, statuses := ingestServer(t)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, filepath.Join(app, "app"))
	cmd.Env = []string{"OTHERLODE_EXPORT_URL=" + srv.URL, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "OTHERLODE_SERVICE_INSTANCE_ID=i-1", "OTHERLODE_ENVIRONMENT=ci"}
	cmd.Env = append(cmd.Env, extraEnv...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()

	deadline := time.After(20 * time.Second)
	for {
		s.mu.Lock()
		done := len(s.manifests) > 0 && len(s.batches) >= batches
		s.mu.Unlock()
		if done {
			break
		}
		select {
		case <-s.note:
		case <-deadline:
			t.Fatal("timed out waiting for payloads")
		}
	}
	cancel()
	cmd.Wait()

	return &collected{sink: s, statuses: acceptedAll(t, statuses)}
}

func ingestServer(t *testing.T) (*sink, *httptest.Server, func() []int) {
	t.Helper()
	s := &sink{note: make(chan struct{}, 1000)}
	mux := http.NewServeMux()
	ingest.NewHandler(s, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	var statusMu sync.Mutex
	var statuses []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		s.mu.Lock()
		s.raws = append(s.raws, rawPayload{r.URL.Path, body})
		s.mu.Unlock()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		statusMu.Lock()
		statuses = append(statuses, rec.Code)
		statusMu.Unlock()
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	}))
	return s, srv, func() []int {
		statusMu.Lock()
		defer statusMu.Unlock()
		return slices.Clone(statuses)
	}
}

func acceptedAll(t *testing.T, statuses func() []int) []int {
	t.Helper()
	got := statuses()
	for _, code := range got {
		if code != http.StatusAccepted {
			t.Errorf("ingest answered %d; statuses %v", code, got)
		}
	}
	return got
}

func fixtureDir(root, name string) string {
	if name == "basic" {
		return filepath.Join(root, "cmd", "otherlode-go", "testdata", "basic")
	}
	return filepath.Join(root, "wiretest", "testdata", name)
}

func TestPayloadsPassTheCollector(t *testing.T) {
	s := runFixture(t, "basic", "example.com/basic", 2).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	r := m.GetResource()
	if r.GetServiceName() != "basic" || r.GetServiceInstanceId() != "i-1" || r.GetEnvironment() != "ci" || r.GetRunId() == "" ||
		r.GetTestRun() || r.GetFlushIntervalSeconds() != 1 || r.GetManifestConfirmed() || r.GetFieldsStripped() || r.ServiceVersion != nil || r.ServiceNamespace != nil {
		t.Errorf("manifest resource %v", r)
	}
	if r.GetPlatform() != pb.Platform_GO {
		t.Errorf("manifest platform %v", r.GetPlatform())
	}
	if m.GetPayloadSequence() != 1 || m.GetCountsPendingSince() != 0 || m.GetStarting() || !m.GetVerifierRejectionsWatched() ||
		m.GetUnplacedVerificationFailures() != 0 || !m.GetReferencesRecorded() || !m.GetDependenciesListed() || m.GetClassListingBlind() {
		t.Errorf("manifest run state %v", m)
	}
	classes := map[int32]string{}
	kinds := map[int32]pb.GoKind{}
	for _, c := range m.GetClassLocations() {
		classes[c.GetClassId()] = c.GetSourceFile()
		kinds[c.GetClassId()] = c.GetGoKind()
	}
	wantKinds := map[string]pb.GoKind{
		"example.com/basic/main.go":       pb.GoKind_GO_FILE,
		"example.com/basic/shop.Service":  pb.GoKind_GO_TYPE,
		"example.com/basic/shop/total.go": pb.GoKind_GO_FILE,
	}
	var names []string
	for _, p := range m.GetProbes() {
		if classes[p.GetClassId()] == "" || p.GetLine() == 0 || p.GetMethodDescriptor() == "" {
			t.Errorf("probe %v", p)
		}
		if p.GetKind() != pb.ProbeKind_METHOD {
			continue
		}
		if k := kinds[p.GetClassId()]; k != wantKinds[p.GetClassName()] {
			t.Errorf("class %s go kind %v", p.GetClassName(), k)
		}
		names = append(names, p.GetClassName()+" "+p.GetMethodName())
	}
	slices.Sort(names)
	want := []string{
		"example.com/basic/main.go main",
		"example.com/basic/shop.Service Cancel",
		"example.com/basic/shop.Service Describe",
		"example.com/basic/shop.Service Place",
		"example.com/basic/shop.Service Place.func1",
		"example.com/basic/shop/total.go Boom",
		"example.com/basic/shop/total.go Total",
		"example.com/basic/shop/total.go unused",
	}
	if !slices.Equal(names, want) {
		t.Errorf("probes %q", names)
	}

	seq := m.GetPayloadSequence()
	for i, b := range s.batches {
		if unknownIn(b.ProtoReflect()) {
			t.Errorf("batch %d carries fields the schema does not know", i)
		}
		if b.GetPayloadSequence() <= seq {
			t.Errorf("batch %d sequence %d after %d", i, b.GetPayloadSequence(), seq)
		}
		seq = b.GetPayloadSequence()
		br := b.GetResource()
		if br.GetPlatform() != pb.Platform_GO {
			t.Errorf("batch %d platform %v", i, br.GetPlatform())
		}
		if !br.GetManifestConfirmed() || br.GetRunId() != r.GetRunId() || b.GetStarting() || b.GetFinalFlush() ||
			b.GetCountsPendingSince() != 0 || !b.GetFlushComplete() {
			t.Errorf("batch %d run state %v", i, b)
		}
	}
	var hits int64
	for _, d := range s.batches[0].GetDeltas() {
		if (d.GetKind() != pb.ProbeKind_METHOD && d.GetKind() != pb.ProbeKind_BRANCH) || d.GetFirstSeenAt() == 0 || d.GetHitsTotal() < 1 {
			t.Errorf("delta %v", d)
		}
		if d.GetKind() == pb.ProbeKind_METHOD {
			hits += d.GetHitsTotal()
		}
	}
	if hits != 4 || len(s.batches[1].GetDeltas()) != 0 {
		t.Errorf("first batch hits %d, second batch %v", hits, s.batches[1])
	}
}

func TestUnknownInSeesEveryLevel(t *testing.T) {
	field := protoreflect.RawFields{0xb8, 0x3e, 0x01}
	top := &pb.DeltaBatch{Resource: &pb.ResourceAttributes{ServiceName: "s"}}
	top.ProtoReflect().SetUnknown(field)
	nested := &pb.ProbeManifest{Resource: &pb.ResourceAttributes{ServiceName: "s"}, ClassLocations: []*pb.ClassLocation{{ClassId: 1}, {ClassId: 2}}}
	nested.GetClassLocations()[1].ProtoReflect().SetUnknown(field)
	clean := &pb.ProbeManifest{Resource: &pb.ResourceAttributes{ServiceName: "s"}, ClassLocations: []*pb.ClassLocation{{ClassId: 1}}}
	if !unknownIn(top.ProtoReflect()) || !unknownIn(nested.ProtoReflect()) || unknownIn(clean.ProtoReflect()) {
		t.Fatal("unknownIn missed a level or saw a field that is not there")
	}
}

type outcomeWant struct {
	role    pb.BranchRole
	routine pb.RoutineKind
	hits    int64
}

type siteWant struct {
	cond     []string
	outcomes []outcomeWant
	guarded  bool
}

func TestBranchesPassTheCollector(t *testing.T) {
	s := runFixture(t, "branches", "example.com/branches", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	hits := map[int32]int64{}
	for _, b := range s.batches {
		if unknownIn(b.ProtoReflect()) {
			t.Errorf("batch carries fields the schema does not know")
		}
		for _, d := range b.GetDeltas() {
			if d.GetClassId() != 1 {
				t.Errorf("delta %v", d)
			}
			hits[d.GetProbeIndex()] = d.GetHitsTotal()
		}
	}
	kinds := map[int32]pb.ProbeKind{}
	for _, d := range s.batches[0].GetDeltas() {
		kinds[d.GetProbeIndex()] = d.GetKind()
	}

	var methods, branches []*pb.ProbeLocation
	for i, p := range m.GetProbes() {
		if p.GetProbeIndex() != int32(i) || p.GetClassId() != 1 {
			t.Errorf("probe %d is %v", i, p)
		}
		if p.GetKind() == pb.ProbeKind_METHOD {
			if len(branches) > 0 {
				t.Errorf("method probe %d follows a branch probe", i)
			}
			methods = append(methods, p)
		} else {
			branches = append(branches, p)
		}
	}
	if len(methods) != 7 || len(branches) != 16 {
		t.Fatalf("%d method probes and %d branch probes", len(methods), len(branches))
	}
	for d, k := range kinds {
		if want := m.GetProbes()[d].GetKind(); k != want {
			t.Errorf("delta for probe %d has kind %v, probe has %v", d, k, want)
		}
	}

	want := map[string][]siteWant{
		"classify": {{outcomes: []outcomeWant{{role: pb.BranchRole_CASE}, {role: pb.BranchRole_CASE, hits: 1}, {role: pb.BranchRole_DEFAULT, hits: 1}}}},
		"step":     {{cond: []string{"CODE name == ", "STRING_LITERAL "}, outcomes: []outcomeWant{{role: pb.BranchRole_TAKEN, hits: 1}, {role: pb.BranchRole_FALL_THROUGH}}}},
		"load": {{cond: []string{"CODE err != nil"}, outcomes: []outcomeWant{
			{role: pb.BranchRole_TAKEN, hits: 1}, {role: pb.BranchRole_FALL_THROUGH, routine: pb.RoutineKind_ERROR_RETURN}}}},
		"pick": {{outcomes: []outcomeWant{{role: pb.BranchRole_CASE, hits: 1}, {role: pb.BranchRole_CASE}}}},
		"sum": {
			{cond: []string{"CODE range xs"}, outcomes: []outcomeWant{{role: pb.BranchRole_LOOP_BODY, hits: 3}}},
			{cond: []string{"CODE x < 0"}, guarded: true, outcomes: []outcomeWant{{role: pb.BranchRole_TAKEN, hits: 3}, {role: pb.BranchRole_FALL_THROUGH}}},
		},
		"sniff": {{cond: []string{"CODE b == ", "STRING_LITERAL \uFFFDPNG"}, outcomes: []outcomeWant{{role: pb.BranchRole_TAKEN, hits: 1}, {role: pb.BranchRole_FALL_THROUGH}}}},
		"main":  {{cond: []string{"CODE err != nil"}, outcomes: []outcomeWant{{role: pb.BranchRole_TAKEN, hits: 1}, {role: pb.BranchRole_FALL_THROUGH}}}},
	}
	byBranch := map[int32]*pb.ProbeLocation{}
	for _, b := range branches {
		byBranch[b.GetBranchIndex()] = b
		if b.GetBranchKey() == "" || b.SiteIndex == nil || b.BranchIndex == nil || b.GetLine() == 0 || b.GetLambdaBody() || b.GetStatic() ||
			len(b.GetParameterNames()) != 0 || len(b.GetBranchSites()) != 0 || b.GetClassName() != "example.com/branches/main.go" {
			t.Errorf("branch probe %v", b)
		}
	}
	total := 0
	for _, mp := range methods {
		sites := mp.GetBranchSites()
		w := want[mp.GetMethodName()]
		if len(sites) != len(w) {
			t.Errorf("%s lists %d sites, want %d", mp.GetMethodName(), len(sites), len(w))
			continue
		}
		for i, st := range sites {
			sw := w[i]
			if st.GetSiteKey() == "" || st.SiteKey == nil || st.GetLine() == 0 || (st.Guard != nil) != sw.guarded || len(st.GetOutcomes()) != len(sw.outcomes) {
				t.Errorf("%s site %d: %v", mp.GetMethodName(), i, st)
				continue
			}
			var cond []string
			for _, c := range st.GetCondition() {
				cond = append(cond, c.GetKind().String()+" "+c.GetText())
			}
			if !slices.Equal(cond, sw.cond) {
				t.Errorf("%s site %d condition %q, want %q", mp.GetMethodName(), i, cond, sw.cond)
			}
			for j, o := range st.GetOutcomes() {
				ow := sw.outcomes[j]
				b := byBranch[o.GetBranchIndex()]
				total++
				if b == nil || b.GetSiteIndex() != st.GetSiteIndex() || b.GetMethodName() != mp.GetMethodName() || b.GetLine() != st.GetLine() {
					t.Errorf("%s outcome %v has probe %v", mp.GetMethodName(), o, b)
					continue
				}
				if o.GetRole() != ow.role || o.GetRoutine() != ow.routine || (o.Origin != nil) != (ow.routine != 0) || o.CaseKey != nil {
					t.Errorf("%s site %d outcome %d: %v", mp.GetMethodName(), i, j, o)
				}
				if (o.GetRole() == pb.BranchRole_CASE) != (len(o.GetCaseLabel()) > 0) {
					t.Errorf("%s site %d outcome %d label %v", mp.GetMethodName(), i, j, o.GetCaseLabel())
				}
				if got := hits[b.GetProbeIndex()]; got != ow.hits {
					t.Errorf("%s site %d outcome %d has %d hits, want %d", mp.GetMethodName(), i, j, got, ow.hits)
				}
				if ow.hits > 0 && kinds[b.GetProbeIndex()] != pb.ProbeKind_BRANCH {
					t.Errorf("%s site %d outcome %d delta kind %v", mp.GetMethodName(), i, j, kinds[b.GetProbeIndex()])
				}
			}
		}
	}
	if total != len(branches) {
		t.Errorf("%d outcomes listed for %d branch probes", total, len(branches))
	}
	loop, inner := byBranch[9], byBranch[10]
	if loop == nil || inner == nil || loop.GetMethodName() != "sum" {
		t.Fatalf("branch 9 %v, branch 10 %v", loop, inner)
	}
	for _, mp := range methods {
		if mp.GetMethodName() == "sum" {
			if g := mp.GetBranchSites()[1].GetGuard(); g != 9 {
				t.Errorf("inner if guard %d, want the loop body outcome 9", g)
			}
			if lines := mp.GetBranchSites()[0].GetOutcomes()[0].GetGuardedLines(); len(lines) != 2 || lines[0].GetSourceFile() != "main.go" || lines[0].GetFirstLine() != 46 || lines[0].GetLastLine() != 47 {
				t.Errorf("loop guarded lines %v", lines)
			}
		}
	}
}

func TestGeneratedFunctionsCarryTheirMark(t *testing.T) {
	s := runFixture(t, "generated", "example.com/generated", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	seen := map[string][2]int{}
	for _, p := range m.GetProbes() {
		marked := p.GetGeneratedBy() == pb.GeneratedBy_GO_GENERATED_FILE
		if p.GetGeneratedBy() != pb.GeneratedBy_GENERATED_BY_UNSPECIFIED && !marked {
			t.Errorf("probe %v has mark %v", p, p.GetGeneratedBy())
		}
		if marked != strings.HasSuffix(p.GetClassName(), "/gen.go") {
			t.Errorf("%s %s %v: marked %v", p.GetClassName(), p.GetMethodName(), p.GetKind(), marked)
		}
		c := seen[p.GetClassName()]
		c[p.GetKind()-1]++
		seen[p.GetClassName()] = c
	}
	for _, class := range []string{"example.com/generated/gen.go", "example.com/generated/main.go"} {
		if c := seen[class]; c[pb.ProbeKind_METHOD-1] == 0 || c[pb.ProbeKind_BRANCH-1] == 0 {
			t.Errorf("%s has %v method and branch probes", class, c)
		}
	}
}

func TestClassPackagesPassTheCollector(t *testing.T) {
	s := runFixture(t, "packages", "example.com/packages", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	locations := m.GetClassLocations()
	if len(locations) != 1 {
		t.Fatalf("class locations %v", locations)
	}
	var got []string
	for _, p := range locations[0].GetGoPackages() {
		got = append(got, p.GetImportPath()+" "+p.GetName())
	}
	want := []string{"example.com/packages main", "math/rand/v2 rand", "time time"}
	if !slices.Equal(got, want) {
		t.Errorf("packages %q, want %q", got, want)
	}
}

func TestDependenciesAndReferencesPassTheCollector(t *testing.T) {
	s := runFixture(t, "deps", "example.com/deps", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	if !m.GetReferencesRecorded() || !m.GetDependenciesListed() {
		t.Errorf("references_recorded %v dependencies_listed %v", m.GetReferencesRecorded(), m.GetDependenciesListed())
	}
	ids := map[string]int32{}
	for _, d := range m.GetDependencies() {
		if len(d.GetIdentities()) != 1 || d.GetIdentities()[0].GetGroupId() != "" || d.GetIdentities()[0].GetVersion() != "" ||
			d.GetIdentitySource() != pb.DependencyIdentitySource_GO_MODULE || d.GetDiscoverySource() != pb.DependencyDiscoverySource_BUILD_INFO ||
			d.ClassCount != nil {
			t.Errorf("dependency %v", d)
			continue
		}
		path := d.GetIdentities()[0].GetArtifactId()
		ids[path] = d.GetDependencyId()
		wantLocation := path + " => ./" + strings.TrimPrefix(path, "example.org/")
		if d.GetLocation() != wantLocation {
			t.Errorf("%s location %q, want %q", path, d.GetLocation(), wantLocation)
		}
	}
	if len(ids) != 3 || ids["example.org/dep"] == 0 || ids["example.org/lazy"] == 0 || ids["example.org/drv"] == 0 || len(m.GetDependencies()) != 3 {
		t.Fatalf("dependencies %v", m.GetDependencies())
	}
	mapped := map[string]int32{}
	for _, e := range m.GetExternalClasses() {
		if e.DependencyId == nil || e.GetAbsent() {
			t.Errorf("external class %v", e)
		}
		mapped[e.GetClassName()] = e.GetDependencyId()
	}
	for _, p := range []string{"example.org/dep", "example.org/lazy", "example.org/drv"} {
		if mapped[p] != ids[p] {
			t.Errorf("%s maps to %d, want %d", p, mapped[p], ids[p])
		}
	}
	if len(mapped) != 3 {
		t.Errorf("external classes %v", m.GetExternalClasses())
	}
	refs := map[string][]string{}
	for _, p := range m.GetProbes() {
		if p.GetKind() == pb.ProbeKind_METHOD {
			refs[p.GetMethodName()] = p.GetReferencedClasses()
		} else if len(p.GetReferencedClasses()) > 0 {
			t.Errorf("branch probe carries references %v", p)
		}
	}
	if !slices.Equal(refs["used"], []string{"example.org/dep"}) || !slices.Equal(refs["unused"], []string{"example.org/lazy"}) {
		t.Errorf("probe references %v", refs)
	}
	classRefs := m.GetClassReferences()
	if len(classRefs) != 1 || !slices.Equal(classRefs[0].GetReferencedClasses(), []string{"example.org/drv"}) {
		t.Errorf("class references %v", classRefs)
	}
	if len(m.GetNothingToProbeClasses()) != 0 {
		t.Errorf("nothing to probe %v", m.GetNothingToProbeClasses())
	}
}

func TestEndpointsPassTheCollector(t *testing.T) {
	s := runFixture(t, "endpoints", "example.com/endpoints", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	if m.GetResource().GetFieldsStripped() {
		t.Errorf("the collector stripped fields from the manifest")
	}
	if !slices.Equal(m.GetIncludeRules().GetIncludePackages(), []string{"example.com/endpoints"}) {
		t.Errorf("include rules %q", m.GetIncludeRules().GetIncludePackages())
	}
	ids := map[string]int32{}
	for _, e := range m.GetEndpoints() {
		if e.GetTemplateKind() != pb.EndpointTemplateKind_PATH || e.GetDiscoverySource() != pb.EndpointDiscoverySource_REGISTRATION || e.GetFramework() != "net-http" || e.GetVerbatimTemplate() == "" {
			t.Errorf("endpoint %v", e)
		}
		ids[e.GetVerb()+" "+e.GetRouteTemplate()] = e.GetEndpointId()
	}
	if ids["GET /orders/{id}"] == 0 || ids["* /static/*"] == 0 || ids["* /debug/pprof/*"] == 0 {
		t.Fatalf("endpoints %v", m.GetEndpoints())
	}
	for _, e := range m.GetEndpoints() {
		if e.GetVerbatimTemplate() == "/debug/pprof/" && e.GetVerb() == "*" && e.GetRegistrantPackage() != "example.com/endpoints" {
			t.Errorf("registrant %q", e.GetRegistrantPackage())
		}
	}
	hits := map[int32]int64{}
	for _, b := range s.batches {
		if unknownIn(b.ProtoReflect()) {
			t.Errorf("batch carries fields the schema does not know")
		}
		for _, d := range b.GetEndpointDeltas() {
			hits[d.GetEndpointId()] = d.GetHitsTotal()
		}
	}
	if hits[ids["GET /orders/{id}"]] != 2 || hits[ids["* /static/*"]] != 1 || len(hits) != 2 {
		t.Errorf("endpoint hits %v", hits)
	}
}

func TestADisabledEndpointModulePassesTheCollector(t *testing.T) {
	s := runFixture(t, "endpointsfull", "example.com/endpointsfull", 2).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	var disabled []*pb.DisabledEndpointModule
	endpoints := 0
	for i, m := range s.manifests {
		if unknownIn(m.ProtoReflect()) || m.GetResource().GetFieldsStripped() {
			t.Errorf("manifest %d lost fields", i)
		}
		if !slices.Equal(m.GetIncludeRules().GetIncludePackages(), []string{"example.com/endpointsfull"}) {
			t.Errorf("manifest %d include rules %q", i, m.GetIncludeRules().GetIncludePackages())
		}
		disabled = append(disabled, m.GetDisabledEndpointModules()...)
		endpoints += len(m.GetEndpoints())
	}
	if len(disabled) != 1 || disabled[0].GetModule() != "net-http" || disabled[0].GetKind() != pb.DisabledEndpointModuleKind_TOO_MANY_ROUTES || disabled[0].GetReason() == "" {
		t.Fatalf("disabled modules %v", disabled)
	}
	if endpoints == 0 {
		t.Errorf("the routes declared before the module switched off were not sent")
	}
}

func TestATestRunsFinalFlushPassesTheCollector(t *testing.T) {
	work := t.TempDir()
	root, _ := filepath.Abs("..")
	tool := filepath.Join(work, "otherlode-go")
	run(t, filepath.Join(root, "cmd", "otherlode-go"), goEnv(work), "go", "build", "-o", tool, ".")
	app := filepath.Join(work, "testrun")
	if err := os.CopyFS(app, os.DirFS(filepath.Join(root, "cmd", "otherlode-go", "testdata", "testrun"))); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(filepath.Join(app, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
	fmt.Fprintf(f, "\nreplace go.otherlode.dev/go => %s\n", root)
	f.Close()
	run(t, app, goEnv(work, "OTHERLODE_INCLUDE_PACKAGES=example.com/testrun"), tool, "test", "-c", "-o", "tr", ".")

	s, srv, statuses := ingestServer(t)
	defer srv.Close()
	cmd := exec.Command(filepath.Join(app, "tr"))
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"OTHERLODE_EXPORT_URL=" + srv.URL, "OTHERLODE_FLUSH_INTERVAL_SECONDS=300", "OTHERLODE_TEST_RUN=false", "TR_CASE=pass"}
	if out, err := cmd.CombinedOutput(); err != nil || strings.Contains(string(out), "otherlode") {
		t.Fatalf("test binary: %v\n%s", err, out)
	}
	acceptedAll(t, statuses)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.manifests) != 1 || len(s.batches) != 2 {
		t.Fatalf("%d manifests and %d batches", len(s.manifests), len(s.batches))
	}
	m, hits, final := s.manifests[0], s.batches[0], s.batches[1]
	for _, msg := range []protoreflect.Message{m.ProtoReflect(), hits.ProtoReflect(), final.ProtoReflect()} {
		if unknownIn(msg) {
			t.Errorf("a payload carries fields the schema does not know")
		}
	}
	for _, r := range []*pb.ResourceAttributes{m.GetResource(), hits.GetResource(), final.GetResource()} {
		if !r.GetTestRun() || r.GetServiceInstanceId() != "example.com/testrun" || r.GetServiceName() != "testrun.test" || r.GetEnvironment() != "test" {
			t.Errorf("resource %v", r)
		}
	}
	if hits.GetFinalFlush() || len(hits.GetDeltas()) == 0 || hits.GetFlushComplete() {
		t.Errorf("counts batch %v", hits)
	}
	if !final.GetFinalFlush() || !final.GetFlushComplete() || len(final.GetDeltas()) != 0 || len(final.GetEndpointDeltas()) != 0 ||
		final.GetPayloadSequence() <= hits.GetPayloadSequence() || final.GetCountsPendingSince() != 0 {
		t.Errorf("final batch %v", final)
	}
}

func TestCallEdgesPassTheCollector(t *testing.T) {
	s := runFixture(t, "branches", "example.com/branches", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	const class = "example.com/branches/main.go"
	callees := map[string][]string{}
	for _, p := range m.GetProbes() {
		if p.GetKind() != pb.ProbeKind_METHOD {
			if len(p.GetCalls()) != 0 {
				t.Errorf("branch probe %d carries edges", p.GetProbeIndex())
			}
			continue
		}
		for _, e := range p.GetCalls() {
			if e.GetClassName() != class || e.GetVirtual() || e.GetKind() != pb.CallEdgeKind_CALL || e.Guard != nil || e.GetImplementedInterface() != "" || e.GetCapturedCount() != 0 {
				t.Errorf("%s has edge %v", p.GetMethodName(), e)
			}
			callees[p.GetMethodName()] = append(callees[p.GetMethodName()], e.GetMethodName()+" "+e.GetMethodDescriptor())
		}
	}
	want := map[string][]string{
		"load": {"step func(string) (int, error)"},
		"main": {"classify func(int) string", "sum func([]int) int", "pick func(chan int, chan int) int", "load func(string) (int, error)", "sniff func(string) bool"},
	}
	for method, w := range want {
		got := callees[method]
		slices.Sort(got)
		slices.Sort(w)
		if !slices.Equal(got, w) {
			t.Errorf("%s: edges %q, want %q", method, got, w)
		}
	}
}

func TestOutsideCallersPassTheCollectorAndTheDecoder(t *testing.T) {
	s := runFixture(t, "outside", "example.com/outside", 1).sink
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manifests[0]
	if unknownIn(m.ProtoReflect()) {
		t.Errorf("manifest carries fields the schema does not know")
	}
	if m.GetCallEdgesRecorded() {
		t.Error("manifest sets call_edges_recorded")
	}
	type label struct {
		kind pb.OutsideCallerKind
		name string
	}
	got := map[string]label{}
	for _, p := range m.GetProbes() {
		if oc := p.GetOutsideCaller(); oc != nil {
			if p.GetKind() != pb.ProbeKind_METHOD {
				t.Errorf("probe of kind %v carries an outside caller", p.GetKind())
			}
			got[p.GetClassName()+" "+p.GetMethodName()] = label{oc.GetKind(), oc.GetTypeName()}
		}
	}
	want := map[string]label{
		"example.com/outside.Loud String":   {pb.OutsideCallerKind_OVERRIDES_METHOD, "fmt.Stringer"},
		"example.com/outside/main.go held":  {pb.OutsideCallerKind_PACKAGE_VARIABLE, "example.com/outside.Hold"},
		"example.com/outside/main.go blank": {pb.OutsideCallerKind_PACKAGE_VARIABLE, ""},
	}
	if !maps.Equal(got, want) {
		t.Errorf("labels %v, want %v", got, want)
	}
	raws := 0
	for _, r := range s.raws {
		if r.path != "/v1/otherlode/manifest" {
			continue
		}
		raws++
		dec, err := wiredec.DecodeManifest(r.body)
		if err != nil {
			t.Fatal(err)
		}
		decoded := map[string]label{}
		for _, p := range dec.Msgs(3) {
			if oc := p.Msg(27); oc != nil {
				decoded[p.Str(4)+" "+p.Str(5)] = label{pb.OutsideCallerKind(oc.Int(1)), oc.Str(2)}
			}
		}
		if !maps.Equal(decoded, want) {
			t.Errorf("the decoder read %v, want %v", decoded, want)
		}
		if dec.Has(28) {
			t.Error("the decoder reads call_edges_recorded")
		}
	}
	if raws == 0 {
		t.Fatal("no manifest body arrived")
	}
}

func TestCallEdgesRecordedPassesTheCollectorAndTheDecoderWhenTheSettingIsOn(t *testing.T) {
	s := runFixtureEnv(t, "outside", "example.com/outside", 1, "OTHERLODE_CALL_EDGES_RECORDED=true").sink
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.manifests) == 0 {
		t.Fatal("no manifest arrived")
	}
	for _, m := range s.manifests {
		if unknownIn(m.ProtoReflect()) {
			t.Errorf("manifest carries fields the schema does not know")
		}
		if !m.GetCallEdgesRecorded() {
			t.Error("manifest does not set call_edges_recorded")
		}
	}
	raws := 0
	for _, r := range s.raws {
		if r.path != "/v1/otherlode/manifest" {
			continue
		}
		raws++
		dec, err := wiredec.DecodeManifest(r.body)
		if err != nil {
			t.Fatal(err)
		}
		if !dec.Has(28) || dec.Int(28) != 1 {
			t.Error("the decoder does not read call_edges_recorded as true")
		}
	}
	if raws == 0 {
		t.Fatal("no manifest body arrived")
	}
}

func TestAManifestAtTheRuntimesLimitsPassesTheCollector(t *testing.T) {
	const elements, size = 100_000, 16 << 20
	if ingest.MaxManifestElements != elements {
		t.Fatalf("the collector takes %d elements, and the runtime sends up to %d", ingest.MaxManifestElements, elements)
	}
	m := &pb.ProbeManifest{Resource: &pb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i-1", RunId: "r-1", Platform: pb.Platform_GO}}
	for i := range elements - 1 {
		m.Probes = append(m.Probes, &pb.ProbeLocation{ProbeIndex: int32(i), ClassName: "example.com/a.T"})
	}
	each := (size - proto.Size(m)) / len(m.Probes)
	for _, p := range m.Probes {
		p.MethodName = strings.Repeat("m", each-4)
	}
	m.Probes[0].MethodName += strings.Repeat("m", size-proto.Size(m)-2)
	body, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) > size || len(body) < size-1024 {
		t.Fatalf("the manifest is %d bytes, not close under %d", len(body), size)
	}
	_, srv, _ := ingestServer(t)
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/v1/otherlode/manifest", "application/x-protobuf", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("the collector answered %d: %s", resp.StatusCode, b)
	}
}
