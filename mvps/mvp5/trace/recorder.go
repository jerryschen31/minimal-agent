package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/jerryschen31/minimal-agent/mvp5/config"
)

// Recorder is the only thing the agent loop knows about tracing.
type Recorder interface {
	// Record queues one event. It returns no error: tracing must never fail a run.
	// data is a typed payload (RunStartData, ModelResponseData, ...) and must not be changed after the call.
	Record(scopeID string, eventType EventType, data any)
	// RunID is the ID stamped on every event of this run; a run's Scope uses it as its own scope ID. Empty when tracing is off.
	RunID() string
	// Close stops accepting events, writes everything already queued, and closes the subscribers.
	// It returns the first error any subscriber hit.
	Close() error
}

// Subscriber receives each finished event as one JSON line (no trailing newline).
// [agent] The JSONL file writer is the first Subscriber; a console printer or a live digest could be others.
// The recorder calls Write from one goroutine only, so a Subscriber needs no locking.
type Subscriber interface {
	Write(line []byte) error
	Close() error
}

// Nop returns a Recorder that does nothing.
//
// Notes:
//   - It is what the loop gets when tracing is off, so the loop never has to check "is tracing enabled?".
//   - Its RunID is empty.
func Nop() Recorder { return nopRecorder{} }

type nopRecorder struct{}

// Record discards the event.
//
// Notes: none.
func (nopRecorder) Record(string, EventType, any) {}

// RunID returns "", which is how a caller can tell tracing is off.
//
// Notes: none.
func (nopRecorder) RunID() string { return "" }

// Close does nothing and returns nil.
//
// Notes: none.
func (nopRecorder) Close() error { return nil }

// queueSize is how many events can wait for the tracewriter goroutine before Record blocks (backpressure).
const queueSize = 256

// recorder is the real Recorder: Record puts events on a channel, one goroutine takes them off in order,
// redacts, numbers, marshals and hands them to the subscribers.
type recorder struct {
	runID    string
	redactor *Redactor
	subs     []Subscriber

	maxEventBytes int // a payload larger than this (as JSON) is replaced by a size marker

	mu     sync.Mutex    // guards closed and every send on ch
	closed bool          // whether the tracewriter channel has been closed or not
	ch     chan Event    // event trace channel
	done   chan struct{} // closed when the tracewriter goroutine has finished

	closeOnce sync.Once // the subscribers are closed once, however often Close is called

	seq uint64 // to keep track of event order; only the tracewriter goroutine touches it
	err error  // for subscriber errors; written by the tracewriter goroutine, read after <-done
}

// SetupRecorder returns the Recorder for this run.
//
// Notes:
//   - It is a no-op Recorder when tracing is disabled in the config; otherwise a real one that writes
//     <traceDir>/<run_id>.jsonl with the configured redaction level and, when cfg.DigestEnabled, the L1 digest
//     <traceDir>/<run_id>.digest.md.
//   - An unknown redaction level, a non-positive traceMaxEventBytes, an empty traceDir, or a trace file that can't be
//     created is an error: fail at startup rather than run without an audit trail.
//   - The run ID is made once: it names the trace file and stamps every event in it.
//   - If the digest file can't be created, the already-open JSONL file is closed before returning the error.
func SetupRecorder(ctx context.Context, cfg config.Config) (Recorder, error) {
	if !cfg.TraceEnabled {
		return Nop(), nil
	}
	redactor, err := NewRedactor(Level(cfg.RedactionLevel))
	if err != nil {
		return nil, err
	}
	if cfg.TraceMaxEventBytes <= 0 {
		return nil, fmt.Errorf("traceMaxEventBytes must be positive, got %d", cfg.TraceMaxEventBytes)
	}
	if cfg.TraceDir == "" {
		return nil, fmt.Errorf("traceDir must not be empty")
	}
	// the run ID is made once: it names the trace file and stamps every event in it
	runID := NewRunID()
	jsonl, err := NewJSONLSubscriber(cfg.TraceDir, runID)
	if err != nil {
		return nil, err // can't create the trace file: fail at startup rather than run without an audit trail
	}
	subs := []Subscriber{jsonl}
	if cfg.DigestEnabled {
		digest, err := NewDigestSubscriber(cfg.TraceDir, runID, NewActivityDigest())
		if err != nil {
			jsonl.Close()
			return nil, err
		}
		subs = append(subs, digest)
	}
	return NewRecorder(runID, redactor, cfg.TraceMaxEventBytes, subs...), nil
}

