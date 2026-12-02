package wallet

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func goodPosting() Posting {
	return Posting{WalletID: 1, Direction: Credit, Amount: 7, BusinessType: "KILL_SETTLEMENT",
		BusinessID: "death:1", Leg: "char:11:kill", Source: SourceNatural, RequestID: "death:1",
		RootEventID: "death:1", ConfigHash: "h"}
}

// P2-B02 测试先行：来源分类缺失的入账被拒（06_data/03 §2 来源必填）.
func TestPostingWithoutSourceClassIsRejected(t *testing.T) {
	if err := goodPosting().Validate(); err != nil {
		t.Fatalf("valid posting rejected: %v", err)
	}
	for _, src := range []SourceClass{"", "LUCK", "natural"} {
		p := goodPosting()
		p.Source = src
		if err := p.Validate(); !errors.Is(err, ErrSourceMissing) {
			t.Errorf("source %q: got %v, want ErrSourceMissing", src, err)
		}
	}
}

func TestPostingShapeIsValidated(t *testing.T) {
	cases := map[string]func(*Posting){
		"no wallet":        func(p *Posting) { p.WalletID = 0 },
		"set direction":    func(p *Posting) { p.Direction = "SET" },
		"zero amount":      func(p *Posting) { p.Amount = 0 },
		"negative amount":  func(p *Posting) { p.Amount = -5 },
		"no business type": func(p *Posting) { p.BusinessType = "" },
		"no business id":   func(p *Posting) { p.BusinessID = "" },
		"no leg":           func(p *Posting) { p.Leg = "" },
		"no request id":    func(p *Posting) { p.RequestID = "" },
		"no root event":    func(p *Posting) { p.RootEventID = "" },
	}
	for name, mutate := range cases {
		p := goodPosting()
		mutate(&p)
		if err := p.Validate(); !errors.Is(err, ErrInvalidPosting) {
			t.Errorf("%s: got %v, want ErrInvalidPosting", name, err)
		}
	}
}

// DEC-2026-166: GM top-ups of formal accounts go only through COMPENSATION,
// which must carry the support ticket and the audit record; missing either
// is refused before any database work.
func TestCompensationNeedsTicketAndAudit(t *testing.T) {
	p := goodPosting()
	p.Source = SourceCompensation
	for name, c := range map[string][2]string{"neither": {"", ""}, "no audit": {"T-1", ""},
		"no ticket": {"", "audit-1"}, "blank ticket": {"  ", "audit-1"}} {
		p.TicketID, p.AuditRef = c[0], c[1]
		if err := p.Validate(); !errors.Is(err, ErrCompensationAudit) {
			t.Errorf("%s: got %v, want ErrCompensationAudit", name, err)
		}
	}
	p.TicketID, p.AuditRef = "T-1", "audit-1"
	if err := p.Validate(); err != nil {
		t.Errorf("compensation with ticket and audit: %v", err)
	}
	gm := goodPosting()
	gm.Source = SourceGM
	if err := gm.Validate(); err != nil {
		t.Errorf("other sources need no ticket: %v", err)
	}
}

func TestApplyNeverGoesNegative(t *testing.T) {
	p := goodPosting()
	p.Direction, p.Amount = Debit, 10
	if _, err := p.apply(9); !errors.Is(err, ErrInsufficientFunds) {
		t.Errorf("debit 10 from 9: got %v, want ErrInsufficientFunds", err)
	}
	if got, err := p.apply(10); err != nil || got != 0 {
		t.Errorf("debit 10 from 10: got %d, %v; want 0", got, err)
	}
	p.Direction = Credit
	if got, _ := p.apply(5); got != 15 {
		t.Errorf("credit 10 onto 5: got %d, want 15", got)
	}
}

// P2-B02 测试先行：没有“直接设置余额”的函数. The only exported ways to change
// a balance are postings and reversals.
func TestNoFunctionSetsBalanceDirectly(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[*Ledger](), reflect.TypeFor[*Reservations]()} {
		for m := range typ.Methods() {
			name := strings.ToLower(m.Name)
			if strings.Contains(name, "setbalance") || strings.HasPrefix(name, "set") ||
				strings.Contains(name, "adjust") || strings.Contains(name, "overwrite") {
				t.Errorf("%s has %s: balances change only through entries", typ, m.Name)
			}
		}
	}
}

// P2-B02 测试先行：预留额——可用余额等于余额减预留；预留在事务结束时释放.
func TestReservationsReduceAvailableUntilReleased(t *testing.T) {
	r := NewReservations()
	const w, balance = int64(1), int64(100)
	if err := r.Reserve("req-1", w, balance, 60); err != nil {
		t.Fatalf("reserve 60 of 100: %v", err)
	}
	if got := r.Available(w, balance); got != 40 {
		t.Errorf("available after reserving 60 of 100 = %d, want 40", got)
	}
	if err := r.Reserve("req-2", w, balance, 50); !errors.Is(err, ErrInsufficientFunds) {
		t.Errorf("second reserve beyond available: got %v, want ErrInsufficientFunds", err)
	}
	if err := r.Reserve("req-1", w, balance, 1); !errors.Is(err, ErrReservationInvalid) {
		t.Errorf("same request reserving twice: got %v, want ErrReservationInvalid", err)
	}
	if err := r.Reserve("req-3", 2, balance, 30); err != nil {
		t.Errorf("another wallet is not affected: %v", err)
	}
	r.Release("req-1") // the transaction ended
	if got := r.Available(w, balance); got != balance {
		t.Errorf("available after release = %d, want %d", got, balance)
	}
	r.Release("req-1") // a duplicate result must not release twice
	if got := r.Reserved(2); got != 30 {
		t.Errorf("other wallet reserved = %d, want 30", got)
	}
	if err := r.Reserve("req-4", w, balance, 0); !errors.Is(err, ErrReservationInvalid) {
		t.Errorf("zero reservation: got %v, want ErrReservationInvalid", err)
	}
}
