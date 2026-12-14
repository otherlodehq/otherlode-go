// Package attach is the seam between the runtime and the testkit. The
// runtime registers itself here at init, and the testkit reads it back.
package attach

import "sync"

// The request paths a sink receives.
const (
	ManifestPath = "/v1/otherlode/manifest"
	DeltaPath    = "/v1/otherlode/deltas"
)

// FuzzWorker is the reason the runtime gives for staying off in a fuzz worker.
const FuzzWorker = "this process is a fuzz worker, where the agent stays off"

// Sink receives one encoded payload and the path the runtime would send it to.
type Sink func(path string, body []byte) error

// Runtime is what a running runtime offers.
type Runtime interface {
	// Attach makes sink the only destination and returns once the sink
	// holds the whole manifest and every count.
	Attach(sink Sink) error
	// Flush sends what changed to the sink and returns the sink's first
	// error, if any.
	Flush() error
}

var (
	mu     sync.Mutex
	rt     Runtime
	reason = "the runtime is not linked into this binary"
)

// Register records the runtime, or the reason it is off. A nil rt means off.
func Register(r Runtime, whyOff string) {
	mu.Lock()
	defer mu.Unlock()
	rt, reason = r, whyOff
}

// Get returns the registered runtime, or nil and the reason there is none.
func Get() (Runtime, string) {
	mu.Lock()
	defer mu.Unlock()
	return rt, reason
}
