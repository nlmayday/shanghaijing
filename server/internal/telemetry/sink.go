package telemetry

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// minAnonKey is the shortest accepted anonymisation key (128 bits).
const minAnonKey = 16

// SinkConfig configures the on-disk sink.
type SinkConfig struct {
	// Dir is the root directory; files are <Dir>/<UTC date>/<event name>.jsonl.
	Dir      string
	Registry *Registry
	Clock    clock.Clock
	IDs      id.Generator
	Log      log.Logger
	// Process-level envelope fields (06_data/03 §2 全体必填).
	Environment string
	ServerID    string
	RegionID    string
	Build       string
	// ConfigHash returns the current configuration hash (it changes on reload).
	ConfigHash func() string
	// AnonKey keys the account anonymisation (HMAC-SHA256), at least 16 bytes.
	AnonKey []byte
	// TelemetryQueue and CriticalQueue are the queue lengths: TELEMETRY
	// events are dropped and counted when theirs is full; the other three
	// classes have their own queue and are refused (never silently dropped)
	// past it.
	TelemetryQueue int
	CriticalQueue  int
}

func (c SinkConfig) check() error {
	switch {
	case c.Dir == "":
		return errors.New("telemetry: sink: Dir is required")
	case c.Registry == nil || c.Clock == nil || c.IDs == nil || c.Log == nil:
		return errors.New("telemetry: sink: Registry, Clock, IDs and Log are required")
	case c.Environment == "" || c.ServerID == "" || c.RegionID == "" || c.Build == "" || c.ConfigHash == nil:
		return errors.New("telemetry: sink: Environment, ServerID, RegionID, Build and ConfigHash are required")
	case len(c.AnonKey) < minAnonKey:
		return errors.New("telemetry: sink: AnonKey must be at least 16 bytes")
	case c.TelemetryQueue < 1 || c.CriticalQueue < 1:
		return errors.New("telemetry: sink: queue lengths must be positive")
	}
	return nil
}

// Stats are the sink's counters.
type Stats struct {
	Accepted    uint64
	Written     uint64
	Dropped     uint64
	WriteErrors uint64
	Rejected    map[Reason]uint64
}

// item is one queued envelope; done (optional) receives the write result.
// A flush marker has no envelope.
type item struct {
	env   Envelope
	done  chan error
	flush bool
}

// Sink completes envelopes, checks events against the registry and appends
// them to files from its own goroutine, never from the caller's.
type Sink struct {
	cfg  SinkConfig
	tel  chan item
	crit chan item
	stop chan struct{}
	exit chan struct{}

	mu     sync.RWMutex // guards closed against concurrent sends
	closed bool

	accepted, written, dropped, writeErrs atomic.Uint64
	rejected                              sync.Map // Reason -> *atomic.Uint64

	w *diskWriter
}

var _ Emitter = (*Sink)(nil)

// NewSink starts a sink.
func NewSink(cfg SinkConfig) (*Sink, error) { return newSink(cfg, nil) }

func newSink(cfg SinkConfig, open func(string) (io.WriteCloser, error)) (*Sink, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	if open == nil {
		open = openAppend
	}
	s := &Sink{
		cfg: cfg, tel: make(chan item, cfg.TelemetryQueue), crit: make(chan item, cfg.CriticalQueue),
		stop: make(chan struct{}), exit: make(chan struct{}), w: newDiskWriter(cfg.Dir, open),
	}
	go s.run()
	return s, nil
}

// Emit validates ev and queues it without blocking. nil means queued.
func (s *Sink) Emit(ev Event) error {
	env, err := s.complete(ev)
	if err != nil {
		return err
	}
	return s.enqueue(item{env: env}, false)
}

// EmitSync validates ev, queues it and waits until it is written to its
// file (the write returned), so it survives the process being killed.
func (s *Sink) EmitSync(ctx context.Context, ev Event) error {
	done, err := s.emitWait(ev)
	if err != nil {
		return err
	}
	return wait(ctx, done)
}

// emitWait queues ev with a completion channel. Callers that are not map
// loops use it; the send waits for room instead of dropping.
func (s *Sink) emitWait(ev Event) (chan error, error) {
	env, err := s.complete(ev)
	if err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	if err := s.enqueue(item{env: env, done: done}, true); err != nil {
		return nil, err
	}
	return done, nil
}

func wait(ctx context.Context, done chan error) error {
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Flush waits until every event queued before the call is written.
func (s *Sink) Flush(ctx context.Context) error {
	done := make(chan error, 1)
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return nil
	}
	select {
	case s.crit <- item{flush: true, done: done}:
	case <-ctx.Done():
		s.mu.RUnlock()
		return ctx.Err()
	}
	s.mu.RUnlock()
	return wait(ctx, done)
}

// Close stops accepting events, writes what is queued and closes files.
func (s *Sink) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.exit
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	close(s.stop)
	<-s.exit
	return s.w.closeAll()
}

// Stats returns a copy of the counters.
func (s *Sink) Stats() Stats {
	st := Stats{Accepted: s.accepted.Load(), Written: s.written.Load(), Dropped: s.dropped.Load(),
		WriteErrors: s.writeErrs.Load(), Rejected: map[Reason]uint64{}}
	s.rejected.Range(func(k, v any) bool {
		st.Rejected[k.(Reason)] = v.(*atomic.Uint64).Load()
		return true
	})
	return st
}

