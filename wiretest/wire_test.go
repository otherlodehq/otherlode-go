// Package wiretest checks the runtime's payloads against the published wire
// bindings and the collector's ingest handler. It is a module of its own so
// the agent's module keeps no dependency outside the standard library.
package wiretest

import (
	"context"
	"fmt"
	"io"
	"log/slog"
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
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type sink struct {
	mu        sync.Mutex
	manifests []*pb.ProbeManifest
	batches   []*pb.DeltaBatch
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

func TestPayloadsPassTheCollector(t *testing.T) {
	work := t.TempDir()
	root, _ := filepath.Abs("..")
	tool := filepath.Join(work, "otherlode-go")
	run(t, filepath.Join(root, "cmd", "otherlode-go"), goEnv(work), "go", "build", "-o", tool, ".")
	app := filepath.Join(work, "basic")
	if err := os.CopyFS(app, os.DirFS(filepath.Join(root, "cmd", "otherlode-go", "testdata", "basic"))); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(filepath.Join(app, "go.mod"), os.O_APPEND|os.O_WRONLY, 0)
	fmt.Fprintf(f, "\nreplace go.otherlode.dev/go => %s\n", root)
	f.Close()
	run(t, app, goEnv(work, "OTHERLODE_INCLUDE_PACKAGES=example.com/basic"), tool, "build", "-o", "app", ".")

	s := &sink{note: make(chan struct{}, 1000)}
	mux := http.NewServeMux()
	ingest.NewHandler(s, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	var statusMu sync.Mutex
	var statuses []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, filepath.Join(app, "app"))
	cmd.Env = []string{"OTHERLODE_EXPORT_URL=" + srv.URL, "OTHERLODE_FLUSH_INTERVAL_SECONDS=1", "OTHERLODE_SERVICE_INSTANCE_ID=i-1", "OTHERLODE_ENVIRONMENT=ci"}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()

	deadline := time.After(20 * time.Second)
	for {
		s.mu.Lock()
		done := len(s.manifests) > 0 && len(s.batches) >= 2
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

	statusMu.Lock()
	for _, code := range statuses {
		if code != http.StatusAccepted {
			t.Errorf("ingest answered %d; statuses %v", code, statuses)
		}
	}
	statusMu.Unlock()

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
		m.GetUnplacedVerificationFailures() != 0 || m.GetReferencesRecorded() || m.GetDependenciesListed() || m.GetClassListingBlind() {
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
		if p.GetKind() != pb.ProbeKind_METHOD || classes[p.GetClassId()] == "" || p.GetLine() == 0 || p.GetMethodDescriptor() == "" {
			t.Errorf("probe %v", p)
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
		if d.GetKind() != pb.ProbeKind_METHOD || d.GetFirstSeenAt() == 0 || d.GetHitsTotal() != 1 {
			t.Errorf("delta %v", d)
		}
		hits += d.GetHitsTotal()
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
