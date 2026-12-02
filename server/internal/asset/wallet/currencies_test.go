package wallet

import "testing"

// The rows as data/config/eco/currencies.yaml has them: spirit stone per
// character, xuan jade per account (02_requirements/11 §2).
func TestCurrenciesFromRows(t *testing.T) {
	c, err := CurrenciesFromRows([]map[string]any{
		{"id": "spirit_stone", "scope": "CHARACTER"},
		{"id": "xuan_jade", "scope": "ACCOUNT"},
		{"id": "guild_fund", "scope": "GUILD"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]OwnerKind{"spirit_stone": OwnerCharacter, "xuan_jade": OwnerAccount} {
		if got, ok := c.Scope(id); !ok || got != want {
			t.Errorf("Scope(%q) = %q, %v; want %q", id, got, ok, want)
		}
	}
	if _, ok := c.Scope("guild_fund"); ok {
		t.Error("guild currencies have no wallet in this phase")
	}
	if _, ok := c.Scope("gold"); ok {
		t.Error("unknown currency has a scope")
	}
	if _, err := CurrenciesFromRows([]map[string]any{{"id": "x", "scope": "WORLD"}}); err == nil {
		t.Error("unknown scope accepted")
	}
	if _, err := CurrenciesFromRows([]map[string]any{{"scope": "CHARACTER"}}); err == nil {
		t.Error("row without id accepted")
	}
}
