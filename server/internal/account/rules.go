package account

import (
	"errors"
	"fmt"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// Configuration tables read by the character service.
const (
	NamesTable      = "account/names"
	SlotsTable      = "account/slots"
	ClassesTable    = "class/classes"
	RealmNodesTable = "realm/realm_nodes"
)

// CharacterRules is the loaded configuration for character creation and
// listing.
type CharacterRules struct {
	Names       NameRules
	SlotCount   int             // account/slots default_slots_count (15§3.1)
	Classes     map[string]bool // class id → creatable this phase
	InitialNode int             // lowest realm node: every P1 character's node (DEC-2026-108)
	SpawnMap    string          // NEW-CHARACTER-SPAWN-V1 map: the card map of a character never in the world
}

// OpenClasses lists the classes creatable this phase, sorted.
func (c CharacterRules) OpenClasses() []string {
	var out []string
	for id, open := range c.Classes {
		if open {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func oneActiveRow(src bind.Source, table string) (map[string]any, error) {
	rows := src.ActiveRows(table)
	if len(rows) != 1 {
		return nil, fmt.Errorf("account: %s has %d active rows, want 1", table, len(rows))
	}
	return rows[0], nil
}

func intField(row map[string]any, k string) (int, error) {
	switch v := row[k].(type) {
	case int64:
		return int(v), nil
	case int:
		return v, nil
	case uint64:
		return int(v), nil
	}
	return 0, fmt.Errorf("account: field %s is %T, want integer", k, row[k])
}

func stringsField(row map[string]any, k string) ([]string, error) {
	raw, ok := row[k].([]any)
	if !ok {
		return nil, fmt.Errorf("account: field %s is %T, want list", k, row[k])
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("account: field %s holds %T", k, v)
		}
		out = append(out, s)
	}
	return out, nil
}

// BindCharacterRules reads account/names, account/slots, class/classes and
// realm/realm_nodes. sensitive is the injected full word list
// (LoadSensitiveWords).
func BindCharacterRules(src bind.Source, sensitive []string) (CharacterRules, error) {
	names, err := oneActiveRow(src, NamesTable)
	if err != nil {
		return CharacterRules{}, err
	}
	slots, err := oneActiveRow(src, SlotsTable)
	if err != nil {
		return CharacterRules{}, err
	}
	var errs []error
	collect := func(e error) {
		if e != nil {
			errs = append(errs, e)
		}
	}
	var r CharacterRules
	var e error
	r.Names.MinChars, e = intField(names, "name_min_chars")
	collect(e)
	r.Names.MaxChars, e = intField(names, "name_max_chars")
	collect(e)
	r.Names.Normalization, _ = names["unicode_normalization"].(string)
	r.Names.AllowedScripts, e = stringsField(names, "allowed_scripts")
	collect(e)
	r.Names.ForbiddenCls, e = stringsField(names, "forbidden_char_classes")
	collect(e)
	r.Names.Impersonation, e = stringsField(names, "impersonation_words")
	collect(e)
	r.Names.Sensitive = sensitive
	r.SlotCount, e = intField(slots, "default_slots_count")
	collect(e)
	r.Classes = map[string]bool{}
	for _, row := range src.ActiveRows(ClassesTable) {
		id, _ := row["class_id"].(string)
		open, _ := row["creatable_this_phase"].(bool)
		r.Classes[id] = open
	}
	r.SpawnMap, e = spawnMap(src)
	collect(e)
	r.InitialNode = 0
	for _, row := range src.ActiveRows(RealmNodesTable) {
		n, e := intField(row, "node_id")
		collect(e)
		if r.InitialNode == 0 || n < r.InitialNode {
			r.InitialNode = n
		}
	}
	if len(errs) > 0 {
		return CharacterRules{}, errors.Join(errs...)
	}
	return r, r.Validate()
}

// Validate checks the rules are usable.
func (c CharacterRules) Validate() error {
	if err := c.Names.Validate(); err != nil {
		return err
	}
	if c.SlotCount < 1 || len(c.Classes) == 0 || c.InitialNode < 1 || c.SpawnMap == "" {
		return fmt.Errorf("account: bad character rules (slots %d, classes %d, initial node %d, spawn map %q)", c.SlotCount, len(c.Classes), c.InitialNode, c.SpawnMap)
	}
	return nil
}

// NewCharacterSpawnSet is the parameter set naming the map and spawn point
// of a character's first entry (ISS-154); the world reads the same set.
const NewCharacterSpawnSet = "NEW-CHARACTER-SPAWN-V1"

func spawnMap(src bind.Source) (string, error) {
	ps, ok := src.ParamSet(NewCharacterSpawnSet)
	if !ok {
		return "", fmt.Errorf("account: param set %s missing", NewCharacterSpawnSet)
	}
	m, _ := ps.Params["new_character_spawn.map_id"].Value.(string)
	if m == "" {
		return "", fmt.Errorf("account: %s new_character_spawn.map_id is empty", NewCharacterSpawnSet)
	}
	return m, nil
}

// cardMap is the map shown on a character card: the saved map, or the
// spawn map while the character has never entered the world.
func (c CharacterRules) cardMap(ch Character) Character {
	if ch.LastMapID == "" {
		ch.LastMapID = c.SpawnMap
	}
	return ch
}
