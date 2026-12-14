package otherlode

import (
	"fmt"

	"go.otherlode.dev/go/internal/attach"
)

type control struct{ r *run }

func (c control) Attach(sink attach.Sink) error { return c.r.attach(sink) }

func (c control) Flush() error { return c.r.flushNow() }

func (r *run) attach(sink func(string, []byte) error) error {
	r.attached.Store(true)
	if r.stopSending != nil {
		r.stopSending()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record := func(path string, body []byte) error {
		err := sink(path, body)
		if err != nil && r.sinkErr == nil {
			r.sinkErr = err
		}
		return err
	}
	r.send, r.once = record, record
	for _, c := range r.classes {
		c.confirmed = false
		clear(c.baseline)
	}
	r.skipDone, r.depsDone, r.markersDone = false, false, false
	r.res.manifestConfirmed = false
	r.hitsPendingSince, r.manifestPendingSince = 0, 0
	if r.http != nil {
		r.http.sentOff = false
		for _, ep := range r.http.order {
			ep.sent, ep.baseline = 0, 0
		}
	}
	return r.flushLocked()
}

func (r *run) flushNow() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.flushLocked()
}

func (r *run) flushLocked() (err error) {
	r.sinkErr = nil
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("flush failed: %s", printable(toString(p)))
		}
	}()
	r.flush()
	return r.sinkErr
}
