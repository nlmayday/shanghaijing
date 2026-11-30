package telemetry

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

//go:embed events.yaml
var defaultRegistryYAML []byte

// Producer is who emits an event (events.yaml producer).
type Producer uint8

// Producers.
const (
	ProducerWorld Producer = iota + 1
	ProducerService
	ProducerClient
)

// Subject is what identity an event must carry (events.yaml subject).
type Subject uint8

// Subjects.
const (
	SubjectNone Subject = iota + 1
	SubjectAccount
	SubjectCharacter
)

// FieldSpec is one registered field.
type FieldSpec struct {
	Kind     FieldKind
	Optional bool
	Enum     []string
}

// EventSpec is one registered event.
type EventSpec struct {
	Name          string
	Class         Class
	SchemaVersion int
	Producer      Producer
	Subject       Subject
	Fields        map[string]FieldSpec
	required      int
}

// Registry is the versioned list of events that may be written
// (events.yaml, P1-D10). It is immutable after loading.
type Registry struct {
	version int
	events  map[string]*EventSpec
}

// Reason classifies a refused event; the sink counts refusals per reason.
type Reason string

// Refusal reasons.
const (
	ReasonUnregistered Reason = "unregistered"
	ReasonFields       Reason = "fields"
	ReasonEnvelope     Reason = "envelope"
	ReasonTick         Reason = "tick"
	ReasonSubject      Reason = "subject"
	ReasonProducer     Reason = "producer"
	ReasonForbidden    Reason = "forbidden"
	ReasonSaturated    Reason = "saturated"
	ReasonClosed       Reason = "closed"
)

// RejectError is the error for a refused event.
type RejectError struct {
	Reason Reason
	Event  string
	Detail string
}

// Error implements error.
func (e *RejectError) Error() string {
	return fmt.Sprintf("telemetry: %s refused (%s): %s", e.Event, e.Reason, e.Detail)
}

// ReasonOf returns the refusal reason of err, or "" when err is not a
// refusal.
func ReasonOf(err error) Reason {
	var re *RejectError
	if errors.As(err, &re) {
		return re.Reason
	}
	return ""
}

// DefaultRegistry loads the embedded events.yaml.
func DefaultRegistry() (*Registry, error) { return LoadRegistry(defaultRegistryYAML) }

