package check

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// ExtraEventSource is P2-D13's CFG-X-EVENT-SOURCE: an event that creates or
// consumes an asset, currency or cultivation declares a required string field
// carrying the source (or sink) classification (06_data/03 §5–§7: every
// creation has a legal source_ref/source_type, wallet entries carry their
// source class, cultivation entries their source).
const ExtraEventSource = "CFG-X-EVENT-SOURCE"

// EventField is one registered event field (telemetry/events.yaml).
type EventField struct {
	Kind     string `json:"kind"`
	Optional bool   `json:"optional"`
}

// EventDef is one registered event.
type EventDef struct {
	Name   string                `json:"name"`
	Fields map[string]EventField `json:"fields"`
}

// EventRegistry is the parsed event registration list.
type EventRegistry struct {
	Events []EventDef `json:"events"`
}

// ParseEvents parses the text of telemetry/events.yaml.
func ParseEvents(src []byte) (*EventRegistry, error) {
	doc, err := yamlx.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("event registry: %w", err)
	}
	var r EventRegistry
	if err := decodeJSONish(plain(doc), &r); err != nil {
		return nil, fmt.Errorf("event registry: %w", err)
	}
	return &r, nil
}

// LoadEvents reads the event registration list at path.
func LoadEvents(path string) (*EventRegistry, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("event registry: %w", err)
	}
	r, err := ParseEvents(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// sourceRule says which events must carry a source classification and under
// which field names (any one of them is enough).
type sourceRule struct {
	match  func(name string) bool
	fields []string
}

var sourceRules = []sourceRule{
	{func(n string) bool {
		return n == "asset.instance.created" || n == "asset.instance.merged_in"
	}, []string{"source_type"}},
	{func(n string) bool { return n == "asset.instance.destroyed" }, []string{"reason"}},
	{func(n string) bool { return strings.HasPrefix(n, "wallet.entry.") }, []string{"source_class"}},
	{func(n string) bool { return strings.HasPrefix(n, "progress.cultivation.") }, []string{"source"}},
}

func requireEvents(c *Context) string {
	if c.Events == nil {
		return "未加载事件登记清单（shj-cfg check 读 <root>/server/internal/telemetry/events.yaml）"
	}
	return ""
}

func checkEventSource(c *Context) []Finding {
	var out []Finding
	events := append([]EventDef(nil), c.Events.Events...)
	sort.Slice(events, func(i, j int) bool { return events[i].Name < events[j].Name })
	for _, e := range events {
		for _, rule := range sourceRules {
			if !rule.match(e.Name) {
				continue
			}
			if !hasSourceField(e, rule.fields) {
				out = append(out, failTable(ExtraEventSource, "telemetry/events.yaml",
					"event %s creates or consumes assets, currency or cultivation but has no required string field %s for its source classification",
					e.Name, strings.Join(rule.fields, " or ")))
			}
		}
	}
	return out
}

func hasSourceField(e EventDef, names []string) bool {
	for _, n := range names {
		if f, ok := e.Fields[n]; ok && f.Kind == "string" && !f.Optional {
			return true
		}
	}
	return false
}

func decodeJSONish(doc any, into any) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}
