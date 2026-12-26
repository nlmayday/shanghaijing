package loadout

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/loadoutdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// TestAccounts reads the account test mark (persist/accountdb), for the
// fee entry.
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Deps are the handlers' collaborators.
type Deps struct {
	Rules  Rules
	Ledger *wallet.Ledger
	Tests  TestAccounts
}

var (
	barCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN,
		pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED, pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID}
	switchCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_REALM_MANUAL_LOCKED,
		pb.ErrorCode_ERROR_CODE_REALM_MANUAL_SWITCH_COOLDOWN, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT}
)

// Register adds SKILL_LOADOUT_SET and MANUAL_SWITCH to reg.
func Register(reg *tx.Registry, d Deps) error {
	if d.Ledger == nil || d.Tests == nil || len(d.Rules.manuals) == 0 {
		return errors.New("loadout: Register needs the bound rules, the ledger and the test accounts")
	}
	lock := func(c tx.Command) ([]tx.LockKey, error) {
		return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
	}
	if err := reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET,
		Scope: tx.ScopeCharacter, Locks: lock, NoEvents: true, Codes: barCodes, Run: d.setBar}); err != nil {
		return err
	}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_MANUAL_SWITCH,
		Scope: tx.ScopeCharacter, Locks: lock, Events: []string{wallet.EventEntryPosted}, Codes: switchCodes,
		Run: d.switchManual})
}

// current is a character's locked loadout with what the rules need.
type current struct {
	class build.ClassID
	node  build.Node
	row   loadoutdb.Row
}

// load locks the character's loadout and reads its class and node; a
// character with no row has its class's first manual and the default bar
// the world fills on entering (rules/skill.DefaultBar, ISS-351).
func (d Deps) load(ctx context.Context, w *tx.Work) (current, error) {
	class, err := loadoutdb.Class(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return current{}, err
	}
	row, err := loadoutdb.Lock(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return current{}, err
	}
	node, err := loadoutdb.Node(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return current{}, err
	}
	c := current{class: build.ClassID(class), node: build.Node(node), row: row}
	if row.Version == 0 {
		m, ok := d.Rules.DefaultManual(c.class)
		if !ok {
			return current{}, fmt.Errorf("loadout: class %q of %d has no manual", class, w.Cmd.Actor)
		}
		c.row.Manual = string(m)
		c.row.Bar = ids(skill.DefaultBar(d.Rules.Skill, c.class, m, c.node)) // what the world filled (ISS-351)
	}
	return c, nil
}

// barCode checks a bar by slot for a character: each skill exists and is
// of the class (SKILL_UNKNOWN), is unlocked at the node
// (SKILL_NOT_UNLOCKED), and the bar passes the bar rules
// (SKILL_LOADOUT_INVALID). The rule broken comes with the code
// (AssetCommandResult.loadout_rejected, P2-A09b): the first skill of the
// failing check in slot order.
func (r Rules) barCode(c current, bar []build.SkillID) (pb.ErrorCode, *pb.LoadoutRejected) {
	for _, id := range bar {
		if id == "" {
			continue
		}
		sc, ok := skill.Find(r.Skill, id)
		switch {
		case !ok:
			return pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN, rejection(&skill.Violation{Kind: skill.ViolationUnknownSkill, Skill: id})
		case sc.Owner != string(c.class):
			return pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN, rejection(&skill.Violation{Kind: skill.ViolationOtherClass, Skill: id})
		case sc.UnlockNode > c.node:
			return pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED,
				rejection(&skill.Violation{Kind: skill.ViolationSkillLocked, Skill: id, Node: sc.UnlockNode})
		}
	}
	lo := build.Loadout{Node: c.node, Class: c.class, Manual: build.ManualID(c.row.Manual), SkillBar: bar}
	if err := skill.ValidateSlots(r.Skill, lo); err != nil {
		return pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID, rejection(err)
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

// violations maps the bar rule kinds to the protocol's. A manual not of
// the class is a MANUAL_SWITCH matter the bar never chooses; should the
// bar rules meet it, it reads SKILL_NOT_ALLOWED.
var violations = map[skill.ViolationKind]pb.LoadoutViolation{
	skill.ViolationSlotLocked:          pb.LoadoutViolation_LOADOUT_VIOLATION_SLOT_LOCKED,
	skill.ViolationManualNotOfClass:    pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED,
	skill.ViolationUnknownSkill:        pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED,
	skill.ViolationOtherClass:          pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED,
	skill.ViolationBasicAttack:         pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED,
	skill.ViolationSkillLocked:         pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_LOCKED,
	skill.ViolationDuplicate:           pb.LoadoutViolation_LOADOUT_VIOLATION_DUPLICATE,
	skill.ViolationFinisherWrongManual: pb.LoadoutViolation_LOADOUT_VIOLATION_FINISHER_WRONG_MANUAL,
	skill.ViolationCurrentManualLimit:  pb.LoadoutViolation_LOADOUT_VIOLATION_CURRENT_MANUAL_LIMIT,
	skill.ViolationOtherManualLimit:    pb.LoadoutViolation_LOADOUT_VIOLATION_OTHER_MANUAL_LIMIT,
}

// rejection is the LoadoutRejected of a bar rule violation; nil when err
// carries none.
func rejection(err error) *pb.LoadoutRejected {
	var v *skill.Violation
	if !errors.As(err, &v) {
		return nil
	}
	return &pb.LoadoutRejected{Violation: violations[v.Kind], SkillId: string(v.Skill), Node: uint32(v.Node)}
}

func (d Deps) setBar(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	body := w.Cmd.Body.GetSkillLoadoutSet()
	if body == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	c, err := d.load(ctx, w)
	if err != nil {
		return tx.Outcome{}, err
	}
	bar := make([]build.SkillID, 0, len(body.GetEquippedSkillIds()))
	for _, id := range body.GetEquippedSkillIds() {
		bar = append(bar, build.SkillID(id))
	}
	if code, why := d.Rules.barCode(c, bar); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		out := tx.Reject(code)
		out.LoadoutRejected = why
		return out, nil
	}
	next := c.row
	next.Bar, next.Version = ids(skill.TrimSlots(bar)), c.row.Version+1
	if err := loadoutdb.Save(ctx, w.Tx, w.Cmd.Actor, next, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(nil), nil
}

func (d Deps) switchManual(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	body := w.Cmd.Body.GetManualSwitch()
	if body == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	c, err := d.load(ctx, w)
	if err != nil {
		return tx.Outcome{}, err
	}
	to := build.ManualID(body.GetManualId())
	if code := d.Rules.switchCode(c, to); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return tx.Reject(code), nil
	}
	res, err := rrealm.ManualSwitchCost(d.Rules.Realm, switchState(c.row), c.node, w.Now)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("loadout: switch cost of %d: %w", w.Cmd.Actor, err)
	}
	if res.RejectReason != "" {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_REALM_MANUAL_SWITCH_COOLDOWN), nil
	}
	posted, refused, err := d.charge(ctx, w, res.Cost)
	if refused != 0 || err != nil {
		return tx.Reject(refused), err
	}
	next, removed := d.Rules.switched(c, to, res.State)
	if err := loadoutdb.Save(ctx, w.Tx, w.Cmd.Actor, next, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	views, err := assetview.Wallets(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("loadout: views: %w", err)
	}
	if len(posted) > 0 {
		w.AfterCommit(func() { d.Ledger.Announce(posted) })
	}
	done := tx.Success(views)
	done.Costs = d.Ledger.Grants(posted)
	done.WalletEntries = wallet.EntryViews(posted)
	done.LoadoutRemoved = ids(removed)
	return done, nil
}