var (
	eventNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){2,}$`)
	fieldNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	classNames  = map[string]Class{"BUSINESS": ClassBusiness, "DOMAIN": ClassDomain, "TELEMETRY": ClassTelemetry, "AUDIT": ClassAudit}
	producers   = map[string]Producer{"world": ProducerWorld, "service": ProducerService, "client": ProducerClient}
	subjects    = map[string]Subject{"none": SubjectNone, "account": SubjectAccount, "character": SubjectCharacter}
	kindNames   = map[string]FieldKind{"string": KindString, "int": KindInt, "bool": KindBool, "float": KindFloat}
)

// forbiddenFragments: field names containing any of these are never
// registered nor accepted from clients (passwords, tokens, real-name data,
// chat text, full IP addresses; AGENTS.md §5, 06_data/01 §3).
var forbiddenFragments = []string{
	"password", "passwd", "token", "secret", "authorization", "cookie", "credential",
	"api_key", "apikey", "private_key", "real_name", "realname", "id_card", "idcard", "id_number",
	"chat", "message_text", "message_body", "ip_address", "client_ip", "remote_addr",
}

// Forbidden reports whether a field name is one telemetry never records.
func Forbidden(key string) bool {
	k := strings.ToLower(key)
	if k == "ip" || strings.HasSuffix(k, "_ip") {
		return true
	}
	for _, f := range forbiddenFragments {
		if strings.Contains(k, f) {
			return true
		}
	}
	return false
}

type fileField struct {
	Kind     string   `yaml:"kind"`
	Optional bool     `yaml:"optional"`
	Enum     []string `yaml:"enum"`
}

type fileEvent struct {
	Name          string               `yaml:"name"`
	Type          string               `yaml:"type"`
	SchemaVersion int                  `yaml:"schema_version"`
	Producer      string               `yaml:"producer"`
	Subject       string               `yaml:"subject"`
	Fields        map[string]fileField `yaml:"fields"`
}

type registryFile struct {
	RegistryVersion int         `yaml:"registry_version"`
	Events          []fileEvent `yaml:"events"`
}

// LoadRegistry parses and checks a registry file.
func LoadRegistry(b []byte) (*Registry, error) {
	var f registryFile
	if err := yaml.NewDecoder(bytes.NewReader(b), yaml.DisallowUnknownField()).Decode(&f); err != nil {
		return nil, fmt.Errorf("telemetry: registry: %w", err)
	}
	if f.RegistryVersion < 1 {
		return nil, errors.New("telemetry: registry: registry_version must be at least 1")
	}
	r := &Registry{version: f.RegistryVersion, events: make(map[string]*EventSpec, len(f.Events))}
	for _, fe := range f.Events {
		spec, err := compileEvent(fe)
		if err != nil {
			return nil, fmt.Errorf("telemetry: registry: %w", err)
		}
		if _, dup := r.events[spec.Name]; dup {
			return nil, fmt.Errorf("telemetry: registry: event %s registered twice", spec.Name)
		}
		r.events[spec.Name] = spec
	}
	return r, nil
}

func compileEvent(fe fileEvent) (*EventSpec, error) {
	if !eventNameRe.MatchString(fe.Name) {
		return nil, fmt.Errorf("event name %q is not domain.object.action", fe.Name)
	}
	spec := &EventSpec{Name: fe.Name, SchemaVersion: fe.SchemaVersion, Fields: make(map[string]FieldSpec, len(fe.Fields))}
	var ok bool
	if spec.Class, ok = classNames[fe.Type]; !ok {
		return nil, fmt.Errorf("%s: unknown type %q", fe.Name, fe.Type)
	}
	if spec.Producer, ok = producers[fe.Producer]; !ok {
		return nil, fmt.Errorf("%s: unknown producer %q", fe.Name, fe.Producer)
	}
	if spec.Subject, ok = subjects[fe.Subject]; !ok {
		return nil, fmt.Errorf("%s: unknown subject %q", fe.Name, fe.Subject)
	}
	if fe.SchemaVersion < 1 {
		return nil, fmt.Errorf("%s: schema_version must be at least 1", fe.Name)
	}
	for name, ff := range fe.Fields {
		fs, err := compileField(fe.Name, name, ff)
		if err != nil {
			return nil, err
		}
		spec.Fields[name] = fs
		if !fs.Optional {
			spec.required++
		}
	}
	return spec, nil
}

func compileField(event, name string, ff fileField) (FieldSpec, error) {
	if !fieldNameRe.MatchString(name) {
		return FieldSpec{}, fmt.Errorf("%s: field name %q", event, name)
	}
	if Forbidden(name) {
		return FieldSpec{}, fmt.Errorf("%s: field %q is a forbidden (sensitive) name", event, name)
	}
	kind, ok := kindNames[ff.Kind]
	if !ok {
		return FieldSpec{}, fmt.Errorf("%s.%s: unknown kind %q", event, name, ff.Kind)
	}
	if len(ff.Enum) > 0 && kind != KindString {
		return FieldSpec{}, fmt.Errorf("%s.%s: enum only on string fields", event, name)
	}
	return FieldSpec{Kind: kind, Optional: ff.Optional, Enum: ff.Enum}, nil
}

// Version is the registry file's registry_version.
func (r *Registry) Version() int { return r.version }

// Lookup returns the spec of a registered event.
func (r *Registry) Lookup(name string) (*EventSpec, bool) {
	s, ok := r.events[name]
	return s, ok
}

// Names lists the registered event names in sorted order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.events))
	for n := range r.events {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func reject(reason Reason, ev *Event, format string, args ...any) error {
	return &RejectError{Reason: reason, Event: ev.Name, Detail: fmt.Sprintf(format, args...)}
}

// Validate checks ev against its registration: registered name, field set
// and kinds, server tick for world events and the subject's stable ID. The
// registered type, not the producer's Class, decides the class (the sink
// overwrites it), so a producer cannot make an event droppable. It
// does not allocate on success (the world hot path calls it).
func (r *Registry) Validate(ev *Event) error {
	spec, ok := r.events[ev.Name]
	if !ok {
		return reject(ReasonUnregistered, ev, "event name not in events.yaml")
	}
	if ev.SchemaVersion != 0 && ev.SchemaVersion != spec.SchemaVersion {
		return reject(ReasonFields, ev, "schema_version %d, registered %d", ev.SchemaVersion, spec.SchemaVersion)
	}
	if err := checkFields(spec, ev); err != nil {
		return err
	}
	if spec.Producer == ProducerWorld && ev.ServerTick == 0 {
		return reject(ReasonTick, ev, "world event without server_tick")
	}
	switch {
	case spec.Subject == SubjectCharacter && ev.Character == 0:
		return reject(ReasonSubject, ev, "no stable character ID")
	case spec.Subject == SubjectAccount && ev.Account == 0:
		return reject(ReasonSubject, ev, "no account")
	}
	return nil
}

func checkFields(spec *EventSpec, ev *Event) error {
	present := 0
	for i, f := range ev.Fields {
		fs, ok := spec.Fields[f.Key]
		if !ok {
			return reject(ReasonFields, ev, "field %q not registered", f.Key)
		}
		for _, g := range ev.Fields[:i] {
			if g.Key == f.Key {
				return reject(ReasonFields, ev, "field %q twice", f.Key)
			}
		}
		if f.Kind != fs.Kind {
			return reject(ReasonFields, ev, "field %q kind %d, registered %d", f.Key, f.Kind, fs.Kind)
		}
		if len(fs.Enum) > 0 && !inEnum(fs.Enum, f.Str) {
			return reject(ReasonFields, ev, "field %q value %q not in %v", f.Key, f.Str, fs.Enum)
		}
		if !fs.Optional {
			present++
		}
	}
	if present != spec.required {
		return reject(ReasonFields, ev, "%d of %d required fields present", present, spec.required)
	}
	return nil
}

func inEnum(enum []string, v string) bool {
	for _, e := range enum {
		if e == v {
			return true
		}
	}
	return false
}
