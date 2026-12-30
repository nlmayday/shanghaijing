package main

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
)

// Header identifies a run: the build, the configuration it judged with,
// the time range and how the database was read.
type Header struct {
	Build         buildinfo.Info
	ConfigVersion string
	ConfigHash    string
	Window        Window
	AsOf          time.Time
	Grace         time.Duration
	Database      string // redacted URL
	ReadOnly      string // transaction_read_only inside the run's transaction
	GeneratedAt   time.Time
	DBHashes      []HashCount
	SoulsChecked  bool
	Scope         Scope
}

// Scope is how many rows the state checks read.
type Scope struct {
	Items, LiveItems, Wallets, Entries, LiveDrops, Buybacks int64
}

// ScopeOf counts the rows of one state.
func ScopeOf(s State) Scope {
	sc := Scope{Items: int64(len(s.Items)), Wallets: int64(len(s.Wallets)), LiveDrops: int64(len(s.Drops)),
		Buybacks: int64(len(s.Buybacks))}
	for _, it := range s.Items {
		if !terminalLocation[it.Location] {
			sc.LiveItems++
		}
	}
	for _, w := range s.Wallets {
		sc.Entries += w.Entries
	}
	return sc
}

// Report is everything the Markdown report shows.
type Report struct {
	Header      Header
	Findings    []Finding
	Sources     SourceSummary
	Currency    CurrencySummary
	SampleLimit int
}

// Counts returns the findings per category.
func (r Report) Counts() map[Category]int {
	out := map[Category]int{}
	for _, f := range r.Findings {
		out[f.Category]++
	}
	return out
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return "账本起点"
	}
	return t.UTC().Format(time.RFC3339)
}

// WriteReport writes the Markdown report.
func WriteReport(w io.Writer, r Report) {
	writeHeader(w, r)
	writeFindings(w, r)
	writeSources(w, r.Sources)
	writeCurrency(w, r.Currency)
}

func writeHeader(w io.Writer, r Report) {
	h := r.Header
	verdict := "无差异"
	if len(r.Findings) > 0 {
		verdict = fmt.Sprintf("有差异（%d 条，阻塞）", len(r.Findings))
	}
	fmt.Fprintf(w, "# 资产对账报告（P2-D12）\n\n结论：**%s**\n\n", verdict)
	fmt.Fprintf(w, "| 项 | 值 |\n|---|---|\n")
	fmt.Fprintf(w, "| 构建版本 | commit=%s built_at=%s |\n", h.Build.Commit, h.Build.BuiltAt)
	fmt.Fprintf(w, "| 构建时的配置哈希 | %s |\n", h.Build.ConfigHash)
	fmt.Fprintf(w, "| 对账使用的配置 | %s，config_hash %s |\n", h.ConfigVersion, h.ConfigHash)
	fmt.Fprintf(w, "| 流水时间范围 | [%s, %s) |\n", stamp(h.Window.Since), stamp(h.Window.Until))
	fmt.Fprintf(w, "| 状态核对截至 | %s（到期宽限 %s，RECONCILE-V1 reconcile.expiry_grace_ms） |\n", stamp(h.AsOf), h.Grace)
	sc := h.Scope
	fmt.Fprintf(w, "| 核对范围 | 实例 %d（未终态 %d），钱包 %d（分录 %d），在地掉落 %d，可回购条目 %d |\n",
		sc.Items, sc.LiveItems, sc.Wallets, sc.Entries, sc.LiveDrops, sc.Buybacks)
	fmt.Fprintf(w, "| 数据库 | %s |\n", h.Database)
	fmt.Fprintf(w, "| 读取方式 | 单个 REPEATABLE READ 只读事务，transaction_read_only=%s |\n", h.ReadOnly)
	soul := "已核对兽魂实例"
	if !h.SoulsChecked {
		soul = "未核对：库里还没有兽魂实例表（items 只有 EQUIPMENT、STACK，兽魂实例随 P3-B01 落地），本项暂无数据"
	}
	fmt.Fprintf(w, "| 兽魂红线 | %s |\n", soul)
	fmt.Fprintf(w, "| 生成时间 | %s |\n\n", stamp(h.GeneratedAt))
	if len(h.DBHashes) > 0 {
		fmt.Fprintf(w, "本时段账本里出现的配置哈希：\n\n| config_hash | 账本行数 |\n|---|---|\n")
		for _, c := range h.DBHashes {
			fmt.Fprintf(w, "| %s | %d |\n", c.Hash, c.Rows)
		}
		fmt.Fprintln(w)
	}
}