// NewRecorder builds a recorder from explicit pieces (no config) and starts its tracewriter goroutine.
//
// Notes:
//   - The goroutine takes events off the channel, redacts them, and writes them to subscribers (e.g. the JSONL log
//     file).
//   - maxEventBytes caps the JSON size of one event data payload.
//   - Call Close to stop the goroutine and flush the queue.
func NewRecorder(runID string, redactor *Redactor, maxEventBytes int, subs ...Subscriber) Recorder {
	rec := &recorder{
		runID:         runID,
		redactor:      redactor,
		subs:          subs,
		maxEventBytes: maxEventBytes,
		ch:            make(chan Event, queueSize),
		done:          make(chan struct{}),
	}
	go rec.runTraceWriter()
	return rec
}

// RunID returns the ID stamped on every event of this run.
//
// Notes: none.
func (r *recorder) RunID() string { return r.runID }

// Record snapshots an event and queues it for the tracewriter goroutine to process asynchronously.
//
// Notes:
//   - The tracewriter goroutine does the heavy lifting of processing the trace events.
//   - json.Marshal creates a bytes copy of the payload. When the payload is a reference to a slice or map, copying it
//     allows the agent loop to continue to modify it without affecting the trace.
//   - A payload that can't be encoded is replaced by {"marshal_error": ...}: tracing never fails the run, so the
//     event is kept.
//   - Size cap: the whole payload is swapped for {"truncated": true, "original_bytes": N} when its JSON exceeds
//     maxEventBytes.
//   - The timestamp records when the agent event actually happened; the tracewriter logs it separately in its own
//     goroutine.
//   - A channel send on a closed channel panics, so the closed flag is checked under the mutex first; an event
//     recorded after Close is silently dropped.
//   - The send blocks when the queue (queueSize) is full: that is the backpressure.
func (r *recorder) Record(scopeID string, eventType EventType, data any) {
	ev := Event{
		TimeStamp: time.Now().UTC(), // timestamp records when this agent event actually happened; tracewriter will log it separately in its own goroutine
		RunID:     r.runID,
		ScopeID:   scopeID,
		EventType: eventType,
	}

	// json.Marshal creates a bytes copy of the event data payload.
	// When this data payload is a reference to a slice or map, for example, copying it allows the agent loop to continue to modify this slice or map without affecting the event trace.
	raw, err := json.Marshal(data)
	if err != nil {
		// tracing never fails the run: keep the event and say the payload could not be encoded
		raw, _ = json.Marshal(map[string]string{"marshal_error": err.Error()})
	}

	// Size cap: the whole payload is swapped for a marker when size exceeds this cap
	if len(raw) > r.maxEventBytes {
		raw, _ = json.Marshal(map[string]any{"truncated": true, "original_bytes": len(raw)})
	}
	ev.EventData = json.RawMessage(raw)

	// A channel-write (in this case, writing an event) on a closed channel panics, so we first need to check if the channel is closed before we write to the channel.
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.ch <- ev
}

// runTraceWriter is the tracewriter goroutine that essentially writes event traces.
//
// Notes:
//   - A queued channel handles backpressure, and the tracewriter processes queued events one at a time, in the order
//     they were recorded.
//   - The range over the channel waits for the next event and leaves the loop only when the channel is empty AND
//     closed; it then closes r.done.
func (r *recorder) runTraceWriter() {
	defer close(r.done)
	for ev := range r.ch { // range over the values (i.e. trace events) in the channel: waits for the next event; leaves the loop only when ch is empty AND closed
		r.safeTraceWrite(ev)
	}
}

