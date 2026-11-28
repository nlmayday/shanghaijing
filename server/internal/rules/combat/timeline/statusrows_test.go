package timeline

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// configStatusRow is the part of a data/config/skill/status.yaml row the
// kernel reads.
type configStatusRow struct {
	category, stack, dispel string
	maxStacks               int
	end                     []string
}

// configStatuses reads the status rows of data/config/skill/status.yaml with
// a line scan (the formula library tests import no YAML parser).
func configStatuses(t *testing.T) map[string]configStatusRow {
	t.Helper()
	f, err := os.Open("../../../../../data/config/skill/status.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string]configStatusRow{}
	id := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		key, val, ok := strings.Cut(strings.TrimPrefix(line, "- "), ": ")
		if !ok {
			continue
		}
		if strings.HasPrefix(line, "- id: ") {
			id = val
		}
		if id == "" {
			continue
		}
		r := out[id]
		switch key {
		case "category":
			r.category = val
		case "stack_rule":
			r.stack = val
		case "dispel_level":
			r.dispel = val
		case "max_stacks":
			r.maxStacks, _ = strconv.Atoi(val)
		case "end_rules":
			r.end = strings.Split(strings.Trim(val, "[]"), ", ")
		}
		out[id] = r
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Every status the manuals' mechanics apply or assume is a row of the
// formal status configuration (DEC-2026-086: 毒雾 presence is
// in_poison_field, 04 §7.3), and the kernel testdata copies those rows.
func TestManualStatusesAreConfigRows(t *testing.T) {
	cfg := configStatuses(t)
	_, f := loadKernel(t)
	kernel := map[string]configStatusRow{}
	for _, s := range f.Combat.Statuses {
		kernel[s.ID] = configStatusRow{category: s.Category, stack: s.Stack, dispel: s.Dispel, maxStacks: s.MaxStacks, end: s.End}
	}
	used := map[string]bool{}
	for _, m := range loadManuals(t).Manuals {
		for _, r := range m.Mechanics.Resources {
			used[r.Status] = true
		}
		for _, b := range m.Mechanics.Buffs {
			used[b.Status] = true
		}
		for _, s := range m.AssumeTarget {
			used[s] = true
		}
	}
	for id := range used {
		c, ok := cfg[id]
		if !ok {
			t.Errorf("status %s used by the manuals has no row in data/config/skill/status.yaml", id)
			continue
		}
		k := kernel[id]
		if k.category != c.category || k.stack != c.stack || k.dispel != c.dispel || k.maxStacks != c.maxStacks || !slices.Equal(k.end, c.end) {
			t.Errorf("status %s: kernel testdata %+v, config %+v", id, k, c)
		}
	}
	p := cfg["in_poison_field"]
	if p.category != "MARK" || !slices.Equal(p.end, []string{"EXPIRE", "LEAVE_AREA"}) {
		t.Errorf("in_poison_field row %+v, want MARK ending on EXPIRE and LEAVE_AREA", p)
	}
}
