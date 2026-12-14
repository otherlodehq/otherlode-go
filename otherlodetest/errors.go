package otherlodetest

import (
	"fmt"
	"strings"
	"time"
)

// NotAttachedError says why the testkit has no runtime to ask: the runtime is
// off or absent, or Attach was never called.
type NotAttachedError struct {
	Reason string
}

func (e *NotAttachedError) Error() string {
	return "otherlodetest: not attached: " + e.Reason
}

// UnknownProbeError means the run never declared the probe asked about.
type UnknownProbeError struct {
	Class  string
	Method string
	Reason string
}

func (e *UnknownProbeError) Error() string {
	if e.Method == "" {
		return fmt.Sprintf("otherlodetest: unknown probe in %q: %s", e.Class, e.Reason)
	}
	return fmt.Sprintf("otherlodetest: unknown probe %q in %q: %s", e.Method, e.Class, e.Reason)
}

// AmbiguousProbeError means more than one declared outcome matches the
// branch asked about.
type AmbiguousProbeError struct {
	Class  string
	Method string
	Count  int
}

func (e *AmbiguousProbeError) Error() string {
	return fmt.Sprintf("otherlodetest: %d outcomes of %q in %q match; list them with Branches and tell them apart by label", e.Count, e.Method, e.Class)
}

// UnknownEndpointError means the run never declared the route asked about.
type UnknownEndpointError struct {
	Verb   string
	Route  string
	Reason string
}

func (e *UnknownEndpointError) Error() string {
	return fmt.Sprintf("otherlodetest: unknown endpoint %s %s: %s", e.Verb, e.Route, e.Reason)
}

// NotCountedKind says why a declared probe has no count.
type NotCountedKind string

// The kinds of NotCountedError.
const (
	NotCountedSkipped           NotCountedKind = "skipped"
	NotCountedGenerated         NotCountedKind = "generated"
	NotCountedRoutine           NotCountedKind = "routine"
	NotCountedEndpointModuleOff NotCountedKind = "endpoint module off"
)

// NotCountedError means the run declares the probe and gives no count for it.
// A count of zero would read as code that never ran, so the testkit refuses to
// give one.
type NotCountedError struct {
	Subject string
	Kind    NotCountedKind
	Reason  string
}

func (e *NotCountedError) Error() string {
	return fmt.Sprintf("otherlodetest: %s has no count (%s): %s", e.Subject, e.Kind, e.Reason)
}

// TimeoutError means a wait ran out of time.
type TimeoutError struct {
	Waiting string
	Timeout time.Duration
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("otherlodetest: still waiting for %s after %s", e.Waiting, e.Timeout)
}

// RejectedPayloadError means the testkit could not read a payload from the
// runtime. Every query and wait fails with it from then on, since the counts
// are no longer complete.
type RejectedPayloadError struct {
	Path string
	Err  error
}

func (e *RejectedPayloadError) Error() string {
	return fmt.Sprintf("otherlodetest: cannot read the payload for %s: %v", e.Path, e.Err)
}

func (e *RejectedPayloadError) Unwrap() error { return e.Err }

// UnsettledError means a flush did not end with a complete batch, so the counts
// may miss recent hits.
type UnsettledError struct {
	Reason string
}

func (e *UnsettledError) Error() string {
	return "otherlodetest: the counts did not settle: " + e.Reason
}

func nameList(names []string, limit int) string {
	if len(names) > limit {
		return strings.Join(names[:limit], ", ") + fmt.Sprintf(", and %d more", len(names)-limit)
	}
	return strings.Join(names, ", ")
}