// safeTraceWrite is traceWrite with a safety net: we recover gracefully from panics inside the trace writer.
//
// Notes:
//   - A panic is registered as the recorder's error (with the stack) via fail instead of crashing the agent.
func (r *recorder) safeTraceWrite(ev Event) {
	defer func() {
		if p := recover(); p != nil {
			r.fail(fmt.Errorf("tracewriter panic: %v\n%s", p, debug.Stack()))
		}
	}()
	r.traceWrite(ev)
}

// traceWrite finishes one event (redact secrets, assign trace number, marshal) and hands it to every subscriber.
//
// Notes:
//   - Redaction failure: the payload is dropped, never written raw, and the gap shows in the trace as
//     {"dropped":"redaction failed"}.
//   - The counter (r.seq) only advances once the line is built, so a skipped event leaves no hole.
//   - A marshal failure skips the event; a subscriber write error is registered with fail and the other subscribers
//     still get the line.
//   - Subscribers include e.g. a log file, a network endpoint or a stdout stream.
func (r *recorder) traceWrite(ev Event) {
	// 1. redact secrets. On failure the payload is dropped, never written raw, and the gap shows in the trace.
	tree, fired, err := r.redactor.Redact(ev.EventData)
	var redacted []byte
	if err == nil {
		redacted, err = json.Marshal(tree)
	}
	if err != nil {
		r.fail(fmt.Errorf("event %s: redaction failed: %w", ev.EventType, err))
		redacted = []byte(`{"dropped":"redaction failed"}`)
		fired = nil
	}

	// 2. put the redacted payload back and record which rules fired
	ev.EventData = redacted
	ev.Redactions = fired

	// 3. number the trace. Note that r.seq only advances once the line is built, so a skipped event leaves no hole.
	ev.Counter = r.seq
	line, err := json.Marshal(ev)
	if err != nil {
		r.fail(fmt.Errorf("event %s: marshal failed: %w", ev.EventType, err))
		return
	}
	r.seq++

	// 4. Write the trace to all subscribers (e.g., a log file, network endpoint, a stdout stream, etc.)
	for _, sub := range r.subs {
		if err := sub.Write(line); err != nil {
			r.fail(err)
		}
	}
}

// fail registers the first error encountered into the recorder.
//
// Notes:
//   - Only the single tracewriter goroutine calls this, so no lock is needed (Close reads the error after <-done).
//   - Later errors are discarded.
func (r *recorder) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// Close stops accepting events, waits until every queued event has been written, closes the subscribers, and returns
// the first error the tracewriter or a subscriber hit.
//
// Notes:
//   - It is safe to call more than once (idempotent); the subscribers are closed exactly once.
//   - It blocks on <-r.done until the tracewriter goroutine has processed all events.
func (r *recorder) Close() error {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.ch) // signal the tracewriter to stop after draining the queue
	}
	r.mu.Unlock()

	<-r.done                // blocks - waits for the tracewriter goroutine to finish processing all events, after which close(r.done) is called in tracewriter, which unblocks this
	r.closeOnce.Do(func() { // close all subscribers exactly once
		for _, sub := range r.subs {
			if err := sub.Close(); err != nil {
				r.fail(err)
			}
		}
	})
	return r.err
}

// NewRunID returns a unique, time-sortable run ID, e.g. "r20261020T101500Z-9f3a41c7".
//
// Notes: none.
func NewRunID() string { return newID("r") }

// NewTaskID returns a unique, time-sortable task ID, e.g. "t20261020T101530Z-5be0d2a1".
//
// Notes:
//   - A chat message and a traced slash command each get one; every event inside shares it.
func NewTaskID() string { return newID("t") }

// newID returns the prefix plus a UTC timestamp plus a random suffix.
//
// Notes:
//   - The time part makes IDs (and trace file names) sort by start time; the random suffix keeps two IDs created in
//     the same second apart (parallel tasks).
//   - The suffix is 4 bytes from crypto/rand, which never returns an error since Go 1.24.
func newID(prefix string) string {
	b := make([]byte, 4)
	rand.Read(b) // crypto/rand; never returns an error since Go 1.24
	return prefix + time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}
