package main

import "time"

// Category is one kind of discrepancy of P2-D12. Any finding blocks
// (07_qa/02 §5: 任何差异均是阻塞，而非允许误差).
type Category string

// The eight categories of the task, in report order.
const (
	CatTwoPlaces      Category = "TWO_PLACES"
	CatNoPlace        Category = "NO_PLACE"
	CatWalletSum      Category = "WALLET_SUM"
	CatNegative       Category = "NEGATIVE_BALANCE"
	CatNoGenesis      Category = "NO_GENESIS"
	CatStackLedger    Category = "STACK_LEDGER"
	CatGroundOverdue  Category = "GROUND_OVERDUE"
	CatBuybackOverdue Category = "BUYBACK_OVERDUE"
	// ISS-396①: a xian or shen soul that is not a real wild drop (AGENTS.md
	// §4 red line), and a source class the report cannot group.
	CatSoulRedLine        Category = "SOUL_RED_LINE"
	CatUnclassifiedSource Category = "UNCLASSIFIED_SOURCE"
	// ISS-407⑤: a live instance a test account holds without the test mark.
	CatTestUnmarked Category = "TEST_UNMARKED"
	// ISS-408⑤: a formal character's bag or character warehouse whose
	// capacity is not the free capacity of its node plus its paid slots.
	CatCapacity Category = "CAPACITY"
)

// Categories lists every category in report order.
var Categories = []Category{CatTwoPlaces, CatNoPlace, CatWalletSum, CatNegative, CatNoGenesis, CatStackLedger,
	CatGroundOverdue, CatBuybackOverdue, CatSoulRedLine, CatUnclassifiedSource, CatTestUnmarked,
	CatCapacity}

var categoryLabels = map[Category]string{
	CatTwoPlaces:          "实例同时在两个位置",
	CatNoPlace:            "实例没有位置",
	CatWalletSum:          "钱包余额不等于分录累计",
	CatNegative:           "余额为负",
	CatNoGenesis:          "实例没有生成根事件",
	CatStackLedger:        "堆叠数量与账本不符",
	CatGroundOverdue:      "地面掉落已到期未销毁",
	CatBuybackOverdue:     "回购条目已到期未清理",
	CatSoulRedLine:        "仙品神品兽魂不是野外真实掉落",
	CatUnclassifiedSource: "来源类未归类",
	CatTestUnmarked:       "测试账号名下有未带测试标记的实例",
	CatCapacity:           "正式角色容量不等于节点免费容量加付费格数",
}

// Label is the category's Chinese name in the report.
func (c Category) Label() string {
	if l, ok := categoryLabels[c]; ok {
		return l
	}
	return string(c)
}

// Finding is one discrepancy: its category, the row it is about ("item
// 12", "wallet 801", "drop 503", "buyback 604") and what is wrong.
type Finding struct {
	Category Category
	Subject  string
	Detail   string
}

// State is the committed asset state the checks read, as of AsOf.
type State struct {
	AsOf time.Time
	// Grace is how long an expiry may stay open before it is a finding
	// (RECONCILE-V1 reconcile.expiry_grace_ms, ISS-396③).
	Grace    time.Duration
	Items    []Item
	Wallets  []Wallet
	Drops    []Drop
	Buybacks []Buyback
	Claims   []Claim
	// Souls are the soul instances; SoulsChecked is false while the store
	// has no soul instance table (items hold only EQUIPMENT and STACK).
	// DropOnlyQualities are the qualities whose natural source rule is
	// DROP_ONLY (item/qualities: xian, shen).
	Souls             []Soul
	SoulsChecked      bool
	DropOnlyQualities map[string]bool
	// Capacities are the characters' bags and character warehouses with
	// their realm nodes (ISS-408⑤); FreeCapacity is the configured free
	// capacity of a kind at a node (account/inventory_rules), nil skips
	// the check.
	Capacities   []Capacity
	FreeCapacity func(kind string, node int) int
}

// Capacity is one growing container (BAG, CHAR_WAREHOUSE) of a character:
// its stored capacity, the character's realm node and whether the account
// is a test account (GM node sets move test characters freely).
type Capacity struct {
	ContainerID int64
	Kind        string
	CharacterID int64
	Capacity    int
	Node        int
	TestAccount bool
}

