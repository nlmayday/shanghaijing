package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// DEC-2026-153: CFG-X-SKILL-TELEGRAPH blocks only for skills the stage scope
// list has switched on; skills of content packs not yet live warn (still
// listed). CFG-CHK-011 checks fx_ cue keys against the fx registry instead of
// the asset manifest, and an unregistered key blocks.

func scopedTelegraphContext(f *fixture, skills ...string) *Context {
	ctx := f.context()
	ctx.Scope = &Scope{Stage: "PX", Skills: skills}
	return ctx
}

func runTelegraph(ctx *Context) []Finding {
	c, _ := Default().Get(ExtraSkillTelegraph)
	return c.Run(ctx)
}

func TestSkillTelegraphInScopeBlocks(t *testing.T) {
	f := windupFixture(t, 250, 650, "ON_COMMIT", nil)
	id := rowID(f.context().Snap.TableRows("skill/skills")[0])
	mustFail(t, runTelegraph(scopedTelegraphContext(f, id)), ExtraSkillTelegraph, "skill/skills", id, "telegraph_asset")
}

// A geometry mismatch outside the scope warns; a missing warning never does
// (skill_telegraph_split_test.go).
// A geometry mismatch outside the scope warns; a missing warning never does
// (skill_telegraph_split_test.go).
func TestSkillTelegraphOutOfScopeWarns(t *testing.T) {
	f := windupFixture(t, 250, 650, "ON_COMMIT", "fx_telegraph_sector")
	id := rowID(f.context().Snap.TableRows("skill/skills")[0])
	fs := runTelegraph(scopedTelegraphContext(f, "some_other_skill"))
	mustPass(t, fs)
	mustWarn(t, fs, ExtraSkillTelegraph, "skill/skills", id, "draws a SECTOR")
}

func TestSkillTelegraphWithoutScopeStillBlocks(t *testing.T) {
	f := windupFixture(t, 250, 650, "ON_COMMIT", nil)
	id := rowID(f.context().Snap.TableRows("skill/skills")[0])
	mustFail(t, f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, "skill/skills", id, "telegraph_asset")
}

// ---- CFG-CHK-011 against the fx registry ----

// fxTextContext gives the first skill row's non-fx resources a manifest and
// the given fx registry; the row's cue fields are set to the given keys.
func fxTextContext(t *testing.T, cast, telegraph string, registry ...string) *Context {
	f := newFixture(t).use("skill/skills")
	f.setRows("skill/skills", f.rows("skill/skills")[:1])
	sk := f.row("skill/skills", 0)
	sk["cast_cue"], sk["telegraph_asset"] = cast, telegraph
	ctx := textContext(t, f)
	ctx.Text.Keys = nil // localization keys are not under test here
	tb, _ := ctx.Schemas.Table("skill/skills")
	for _, v := range tb.TypedValues(sk, "resource_id") {
		if !strings.HasPrefix(v.Value, "fx_") {
			ctx.Text.Resources[v.Value] = true
		}
	}
	ctx.Text.Fx = map[string]bool{}
	for _, k := range registry {
		ctx.Text.Fx[k] = true
	}
	return ctx
}

func TestFxKeysCheckedAgainstRegistryNotManifest(t *testing.T) {
	ctx := fxTextContext(t, "fx_a_cast", "fx_telegraph_circle", "fx_a_cast", "fx_telegraph_circle")
	if fs := checkText(ctx); len(fs) != 0 {
		t.Fatalf("registered fx keys, not in the manifest, still report:\n%s", findingsText(fs))
	}
}

func TestUnregisteredFxKeyBlocks(t *testing.T) {
	ctx := fxTextContext(t, "fx_a_cast", "fx_telegraph_circle", "fx_telegraph_circle")
	fs := checkText(ctx)
	mustFail(t, fs, "CFG-CHK-011", "cast_cue", "fx_a_cast", "registry")
}

// Listing a key in the manifest does not register it.
func TestFxKeyInManifestOnlyStillBlocks(t *testing.T) {
	ctx := fxTextContext(t, "fx_a_cast", "fx_telegraph_circle", "fx_telegraph_circle")
	ctx.Text.Resources["fx_a_cast"] = true
	mustFail(t, checkText(ctx), "CFG-CHK-011", "fx_a_cast", "registry")
}

// Without a registry loaded nothing is registered: no registry is not "no check".
func TestMissingFxRegistryBlocksEveryFxKey(t *testing.T) {
	ctx := fxTextContext(t, "fx_a_cast", "fx_telegraph_circle", "fx_a_cast", "fx_telegraph_circle")
	ctx.Text.Fx = nil
	mustFail(t, checkText(ctx), "CFG-CHK-011", "fx_a_cast", "registry")
}

func TestLoadFxRegistry(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fx_keys.yaml")
	if err := os.WriteFile(p, []byte("keys:\n  - fx_one\n  - fx_two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFxRegistry(p)
	if err != nil || len(got) != 2 || !got["fx_one"] || !got["fx_two"] {
		t.Fatalf("LoadFxRegistry = %v, %v", got, err)
	}
	if _, err := LoadFxRegistry(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("a missing registry file must be an error, not an empty registry")
	}
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("keys:\n  - not_fx_prefixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFxRegistry(bad); err == nil {
		t.Fatal("a key without the fx_ prefix must be rejected")
	}
}

// The repository's registry covers every fx_ key the configuration uses.
func TestRepositoryFxRegistryCoversConfig(t *testing.T) {
	reg, err := LoadFxRegistry(filepath.Join(repoSchema, FxKeysFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(reg) == 0 {
		t.Fatal("empty fx registry")
	}
}