// switchCode checks the target manual: one of the class's, not the
// current one (INVALID_ARGUMENT), and the character at its trial node
// (REALM_MANUAL_LOCKED).
func (r Rules) switchCode(c current, to build.ManualID) pb.ErrorCode {
	if !r.OfClass(c.class, to) || string(to) == c.row.Manual {
		return pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	}
	n, ok := skill.ManualUnlockNode(r.Skill, c.class, to)
	if !ok || c.node < n {
		return pb.ErrorCode_ERROR_CODE_REALM_MANUAL_LOCKED
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// switched is c's row after switching to manual to: the bar fitted to it
// (the skills still legal stay in their slots, ISS-351), the switch record
// st (trial, free realm, cooldown end); removed are the skills the fit
// took off, in slot order.
func (r Rules) switched(c current, to build.ManualID, st rrealm.SwitchState) (loadoutdb.Row, []build.SkillID) {
	bar := make([]build.SkillID, 0, len(c.row.Bar))
	for _, id := range c.row.Bar {
		bar = append(bar, build.SkillID(id))
	}
	fit := skill.FitBar(r.Skill, build.Loadout{Node: c.node, Class: c.class, Manual: to, SkillBar: bar})
	return loadoutdb.Row{Manual: string(to), Bar: ids(fit), TrialUsed: st.TrialUsed, FreeRealm: string(st.FreeUsedRealm),
		CooldownUntil: st.CooldownUntil.UTC(), Version: c.row.Version + 1}, skill.RemovedSkills(bar, fit)
}

// charge debits the fee in w's transaction; refused is WALLET_INSUFFICIENT
// when the balance, less the other in-flight commands' reservations, is
// short. A free switch posts nothing.
func (d Deps) charge(ctx context.Context, w *tx.Work, fee int64) ([]wallet.Posted, pb.ErrorCode, error) {
	if fee == 0 {
		return nil, 0, nil
	}
	test, err := d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return nil, 0, fmt.Errorf("loadout: test mark of account %d: %w", w.Cmd.Account, err)
	}
	wtx := walletdb.WithTx(w.Tx)
	wl, err := d.Ledger.OpenCharacterWallet(ctx, wtx, w.Cmd.Actor, FeeCurrency)
	if err != nil {
		return nil, 0, err
	}
	if wl.Balance-w.Cmd.Reserved[FeeCurrency] < fee {
		return nil, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT, nil
	}
	p := wallet.Posting{WalletID: wl.ID, Direction: wallet.Debit, Amount: fee,
		BusinessType: tx.OperationName(w.Cmd.Operation), BusinessID: w.Cmd.RequestID,
		Leg: fmt.Sprintf("char:%d:manual_switch", w.Cmd.Actor), Source: wallet.SourceSink,
		SinkSubclass: wallet.SinkManualSwitch, RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID,
		ConfigHash: w.ConfigHash}
	posted, err := d.Ledger.PostIn(ctx, wtx, wallet.TestMarks{wl.ID: test}, p)
	if errors.Is(err, wallet.ErrInsufficientFunds) {
		return nil, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT, nil
	}
	return posted, 0, err
}

// switchState is the switch record of a row.
func switchState(r loadoutdb.Row) rrealm.SwitchState {
	return rrealm.SwitchState{TrialUsed: r.TrialUsed, FreeUsedRealm: build.RealmID(r.FreeRealm), CooldownUntil: r.CooldownUntil}
}

func ids(bar []build.SkillID) []string {
	out := make([]string, 0, len(bar))
	for _, id := range bar {
		out = append(out, string(id))
	}
	return out
}
