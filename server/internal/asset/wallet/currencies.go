package wallet

import "fmt"

// Currencies maps currency config row IDs (currencies.id, the value stored
// in wallets.currency_id) to their owner scope (06_data/04 §10.1).
type Currencies struct {
	scope map[string]OwnerKind
}

// CurrenciesFromRows reads the active rows of the currencies table
// (gamedata Snapshot.ActiveRows("currencies")). A row without an id or with
// a scope other than CHARACTER or ACCOUNT is an error; GUILD wallets arrive
// with the guild phase.
func CurrenciesFromRows(rows []map[string]any) (Currencies, error) {
	out := Currencies{scope: make(map[string]OwnerKind, len(rows))}
	for i, row := range rows {
		id, _ := row["id"].(string)
		scope, _ := row["scope"].(string)
		if id == "" {
			return Currencies{}, fmt.Errorf("wallet: currencies row %d has no id", i)
		}
		switch k := OwnerKind(scope); k {
		case OwnerCharacter, OwnerAccount:
			out.scope[id] = k
		case "GUILD":
			// guild funds are a later phase (05_technology/02 §2 type 60)
		default:
			return Currencies{}, fmt.Errorf("wallet: currency %q has scope %q", id, scope)
		}
	}
	return out, nil
}

// Scope returns the owner kind of a currency.
func (c Currencies) Scope(currencyID string) (OwnerKind, bool) {
	k, ok := c.scope[currencyID]
	return k, ok
}