func writeFindings(w io.Writer, r Report) {
	counts := r.Counts()
	fmt.Fprintf(w, "## 差异\n\n| 类别 | 条数 |\n|---|---|\n")
	for _, c := range Categories {
		fmt.Fprintf(w, "| %s（%s） | %d |\n", c.Label(), c, counts[c])
	}
	fmt.Fprintln(w)
	for _, c := range Categories {
		if counts[c] == 0 {
			continue
		}
		fmt.Fprintf(w, "### %s：%d 条\n\n", c.Label(), counts[c])
		shown := 0
		for _, f := range r.Findings {
			if f.Category != c {
				continue
			}
			if r.SampleLimit > 0 && shown == r.SampleLimit {
				fmt.Fprintf(w, "- ……其余 %d 条未列出（-samples 调整）\n", counts[c]-shown)
				break
			}
			fmt.Fprintf(w, "- %s：%s\n", f.Subject, f.Detail)
			shown++
		}
		fmt.Fprintln(w)
	}
}

func writeSources(w io.Writer, s SourceSummary) {
	fmt.Fprintf(w, "## 物品产出按来源\n\n")
	fmt.Fprintf(w, "自然产出（根事件是野外击杀结算，不含测试来源与测试账号，ISS-396①）：**%d** 件；测试账号持有的自然产出另计 %d 件；带测试标记的掉落另计 %d 件（ISS-407⑧）。\n\n",
		s.NaturalPieces, s.NaturalTestAccountPieces, s.NaturalTestMarkedPieces)
	if len(s.Rows) == 0 {
		fmt.Fprintf(w, "本时段没有产出。\n\n")
		return
	}
	fmt.Fprintf(w, "| 分组 | 来源 | 种类 | 击杀根事件 | 产出行 | 件数 | 其中测试账号 | 归类理由 |\n|---|---|---|---|---|---|---|---|\n")
	for _, r := range s.Rows {
		kill := "否"
		if r.KillRoot {
			kill = "是"
		}
		fmt.Fprintf(w, "| %s | %s | %s | %s | %d | %d | %d | %s |\n", r.Group, r.Source, r.Kind, kill, r.Events, r.Pieces,
			r.TestAccountPieces, r.Reason)
	}
	fmt.Fprintln(w)
}

func writeCurrency(w io.Writer, s CurrencySummary) {
	fmt.Fprintf(w, "## 货币新增与回收按业务类型\n\n")
	if len(s.Rows) == 0 {
		fmt.Fprintf(w, "本时段没有钱包分录。\n")
		return
	}
	currencies := make([]string, 0, len(s.Totals)+len(s.TestAccountTotals))
	for c := range s.Totals {
		currencies = append(currencies, c)
	}
	for c := range s.TestAccountTotals {
		if !slices.Contains(currencies, c) {
			currencies = append(currencies, c)
		}
	}
	slices.Sort(currencies)
	fmt.Fprintf(w, "| 币种 | 类别 | 正式账号净额 | 测试账号净额 |\n|---|---|---|---|\n")
	for _, c := range currencies {
		for _, k := range kindOrder {
			if a, b := s.Totals[c][k], s.TestAccountTotals[c][k]; a != 0 || b != 0 {
				fmt.Fprintf(w, "| %s | %s | %d | %d |\n", c, k.Label(), a, b)
			}
		}
	}
	fmt.Fprintf(w, "\n| 币种 | 类别 | 业务类型 | 来源/去向 | 笔数 | 正式账号净额 | 测试账号净额 |\n|---|---|---|---|---|---|---|\n")
	for _, r := range s.Rows {
		fmt.Fprintf(w, "| %s | %s | %s | %s | %d | %d | %d |\n", r.Currency, r.Kind.Label(), r.BusinessType, r.Class,
			r.Count, r.Net, r.TestAccountNet)
	}
}
