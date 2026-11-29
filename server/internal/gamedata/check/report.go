package check

import (
	"fmt"
	"io"
	"strings"
)

// Outcome summarizes a line: 通过, 阻塞 N, 告警 N or — when not run.
func (r Result) Outcome() string {
	var block, warn int
	for _, f := range r.Findings {
		if f.Blocking {
			block++
		} else {
			warn++
		}
	}
	switch {
	case block > 0:
		return fmt.Sprintf("阻塞%d", block)
	case warn > 0:
		return fmt.Sprintf("告警%d", warn)
	case r.Status != StatusActive:
		return "—"
	case len(r.NoData) > 0:
		return "范围内通过"
	}
	return "通过"
}

// Describe is the description column: the catalog title, plus the reason a
// check is not enabled.
func (r Result) Describe() string {
	if r.Reason != "" {
		return r.Title + "（" + r.Reason + "）"
	}
	return r.Title
}

// WriteText prints the human report: one line per catalog id (id, status,
// outcome, description), the extra checks, then every finding indented under
// a details section.
func (rep Report) WriteText(w io.Writer) {
	mode := "开发"
	if rep.Release || rep.Identity.Release {
		mode = "发布"
	}
	hash := rep.Identity.ConfigHash
	if len(hash) > 12 {
		hash = hash[:12]
	}
	fmt.Fprintf(w, "shj-cfg check  config_version=%s  config_hash=%s  模式=%s  草稿对象=%d\n\n",
		rep.Identity.ConfigVersion, hash, mode, rep.Drafts)
	fmt.Fprintln(w, "编号          状态          结果    说明")
	extraHeader := false
	for _, r := range rep.Results {
		if r.Extra && !extraHeader {
			fmt.Fprintln(w, "\n附加检查（不在 06_data/04§16 编号表内，发布时同样拒绝）：")
			extraHeader = true
		}
		prefix := ""
		if r.Extra {
			prefix = "  "
		}
		fmt.Fprintf(w, "%s%-13s %s %-7s %s\n", prefix, r.ID, pad(string(r.Status), 13), r.Outcome(), r.Describe())
		for _, p := range r.Pending {
			fmt.Fprintf(w, "      待启用：%s\n", p)
		}
		for _, n := range r.NoData {
			fmt.Fprintf(w, "      尚无数据：%s\n", n)
		}
	}
	if len(rep.Schema) > 0 {
		fmt.Fprintf(w, "\n文件与 Schema 问题（%d）：\n", len(rep.Schema))
		for _, f := range rep.Schema {
			fmt.Fprintf(w, "  %s\n", f)
		}
	}
	var details []string
	for _, r := range rep.Results {
		for _, f := range r.Findings {
			tag := "阻塞"
			if !f.Blocking {
				tag = "告警"
			}
			details = append(details, fmt.Sprintf("  [%s] %s", tag, f))
		}
	}
	if len(details) > 0 {
		fmt.Fprintf(w, "\n明细（%d）：\n%s\n", len(details), strings.Join(details, "\n"))
	}
}

// pad right-pads to a display width, counting CJK characters as two columns.
func pad(s string, width int) string {
	n := 0
	for _, r := range s {
		if r > 0x2E80 {
			n += 2
		} else {
			n++
		}
	}
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}
