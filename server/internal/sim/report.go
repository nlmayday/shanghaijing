// Package sim holds the shj-sim report model and the simulation and report
// functions the command and the workbench share (P0-D11–D14). Every number
// comes from a formula package called with parameters bound from the
// configuration; this package only lays results out.
package sim

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Report is one shj-sim report: identity header, tables and the review list.
type Report struct {
	Command       string    `json:"command"`
	ConfigHash    string    `json:"config_hash"`
	ConfigVersion string    `json:"config_version"`
	Seed          uint64    `json:"seed"`
	Overrides     []string  `json:"overrides"`
	GeneratedAt   string    `json:"generated_at"`
	Notes         []string  `json:"notes,omitempty"`
	Sections      []Section `json:"sections"`
	// Review lists what goes to the coordinator for a ruling (07_qa/02 §4.1).
	Review []string `json:"review,omitempty"`
}

// Section is one table.
type Section struct {
	Title   string     `json:"title"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// generatedPrefix starts the one header line that differs between runs.
const generatedPrefix = "生成时间："

// Markdown renders the report. Overrides are listed sorted so the same
// command gives the same bytes.
func (r Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# shj-sim %s\n\n", r.Command)
	fmt.Fprintf(&b, "- 配置版本：%s\n- 配置哈希：%s\n- 种子：%d\n", r.ConfigVersion, r.ConfigHash, r.Seed)
	ovs := append([]string(nil), r.Overrides...)
	sort.Strings(ovs)
	if len(ovs) == 0 {
		b.WriteString("- 参数覆盖：无\n")
	} else {
		b.WriteString("- 参数覆盖（只影响本次运行）：\n")
		for _, o := range ovs {
			fmt.Fprintf(&b, "  - `%s`\n", o)
		}
	}
	fmt.Fprintf(&b, "- %s%s\n", generatedPrefix, r.GeneratedAt)
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "\n> %s\n", n)
	}
	for _, s := range r.Sections {
		fmt.Fprintf(&b, "\n## %s\n\n| %s |\n|%s\n", s.Title, strings.Join(s.Columns, " | "), strings.Repeat(" --- |", len(s.Columns)))
		for _, row := range s.Rows {
			fmt.Fprintf(&b, "| %s |\n", strings.Join(row, " | "))
		}
	}
	b.WriteString("\n## 交主持人裁决\n\n")
	if len(r.Review) == 0 {
		b.WriteString("无。\n")
	}
	for _, x := range r.Review {
		fmt.Fprintf(&b, "- %s\n", x)
	}
	return b.String()
}

// JSON renders the machine-readable report.
func (r Report) JSON() ([]byte, error) {
	out := r
	out.Overrides = append([]string(nil), r.Overrides...)
	sort.Strings(out.Overrides)
	return json.MarshalIndent(out, "", "  ")
}

// StripGenerated drops the generated-at line, leaving what two runs of the
// same command and seed must share byte for byte.
func StripGenerated(md string) string {
	lines := strings.Split(md, "\n")
	out := lines[:0]
	for _, l := range lines {
		if !strings.HasPrefix(l, "- "+generatedPrefix) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
