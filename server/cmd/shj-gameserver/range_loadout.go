//go:build shjrange

package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Range-only settings of the character's realm node, manual and skill bar
// (P2-A10 and P2-F04 range rechecks): the range assembles no asset kernel,
// so nothing can commit a node or a loadout; these readers hand the world
// the asked ones on every join instead. Tool settings, not gameplay
// values; unset, the world keeps its defaults (initial node, the class's
// first manual, a filled bar).
const (
	envRangeNode   = "SHJ_RANGE_NODE"
	envRangeManual = "SHJ_RANGE_MANUAL"
	envRangeBar    = "SHJ_RANGE_BAR" // comma separated skill IDs, slot order
)

// rangeGrowth puts every character at one node.
type rangeGrowth struct{ node build.Node }

func (g rangeGrowth) Progress(context.Context, port.CharacterID) (port.Progress, error) {
	return port.Progress{Version: 1, Node: g.node}, nil
}

// rangeLoadouts gives every character one saved manual and bar.
type rangeLoadouts struct {
	manual build.ManualID
	bar    []build.SkillID
}

func (l rangeLoadouts) Loadout(context.Context, port.CharacterID) (port.SavedLoadout, error) {
	return port.SavedLoadout{Version: 1, Found: true, Manual: l.manual, Bar: append([]build.SkillID(nil), l.bar...)}, nil
}

// rangeProgression reads the settings; a nil reader keeps the world's
// default.
func rangeProgression(getenv func(string) string) (port.Growth, port.Loadouts, error) {
	var g port.Growth
	if v := strings.TrimSpace(getenv(envRangeNode)); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil || n == 0 {
			return nil, nil, fmt.Errorf("%s=%q：要正整数节点", envRangeNode, v)
		}
		g = rangeGrowth{node: build.Node(n)}
	}
	manual := strings.TrimSpace(getenv(envRangeManual))
	var bar []build.SkillID
	for _, s := range strings.Split(getenv(envRangeBar), ",") {
		if s = strings.TrimSpace(s); s != "" {
			bar = append(bar, build.SkillID(s))
		}
	}
	if manual == "" {
		if len(bar) > 0 {
			return nil, nil, fmt.Errorf("%s 需要同时给 %s", envRangeBar, envRangeManual)
		}
		return g, nil, nil
	}
	return g, rangeLoadouts{manual: build.ManualID(manual), bar: bar}, nil
}
