package wallet

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Currencies maps currency config row IDs (currencies.id, the value stored
// in wallets.currency_id) to their owner scope (06_data/04 §10.1), and to
// what a result line shows of them (display_name_key, currency_id).
type Currencies struct {
	scope map[string]OwnerKind
	shown map[string]currencyShown
}

// currencyShown is a currency's result line identity (P2-B11b).
type currencyShown struct{ nameKey, code string }

// CurrenciesFromRows reads the active rows of the currencies table
// (gamedata Snapshot.ActiveRows("currencies")). A row without an id or with
// a scope other than CHARACTER or ACCOUNT is an error; GUILD wallets arrive
// with the guild phase.
func CurrenciesFromRows(rows []map[string]any) (Currencies, error) {
	out := Currencies{scope: make(map[string]OwnerKind, len(rows)), shown: make(map[string]currencyShown, len(rows))}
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
		nameKey, _ := row["display_name_key"].(string)
		code, _ := row["currency_id"].(string)
		out.shown[id] = currencyShown{nameKey: nameKey, code: code}
	}
	return out, nil
}

// Grants are the result lines (AssetCommandResult.costs or grants,
// P2-B11b) of committed entries: one currency line per entry, named by the
// currencies row's display_name_key, ref_id its currency_id, the amount
// positive whatever the direction, never bound. Nil for no entries.
func (c Currencies) Grants(ps []Posted) []*pb.RewardGrant {
	if len(ps) == 0 {
		return nil
	}
	out := make([]*pb.RewardGrant, len(ps))
	for i, p := range ps {
		s := c.shown[p.Currency]
		out[i] = &pb.RewardGrant{NameKey: s.nameKey, RefId: s.code, Amount: p.Amount}
	}
	return out
}

// Grants are the result lines of committed entries (Currencies.Grants).
func (l *Ledger) Grants(ps []Posted) []*pb.RewardGrant { return l.cur.Grants(ps) }

// Scope returns the owner kind of a currency.
func (c Currencies) Scope(currencyID string) (OwnerKind, bool) {
	k, ok := c.scope[currencyID]
	return k, ok
}