func (s *Sink) count(err error) error {
	r := ReasonOf(err)
	c, _ := s.rejected.LoadOrStore(r, new(atomic.Uint64))
	c.(*atomic.Uint64).Add(1)
	return err
}

// complete checks the event and fills the envelope (event ID, process
// fields, ingest time, anonymised account, root event).
func (s *Sink) complete(ev Event) (Envelope, error) {
	if ev.Name == "" || ev.OccurredUnixMs <= 0 {
		return Envelope{}, s.count(reject(ReasonEnvelope, &ev, "event_name and occurred_at are required"))
	}
	if err := s.cfg.Registry.Validate(&ev); err != nil {
		return Envelope{}, s.count(err)
	}
	spec, _ := s.cfg.Registry.Lookup(ev.Name)
	ev.Class = spec.Class
	env := Envelope{
		EventID: s.cfg.IDs.Next().String(), EventType: classCode(spec.Class), SchemaVersion: spec.SchemaVersion,
		Environment: s.cfg.Environment, ServerID: s.cfg.ServerID, RegionID: s.cfg.RegionID, Build: s.cfg.Build,
		ConfigHash: s.cfg.ConfigHash(), IngestedUnixMs: s.cfg.Clock.Now().UnixMilli(), RootEventID: ev.RootEventID,
		Event: ev,
	}
	if env.ConfigHash == "" {
		return Envelope{}, s.count(reject(ReasonEnvelope, &ev, "config hash is empty"))
	}
	if env.RootEventID == "" {
		env.RootEventID = env.EventID
	}
	if ev.Account != 0 {
		env.AccountAnonID = s.anon(ev.Account)
	}
	return env, nil
}

func (s *Sink) anon(account int64) string {
	m := hmac.New(sha256.New, s.cfg.AnonKey)
	m.Write([]byte(strconv.FormatInt(account, 10)))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// enqueue hands an item to its queue. Map loops never wait: a full
// TELEMETRY queue drops and counts, a full critical queue refuses.
// waitRoom (non-loop callers) waits for room instead.
func (s *Sink) enqueue(it item, waitRoom bool) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return s.count(reject(ReasonClosed, &it.env.Event, "sink closed"))
	}
	q := s.crit
	if it.env.Event.Class == ClassTelemetry {
		q = s.tel
	}
	if waitRoom {
		q <- it
		s.accepted.Add(1)
		return nil
	}
	select {
	case q <- it:
		s.accepted.Add(1)
		return nil
	default:
	}
	if it.env.Event.Class == ClassTelemetry {
		s.dropped.Add(1)
		return nil
	}
	return s.count(reject(ReasonSaturated, &it.env.Event, "critical queue full"))
}

// maxBatch bounds one write round.
const maxBatch = 512

// run is the writer goroutine: it takes critical items first, writes a
// batch, then answers the waiters of that batch.
func (s *Sink) run() {
	defer close(s.exit)
	batch := make([]item, 0, maxBatch)
	for {
		var it item
		select {
		case it = <-s.crit:
		default:
			select {
			case it = <-s.crit:
			case it = <-s.tel:
			case <-s.stop:
				s.drainAll(batch[:0])
				return
			}
		}
		batch = s.collect(append(batch[:0], it), it.flush)
		s.writeBatch(batch)
	}
}

// collect adds whatever is queued without waiting. A flush marker drains
// both queues completely so everything queued before it is in the batch.
func (s *Sink) collect(batch []item, flush bool) []item {
	for flush || len(batch) < maxBatch {
		select {
		case it := <-s.crit:
			batch = append(batch, it)
			flush = flush || it.flush
		case it := <-s.tel:
			batch = append(batch, it)
		default:
			return batch
		}
	}
	return batch
}

func (s *Sink) drainAll(batch []item) {
	s.writeBatch(s.collect(batch, true))
}

func (s *Sink) writeBatch(batch []item) {
	envs := make([]*Envelope, 0, len(batch))
	for i := range batch {
		if !batch[i].flush {
			envs = append(envs, &batch[i].env)
		}
	}
	errs := s.w.write(envs)
	k := 0
	for i := range batch {
		var err error
		if !batch[i].flush {
			err = errs[k]
			k++
			if err != nil {
				s.writeErrs.Add(1)
				s.cfg.Log.Error(context.Background(), "telemetry: write failed",
					logAttr("event", batch[i].env.Event.Name), logAttr("error", err.Error()))
			} else {
				s.written.Add(1)
			}
		}
		if batch[i].done != nil {
			batch[i].done <- err
		}
	}
}

func classCode(c Class) string {
	switch c {
	case ClassBusiness:
		return "BUSINESS"
	case ClassDomain:
		return "DOMAIN"
	case ClassAudit:
		return "AUDIT"
	default:
		return "TELEMETRY"
	}
}

// utcMillis formats a Unix-millisecond time as fixed-width UTC, so lines
// sort by time as plain text (make telemetry-tail).
func utcMillis(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z")
}
