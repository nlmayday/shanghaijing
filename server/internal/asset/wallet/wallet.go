// Package wallet is the wallet and ledger of the asset kernel (P2-B02;
// 05_technology/02 §4). Every balance change is one immutable entry written
// in the same database transaction as the balance update; there is no
// function that sets a balance directly. Reversals are new entries that
// reference the original. Reservations (05_technology/02 §1.1) live in the
// map loop's memory and are modelled by Reservations.
//
// Tables: wallets (00011) and wallet_entries (00012), see
// server/internal/persist/README.md §8.7–§8.8.
package wallet

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// OwnerKind is who holds a wallet: a character or an account
// (currencies.scope in 06_data/04 §10.1).
type OwnerKind string

// Owner kinds.
const (
	OwnerCharacter OwnerKind = "CHARACTER"
	OwnerAccount   OwnerKind = "ACCOUNT"
)

// Direction is the side of an entry.
type Direction string

// Entry directions (wallet_entries.direction).
const (
	Credit Direction = "CREDIT"
	Debit  Direction = "DEBIT"
)

// SourceClass is the origin category of an entry (06_data/03 §2).
type SourceClass string

// Source classes, the full enum of 06_data/03 §2.
const (
	SourceNatural      SourceClass = "NATURAL"
	SourceAuto         SourceClass = "AUTO"
	SourceQuest        SourceClass = "QUEST"
	SourceCraft        SourceClass = "CRAFT"
	SourceStore        SourceClass = "STORE"
	SourceActivity     SourceClass = "ACTIVITY"
	SourceSocial       SourceClass = "SOCIAL"
	SourcePayment      SourceClass = "PAYMENT"
	SourceGM           SourceClass = "GM"
	SourceCompensation SourceClass = "COMPENSATION"
	SourceMigration    SourceClass = "MIGRATION"
	SourceTest         SourceClass = "TEST"
	// SourceSink is the destination class of consumption (ISS-280③, 总指挥
	// 2026-12-09): a debit that leaves the economy, always with a
	// SinkSubclass. 06_data/03 §2 lists only origin classes.
	SourceSink SourceClass = "SINK"
	// SourceVendorSale is the class of the proceeds of a sale to an NPC
	// (ISS-306①, 总指挥 2026-12-14): the settlement of the vendor liability
	// accrued when the piece was generated, no new output. The entry
	// carries the sold instance's own source class in Origin, so the
	// proceeds can be read apart and still be counted into that source's
	// account (02_requirements/00 §3 note).
	SourceVendorSale SourceClass = "VENDOR_SALE"
)

var validSources = map[SourceClass]bool{
	SourceNatural: true, SourceAuto: true, SourceQuest: true, SourceCraft: true, SourceStore: true,
	SourceActivity: true, SourceSocial: true, SourcePayment: true, SourceGM: true,
	SourceCompensation: true, SourceMigration: true, SourceTest: true, SourceSink: true, SourceVendorSale: true,
}

// Valid reports whether s is one of the twelve source classes of 06_data/03
// §2, the destination class SINK or the sale class VENDOR_SALE.
func (s SourceClass) Valid() bool { return validSources[s] }

// SinkSubclass is the kind of a SINK entry (wallet_entries.sink_subclass).
type SinkSubclass string

// Sink subclasses.
const (
	// SinkServiceFee: an NPC service fee (region teleport now, later NPC
	// services).
	SinkServiceFee SinkSubclass = "SERVICE_FEE"
	// SinkNPCShop: an NPC shop purchase (ISS-300①, 总指挥 2026-12-14), kept
	// apart from the service fees.
	SinkNPCShop SinkSubclass = "NPC_SHOP"
	// SinkManualSwitch: the manual switch fee (P2-A09, 06 §11; 00053).
	SinkManualSwitch SinkSubclass = "MANUAL_SWITCH"
)

// Valid reports whether k is a known sink subclass.
func (k SinkSubclass) Valid() bool {
	return k == SinkServiceFee || k == SinkNPCShop || k == SinkManualSwitch
}

// TestMarked reports whether s marks test assets (GM or TEST, the same rule
// as items.test_marked, P2-S06).
func (s SourceClass) TestMarked() bool { return s == SourceGM || s == SourceTest }

// Errors. Callers map them to player error codes; the asset is unchanged
// whenever one is returned.
var (
	ErrSourceMissing      = errors.New("wallet: source class missing or unknown")
	ErrInvalidPosting     = errors.New("wallet: invalid posting")
	ErrInsufficientFunds  = errors.New("wallet: insufficient funds")
	ErrDuplicateLeg       = errors.New("wallet: entry for this business_type + business_id + leg already exists")
	ErrWalletNotFound     = errors.New("wallet: wallet not found")
	ErrEntryNotFound      = errors.New("wallet: entry not found")
	ErrAlreadyReversed    = errors.New("wallet: entry already reversed")
	ErrUnknownCurrency    = errors.New("wallet: unknown currency")
	ErrScopeMismatch      = errors.New("wallet: currency scope does not match the owner kind")
	ErrTestSourceLive     = errors.New("wallet: GM or TEST sourced credit into a non-test account's wallet")
	ErrReservationInvalid = errors.New("wallet: invalid reservation")
	ErrMarksMissing       = errors.New("wallet: test mark of the wallet not resolved before the transaction")
	ErrCompensationAudit  = errors.New("wallet: COMPENSATION entry without ticket ID or audit record")
	ErrSinkClass          = errors.New("wallet: SINK must be a debit (or the reversal of a SINK debit) with a known subclass, and only SINK has one")
	ErrVendorSaleClass    = errors.New("wallet: VENDOR_SALE must be a credit (or the reversal of a VENDOR_SALE credit) with the sold instance's source class, and only VENDOR_SALE has one")
)

