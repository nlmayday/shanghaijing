package wallet

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-C12b: one ledger row becomes one WalletEntryView; the reason comes
// from the business type (and, for a reversal, the class it reverses in).
func TestEntryViewOfEntry(t *testing.T) {
	at := time.UnixMilli(1_700_000_000_123)
	e := Entry{ID: 42, Currency: "spirit_stone", Direction: Credit, Amount: 7, BalanceBefore: 3, BalanceAfter: 10,
		BusinessType: "KILL_SETTLEMENT", Counterparty: "m_wolf", Source: SourceNatural, RequestID: "kill:9",
		RootEventID: "root:9", CreatedAt: at}
	v := EntryView(e)
	if v.GetEntryId() != 42 || v.GetCurrencyId() != "spirit_stone" || v.GetDirection() != pb.WalletDirection_WALLET_DIRECTION_GAIN ||
		v.GetAmount() != 7 || v.GetBalanceAfter() != 10 || v.GetSourceClass() != pb.SourceClass_SOURCE_CLASS_NATURAL ||
		v.GetReason() != pb.WalletEntryReason_WALLET_ENTRY_REASON_KILL || v.GetRequestId() != "kill:9" ||
		v.GetRootEventId() != "root:9" || v.GetCreatedAtUnixMs() != at.UnixMilli() || v.GetCounterpartyRef() != "m_wolf" ||
		v.GetSourceNameKey() != "" {
		t.Fatalf("kill entry view %v", v)
	}
	e.BusinessType, e.Direction, e.Counterparty, e.Source, e.SinkSubclass = "SHOP_BUY", Debit, "offer_1", SourceSink, SinkNPCShop
	v = EntryView(e)
	if v.GetDirection() != pb.WalletDirection_WALLET_DIRECTION_LOSS || v.GetCounterpartyRef() != "" ||
		v.GetSourceClass() != pb.SourceClass_SOURCE_CLASS_SINK || v.GetReason() != pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUY {
		t.Fatalf("shop entry view %v", v)
	}
	views := EntryViews([]Posted{{Entry: Entry{ID: 1}}, {Entry: Entry{ID: 2}}})
	if len(views) != 2 || views[0].GetEntryId() != 1 || views[1].GetEntryId() != 2 {
		t.Fatalf("views %v", views)
	}
	if EntryViews(nil) != nil {
		t.Error("no entries gave views")
	}
}

func TestReasonOfEntries(t *testing.T) {
	R := func(n string) pb.WalletEntryReason {
		return pb.WalletEntryReason(pb.WalletEntryReason_value["WALLET_ENTRY_REASON_"+n])
	}
	for _, c := range []struct {
		e    Entry
		want pb.WalletEntryReason
	}{
		{Entry{BusinessType: "QUEST_REWARD", Source: SourceQuest}, R("QUEST_REWARD")},
		{Entry{BusinessType: "TUTORIAL_REWARD", Source: SourceQuest}, R("TUTORIAL_REWARD")},
		{Entry{BusinessType: "SHOP_SELL", Source: SourceVendorSale}, R("SHOP_SELL")},
		{Entry{BusinessType: "TELEPORT", Source: SourceSink, SinkSubclass: SinkServiceFee}, R("TELEPORT_FEE")},
		{Entry{BusinessType: "MANUAL_SWITCH", Source: SourceSink, SinkSubclass: SinkManualSwitch}, R("MANUAL_SWITCH_FEE")},
		// the undo refunds a shop purchase by reversing it in SINK / NPC_SHOP
		{Entry{BusinessType: BusinessReversal, Source: SourceSink, SinkSubclass: SinkNPCShop}, R("SHOP_BUY_UNDO")},
		// the buyback repays a sale by reversing it in VENDOR_SALE
		{Entry{BusinessType: BusinessReversal, Source: SourceVendorSale}, R("SHOP_BUYBACK")},
		{Entry{BusinessType: BusinessReversal, Source: SourceNatural}, R("REVERSAL")},
		{Entry{BusinessType: "GM_GRANT", Source: SourceGM}, R("GM_GRANT")},
		{Entry{BusinessType: "ANY_TEST", Source: SourceTest}, R("GM_GRANT")},
		{Entry{BusinessType: "KILL_SETTLEMENT", Source: SourceCompensation}, R("COMPENSATION")},
		{Entry{BusinessType: "NOT_A_BUSINESS", Source: SourceNatural}, R("UNSPECIFIED")},
	} {
		if got := Reason(c.e); got != c.want {
			t.Errorf("Reason(%s %s %s) = %v, want %v", c.e.BusinessType, c.e.Source, c.e.SinkSubclass, got, c.want)
		}
	}
}

