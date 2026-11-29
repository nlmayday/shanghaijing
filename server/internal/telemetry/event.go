// Package telemetry carries analytics and audit events (06_data/03). P1-S04
// fixes the event envelope and the emit interface; P1-D10 implements the
// envelope completion, the registered-event check and the on-disk sink.
//
// Emitter is declared here rather than by each user because every line
// emits the same Event type; a per-user copy of the interface would only
// duplicate it. telemetry imports nothing from the world, gateway or
// domains, so any package may depend on it.
package telemetry

// FieldKind is the type of one event field value.
type FieldKind uint8

// Field kinds.
const (
	KindString FieldKind = iota + 1
	KindInt
	KindBool
)

// Field is one typed event field. Typed fields avoid boxing on the world
// hot path (combat.damage.applied fires per hit).
type Field struct {
	Key  string
	Kind FieldKind
	Str  string
	Int  int64
	Bool bool
}

// String returns a string field.
func String(key, v string) Field { return Field{Key: key, Kind: KindString, Str: v} }

// Int returns an integer field.
func Int(key string, v int64) Field { return Field{Key: key, Kind: KindInt, Int: v} }

// Bool returns a boolean field.
func Bool(key string, v bool) Field { return Field{Key: key, Kind: KindBool, Bool: v} }

// Class decides what happens when the sink is saturated (P1-D10): telemetry
// events may be dropped and counted; business and audit events never are.
type Class uint8

// Event classes.
const (
	ClassTelemetry Class = iota + 1
	ClassBusiness
	ClassAudit
)

// Event is what a producer fills. Names are dotted lowercase registered
// names such as "world.session.entered" (06_data/03 §11 catalogue).
type Event struct {
	Name  string
	Class Class
	// OccurredUnixMs is the server time of the fact, from platform/clock.
	OccurredUnixMs int64
	// ServerTick is required for events produced by a map loop (P1-D10).
	ServerTick uint64
	// Character and Account are the stable IDs of the subject, 0 when none.
	Character int64
	Account   int64
	RequestID string
	// TestMarked flags GM, test-range and bot sourced events; they never
	// enter formal statistics (AGENTS.md §4, P1-D09).
	TestMarked bool
	Fields     []Field
}

// Envelope is an Event completed by the sink with the process-level fields
// (P1-D10: event ID, environment, build, config hash).
type Envelope struct {
	EventID     string
	Environment string
	Build       string
	ConfigHash  string
	Event       Event
}

// Emitter accepts events. Emit must not block (map loops call it); it hands
// the event to a queue and returns. It returns an error when the event is
// rejected (unregistered name, missing required field, saturated queue for
// a business or audit event).
type Emitter interface {
	Emit(ev Event) error
}

// Nop discards every event. It is the P1-S04 empty implementation and the
// default for tests that do not observe telemetry.
type Nop struct{}

var _ Emitter = Nop{}

// Emit implements Emitter.
func (Nop) Emit(Event) error { return nil }