// Soul is one soul instance: its quality, source class and whether its
// producing ledger row is a wild kill settlement.
type Soul struct {
	ID       int64
	Quality  string
	Source   string
	KillRoot bool
}

// Item is one row of items with its ledger (item_events) folded in.
type Item struct {
	ID           int64
	Kind         string
	Template     string
	Source       string
	Location     string
	RootEvent    string
	Amount       int64
	ContainerID  int64
	RefID        int64
	OwnerChar    int64
	OwnerAccount int64
	// TestMarked is items.test_marked; OwnerTest whether the owner
	// (character or account) is a test account (ISS-407).
	TestMarked bool
	OwnerTest  bool
	// Events is the number of ledger rows; Genesis whether one of them
	// creates the instance (CREATED, or the new half of a SPLIT, whose
	// amount before is 0); LedgerNet the sum of amount_after − amount_before.
	Events    int64
	Genesis   bool
	LedgerNet int64
}

// Wallet is one wallet with its entries folded in.
type Wallet struct {
	ID       int64
	Currency string
	Balance  int64
	Credits  int64
	Debits   int64
	// MinAfter is the lowest balance_before or balance_after of any entry
	// (0 without entries).
	MinAfter int64
	Entries  int64
}

// Drop is one ground drop (ground_drops).
type Drop struct {
	ID        int64
	ItemID    int64
	State     string
	ExpiresAt time.Time
}

// Buyback is one buyback entry (buyback_entries).
type Buyback struct {
	ID          int64
	ItemID      int64
	CharacterID int64
	State       string
	ExpiresAt   time.Time
}

// Claim is one pending claim (pending_claims).
type Claim struct {
	ID          int64
	CharacterID int64
	State       string
}

// Window is the flow time range [Since, Until); a zero Since is the
// beginning of the ledger.
type Window struct{ Since, Until time.Time }

// ItemOutput is the pieces produced in the window (CREATED and MERGED_IN
// ledger rows) of one source class and item kind, split by whether the
// holder is a test account and whether the producing row is a wild kill
// settlement (business KILL_SETTLEMENT of a committed kill_settlements row).
type ItemOutput struct {
	Source      string
	Kind        string
	TestAccount bool
	TestMarked  bool // items.test_marked (ISS-407⑧)
	KillRoot    bool
	Events      int64
	Pieces      int64
}

// WalletFlow is the wallet entries of the window summed by currency,
// business type, class and direction.
type WalletFlow struct {
	Currency     string
	BusinessType string
	Source       string
	SinkSubclass string
	Origin       string
	Direction    string
	Reversal     bool
	TestAccount  bool
	Count        int64
	Amount       int64
}

// HashCount is one configuration hash seen in the window's ledgers.
type HashCount struct {
	Hash string
	Rows int64
}

// Flows are the window's ledgers, summed.
type Flows struct {
	Items        []ItemOutput
	Wallet       []WalletFlow
	ConfigHashes []HashCount
}

// Database values the checks compare against (migrations 00010, 00027,
// 00035, 00043).
const (
	locGround   = "GROUND"
	locBuyback  = "NPC_BUYBACK_ESCROW"
	locClaim    = "PENDING_CLAIM"
	locConsumed = "CONSUMED"
	locDestroy  = "DESTROYED"

	buybackAvailable = "BUYBACK_AVAILABLE"
	dirCredit        = "CREDIT"
	dirDebit         = "DEBIT"
)

var (
	liveDropStates   = map[string]bool{"CREATED": true, "PROTECTED": true, "PUBLIC": true}
	openClaimStates  = map[string]bool{"DELIVERING": true, "AVAILABLE": true}
	containerHomes   = map[string]bool{"BAG": true, "EQUIPPED": true, "CHAR_WAREHOUSE": true, "ACCOUNT_WAREHOUSE": true, "GUILD_WAREHOUSE": true}
	referencedHomes  = map[string]bool{locGround: true, locBuyback: true, locClaim: true}
	terminalLocation = map[string]bool{locConsumed: true, locDestroy: true}
)
