package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const chk011 = "CFG-CHK-011"

// TextCatalog is what CFG-CHK-011 resolves against: the localization keys
// and the resource IDs of the asset manifest.
type TextCatalog struct {
	Keys      map[string]bool `json:"-"`
	Resources map[string]bool `json:"-"`
	// Fx is the fx_ presentation registry (DEC-2026-153②): fx_ keys are not
	// asset manifest entries, each must be registered here. Nil registers
	// nothing, so every fx_ key then blocks.
	Fx map[string]bool `json:"-"`
}

// FxKeysFile is the fx registry list under data/schema.
const FxKeysFile = "_common/fx_keys.yaml"

const fxPrefix = "fx_"

// LoadFxRegistry reads {keys: [...]} (YAML or JSON). A missing file is an
// error, never an empty registry; every key carries the fx_ prefix.
func LoadFxRegistry(path string) (map[string]bool, error) {
	var raw struct {
		Keys []string `json:"keys"`
	}
	if err := readJSONish(path, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(raw.Keys))
	for _, k := range raw.Keys {
		if !strings.HasPrefix(k, fxPrefix) {
			return nil, fmt.Errorf("%s: key %q has no %s prefix", path, k, fxPrefix)
		}
		out[k] = true
	}
	return out, nil
}

// LoadTextCatalog reads {keys: [...], resources: [...]} (YAML or JSON).
func LoadTextCatalog(path string) (*TextCatalog, error) {
	var raw struct {
		Keys      []string `json:"keys"`
		Resources []string `json:"resources"`
	}
	if err := readJSONish(path, &raw); err != nil {
		return nil, err
	}
	tc := &TextCatalog{Keys: map[string]bool{}, Resources: map[string]bool{}}
	for _, k := range raw.Keys {
		tc.Keys[k] = true
	}
	for _, r := range raw.Resources {
		tc.Resources[r] = true
	}
	return tc, nil
}

func requireText(c *Context) string {
	if c.Text == nil {
		return "需要文案表与资源清单（shj-cfg check -text <清单>），客户端文案表与资源清单可导出后接入"
	}
	return ""
}

// checkText is CFG-CHK-011: every localization key and resource ID a row
// names exists. A missing warning or risk text (or telegraph asset) blocks;
// anything else, such as a decorative icon, warns.
func checkText(c *Context) []Finding {
	var out []Finding
	for _, name := range c.Snap.Tables() {
		tb, ok := c.Schemas.Table(name)
		if !ok {
			continue
		}
		for _, r := range c.Snap.TableRows(name) {
			if c.Scope != nil {
				// Under a stage scope list only its objects are checked; the
				// rest is reported as 尚无数据 (noDataText).
				if covered, in := c.Scope.covers(name, r.Data); !covered || !in {
					continue
				}
			}
			if k := str(r.Data, "display_name_key"); k != "" && c.Text.Keys != nil && !c.Text.Keys[k] {
				out = append(out, c.textFinding(r, "/display_name_key", "display_name_key", "localization key %s not found", k))
			}
			for _, v := range tb.TypedValues(r.Data, "key") {
				if c.Text.Keys != nil && !c.Text.Keys[v.Value] {
					out = append(out, c.textFinding(r, v.Path, v.Field, "localization key %s not found", v.Value))
				}
			}
			for _, v := range tb.TypedValues(r.Data, "resource_id") {
				if v.Field == "telegraph_asset" && legacyTelegraph(v.Value) {
					continue // CFG-X-SKILL-TELEGRAPH warns until P1-F03 replaces it
				}
				if strings.HasPrefix(v.Value, fxPrefix) {
					if !c.Text.Fx[v.Value] {
						f := fail(chk011, r, v.Path, "fx key %s (%s) is not in the fx registry (%s)", v.Value, v.Field, FxKeysFile)
						f.Blocking = true
						out = append(out, f)
					}
					continue
				}
				if !c.Text.Resources[v.Value] {
					out = append(out, c.textFinding(r, v.Path, v.Field, "resource %s not in the asset manifest", v.Value))
				}
			}
		}
	}
	return out
}

func (c *Context) textFinding(r gamedata.Row, path, field, format string, args ...any) Finding {
	f := fail(chk011, r, path, format, args...)
	f.Blocking = slices.Contains(c.Targets.CriticalTextKeys, field)
	if f.Blocking {
		f.Message += fmt.Sprintf(" (%s is a warning or risk text)", field)
	}
	return f
}