// Posting is one requested change of one wallet. The ledger computes the
// before and after balances under the wallet's row lock.
type Posting struct {
	WalletID     int64
	Direction    Direction
	Amount       int64
	BusinessType string
	BusinessID   string
	// Leg distinguishes the wallets of one business; convention
	// "<char|acct>:<id>:<purpose>" (persist README §8.8).
	Leg          string
	Counterparty string
	Source       SourceClass
	RequestID    string
	RootEventID  string
	ConfigHash   string
	// MapID is where the change happened, empty when not in a map
	// (wallet.entry.posted map_id).
	MapID string
	// TicketID and AuditRef are the support ticket and the GM audit record
	// behind a COMPENSATION entry; both are required for that source and
	// stored on the entry (DEC-2026-166, 05_technology/02 §14).
	TicketID string
	AuditRef string
	// SinkSubclass is required for, and only for, Source SINK (a debit).
	SinkSubclass SinkSubclass
	// Origin is the sold instance's own source class (items.source_class,
	// e.g. NATURAL or STARTER), required for, and only for, Source
	// VENDOR_SALE (ISS-306①).
	Origin string
}

// Validate checks the posting before any database work.
func (p Posting) Validate() error { return p.validate(false) }

// validate checks the posting; reversal allows the one SINK credit there
// is, the reversal of a SINK debit (ISS-300①: same class, no new output).
func (p Posting) validate(reversal bool) error {
	if !p.Source.Valid() {
		return fmt.Errorf("%w: %q", ErrSourceMissing, p.Source)
	}
	switch {
	case p.WalletID <= 0:
		return fmt.Errorf("%w: wallet id %d", ErrInvalidPosting, p.WalletID)
	case p.Direction != Credit && p.Direction != Debit:
		return fmt.Errorf("%w: direction %q", ErrInvalidPosting, p.Direction)
	case p.Amount <= 0:
		return fmt.Errorf("%w: amount %d", ErrInvalidPosting, p.Amount)
	case p.BusinessType == "" || p.BusinessID == "" || p.Leg == "":
		return fmt.Errorf("%w: business_type, business_id and leg are required", ErrInvalidPosting)
	case p.RequestID == "" || p.RootEventID == "":
		return fmt.Errorf("%w: request_id and root_event_id are required", ErrInvalidPosting)
	case p.Source == SourceCompensation &&
		(strings.TrimSpace(p.TicketID) == "" || strings.TrimSpace(p.AuditRef) == ""):
		return fmt.Errorf("%w: ticket %q, audit %q", ErrCompensationAudit, p.TicketID, p.AuditRef)
	}
	if err := p.validateSink(reversal); err != nil {
		return err
	}
	return p.validateVendorSale(reversal)
}

// validateVendorSale: VENDOR_SALE and an origin go together; the origin is
// an instance source class, never a sale or a sink; VENDOR_SALE is a
// credit, a debit only as the reversal of a sale (the buyback, ISS-306①).
func (p Posting) validateVendorSale(reversal bool) error {
	sale := p.Source == SourceVendorSale
	wantDir := Credit
	if reversal {
		wantDir = Debit
	}
	badOrigin := p.Origin == string(SourceVendorSale) || p.Origin == string(SourceSink)
	if sale != (p.Origin != "") || (sale && (p.Direction != wantDir || badOrigin)) {
		return fmt.Errorf("%w: source %s, direction %s, origin %q", ErrVendorSaleClass, p.Source, p.Direction, p.Origin)
	}
	return nil
}

func (p Posting) validateSink(reversal bool) error {
	sink := p.Source == SourceSink
	wantDir := Debit
	if reversal {
		wantDir = Credit
	}
	if sink != (p.SinkSubclass != "") || (sink && (p.Direction != wantDir || !p.SinkSubclass.Valid())) {
		return fmt.Errorf("%w: source %s, direction %s, subclass %q", ErrSinkClass, p.Source, p.Direction, p.SinkSubclass)
	}
	return nil
}

// apply returns the balance after the posting, or ErrInsufficientFunds.
func (p Posting) apply(before int64) (int64, error) {
	if p.Direction == Credit {
		return before + p.Amount, nil
	}
	if before < p.Amount {
		return before, fmt.Errorf("%w: balance %d, debit %d", ErrInsufficientFunds, before, p.Amount)
	}
	return before - p.Amount, nil
}

// Wallet is one wallet row.
type Wallet struct {
	ID        int64
	OwnerKind OwnerKind
	OwnerID   int64
	Currency  string
	Balance   int64
	Version   int64
}

// Entry is one committed wallet entry.
type Entry struct {
	ID              int64
	WalletID        int64
	Currency        string
	Direction       Direction
	Amount          int64
	BalanceBefore   int64
	BalanceAfter    int64
	BusinessType    string
	BusinessID      string
	Leg             string
	Counterparty    string
	Source          SourceClass
	RequestID       string
	RootEventID     string
	ReversesEntryID int64 // 0 when the entry is not a reversal
	ConfigHash      string
	TicketID        string       // COMPENSATION only
	AuditRef        string       // COMPENSATION only
	SinkSubclass    SinkSubclass // SINK only
	Origin          string       // VENDOR_SALE only: the sold instance's source class
	CreatedAt       time.Time
}

// Signed returns the entry's effect on the balance.
func (e Entry) Signed() int64 {
	if e.Direction == Credit {
		return e.Amount
	}
	return -e.Amount
}
