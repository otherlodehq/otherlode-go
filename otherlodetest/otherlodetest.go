// Package otherlodetest lets a Go test ask the Otherlode runtime what it
// counted. Attach in TestMain, run the code, call Settle, then query:
//
//	func TestMain(m *testing.M) { otherlodetest.Main(m) }
//
// The binary must be built with otherlode-go. A query for a probe the run did
// not declare, or one it declares without a count, returns an error. It never
// returns a zero.
package otherlodetest

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/attach"
	_ "go.otherlode.dev/go/otherlode"
)

var (
	attachMu  sync.Mutex
	attached  *Kit
	attachErr error
)

// Kit answers questions about the counts of the attached runtime. Its methods
// are safe for concurrent use. A nil Kit fails every call with the error that
// Attach returned.
type Kit struct {
	rt attach.Runtime
	m  *model
}

// Main attaches and exits with the result of m.Run. It exits with status 1
// and prints the reason when the runtime is off. In a fuzz worker it only runs
// the tests.
func Main(m *testing.M) {
	if _, err := Attach(); err != nil {
		if _, why := attach.Get(); why == attach.FuzzWorker {
			os.Exit(m.Run())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// Attach makes the testkit the runtime's only destination. Nothing more goes
// to the export URL, and the testkit receives the whole manifest and every
// count so far. A second call returns the first call's result.
func Attach() (*Kit, error) {
	attachMu.Lock()
	defer attachMu.Unlock()
	if attached != nil || attachErr != nil {
		return attached, attachErr
	}
	rt, why := attach.Get()
	if rt == nil {
		attachErr = &NotAttachedError{Reason: why}
		return nil, attachErr
	}
	k := &Kit{rt: rt, m: newModel()}
	if err := rt.Attach(k.m.accept); err != nil {
		attachErr = err
		return nil, attachErr
	}
	attached = k
	return k, nil
}

// Current returns the attached Kit and fails the test when there is none.
func Current(t testing.TB) *Kit {
	t.Helper()
	attachMu.Lock()
	k, err := attached, attachErr
	attachMu.Unlock()
	if k == nil {
		if err == nil {
			err = &NotAttachedError{Reason: "neither Main nor Attach has run"}
		}
		t.Fatal(err)
	}
	return k
}

func (k *Kit) ready() error {
	if k != nil {
		k.m.mu.Lock()
		defer k.m.mu.Unlock()
		return k.m.rejected
	}
	attachMu.Lock()
	defer attachMu.Unlock()
	if attachErr != nil {
		return attachErr
	}
	return &NotAttachedError{Reason: "Attach has not run"}
}

// Settle asks the runtime to flush and returns once the testkit holds every
// count made before the call. It reads the counters once, so a goroutine that
// still runs can hit after it returns.
func (k *Kit) Settle() error {
	if err := k.ready(); err != nil {
		return err
	}
	k.m.mu.Lock()
	before := k.m.lastSeq
	k.m.mu.Unlock()
	if err := k.rt.Flush(); err != nil {
		if rej := k.ready(); rej != nil {
			return rej
		}
		return err
	}
	k.m.mu.Lock()
	defer k.m.mu.Unlock()
	if k.m.lastSeq <= before || !k.m.complete {
		return &UnsettledError{Reason: "the last delta batch was not marked complete"}
	}
	return nil
}

// AwaitProbe returns once the manifest names a method of the class with that
// name. It flushes while it waits.
func (k *Kit) AwaitProbe(class, method string, timeout time.Duration) error {
	return k.await(fmt.Sprintf("a probe %q in %q", method, class), timeout, func(m *model) bool {
		for _, p := range m.order {
			if p.kind == probeMethod && p.class == class && p.method == method {
				return true
			}
		}
		return false
	})
}

// AwaitEndpoint returns once the manifest names the route. It flushes while it
// waits, since net/http declares a route when the program registers it.
func (k *Kit) AwaitEndpoint(verb, route string, timeout time.Duration) error {
	verb = normalVerb(verb)
	return k.await(fmt.Sprintf("the endpoint %s %s", verb, route), timeout, func(m *model) bool {
		for _, e := range m.endpoints {
			if e.verb == verb && e.route == route {
				return true
			}
		}
		return false
	})
}

func (k *Kit) await(what string, timeout time.Duration, done func(*model) bool) error {
	if err := k.ready(); err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	for {
		k.m.mu.Lock()
		ok := done(k.m)
		k.m.mu.Unlock()
		if ok {
			return nil
		}
		if !time.Now().Before(deadline) {
			return &TimeoutError{Waiting: what, Timeout: timeout}
		}
		if err := k.Settle(); err != nil {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}