// Every ledger source class has its protocol value (SINK 14 and
// VENDOR_SALE 15 included).
func TestEverySourceClassHasProtoValue(t *testing.T) {
	for s := range validSources {
		if sourceProto(s) == pb.SourceClass_SOURCE_CLASS_UNSPECIFIED {
			t.Errorf("source class %s has no protocol value", s)
		}
	}
}

// dynamicBusinessSites are the postings whose business type is computed
// at run time; each lists the business types it can write. A new
// computed site fails TestReasonCoversBusinessTypesInUse until listed.
var dynamicBusinessSites = map[string][]string{
	"internal/domain/loadout/commands.go":   {"MANUAL_SWITCH"},                   // tx.OperationName(MANUAL_SWITCH)
	"internal/domain/transport/teleport.go": {"TELEPORT"},                        // tx.OperationName(TELEPORT)
	"internal/domain/reward/settle.go":      {"QUEST_REWARD", "TUTORIAL_REWARD"}, // origin.business
}

// The mapping covers every business type the server posts with: the
// postings (wallet.Posting literals) of all non-test server code are
// scanned, and each business type must map to a reason other than
// UNSPECIFIED.
func TestReasonCoversBusinessTypesInUse(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	used, dynamic := scanPostings(t, root)
	for file := range dynamic {
		if _, ok := dynamicBusinessSites[file]; !ok {
			t.Errorf("%s posts with a computed business type: list it in dynamicBusinessSites", file)
		}
	}
	for _, list := range dynamicBusinessSites {
		used = append(used, list...)
	}
	if !slices.Contains(used, "KILL_SETTLEMENT") || !slices.Contains(used, "SHOP_BUY") || !slices.Contains(used, BusinessReversal) {
		t.Fatalf("scan found %v: the scanner misses postings", used)
	}
	for _, b := range used {
		if got := Reason(Entry{BusinessType: b, Source: SourceNatural}); got == pb.WalletEntryReason_WALLET_ENTRY_REASON_UNSPECIFIED {
			t.Errorf("business type %s has no WalletEntryReason", b)
		}
	}
}

// scanPostings returns the resolved business types of every Posting
// literal under root (non-test files) and the files with unresolved ones.
func scanPostings(t *testing.T, root string) ([]string, map[string]bool) {
	t.Helper()
	consts := map[string]string{} // const name → string value, server wide
	type site struct {
		file string
		expr ast.Expr
	}
	var sites []site
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "gen" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for i, name := range x.Names {
					if i < len(x.Values) {
						if lit, ok := x.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							consts[name.Name], _ = strconv.Unquote(lit.Value)
						}
					}
				}
			case *ast.CompositeLit:
				if isPostingType(x.Type) {
					for _, el := range x.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "BusinessType" {
								sites = append(sites, site{filepath.ToSlash(rel), kv.Value})
							}
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var used []string
	dynamic := map[string]bool{}
	for _, s := range sites {
		if v, ok := resolveString(s.expr, consts); ok {
			used = append(used, v)
		} else {
			dynamic[s.file] = true
		}
	}
	return used, dynamic
}

func isPostingType(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == "Posting"
	case *ast.SelectorExpr:
		return x.Sel.Name == "Posting"
	}
	return false
}

func resolveString(e ast.Expr, consts map[string]string) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.Ident:
		v, ok := consts[x.Name]
		return v, ok
	case *ast.SelectorExpr:
		if _, pkg := x.X.(*ast.Ident); pkg {
			if v, ok := consts[x.Sel.Name]; ok {
				return v, true
			}
		}
	}
	return "", false
}
