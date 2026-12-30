package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// The P2 load report (make load-p2, P2-D11; P2-G04, P2-G06 read it): from
// a shj-bot run output, the abnormal exits, the error code distribution,
// the asset command latency quantiles and the stalls.

// errorPrefixes are the counter families that carry an error code.
var errorPrefixes = []string{"error.", "asset_code.", "refused.", "disconnect.", "reject."}

type botExit struct {
	Account string `json:"account"`
	Exit    string `json:"exit"`
}

type p2Report struct {
	StartedAt    string               `json:"started_at"`
	DurationS    float64              `json:"duration_s"`
	Bots         int                  `json:"bots"`
	Behavior     string               `json:"behavior"`
	ServerBuild  string               `json:"server_build"`
	ConfigHash   string               `json:"config_hash"`
	Abnormal     int                  `json:"abnormal_exits"`
	Stalls       int64                `json:"stalls"`
	Errors       int64                `json:"errors"`
	ErrorCodes   map[string]int64     `json:"error_codes"`
	AssetLatency map[string]quantiles `json:"asset_latency"`
	Exits        []botExit            `json:"exits"`
}

func buildP2Report(o runOutput) p2Report {
	r := p2Report{StartedAt: o.StartedAt, DurationS: o.DurationS, Bots: o.Bots, Behavior: o.Behavior, ServerBuild: o.ServerBuild,
		ConfigHash: o.ConfigHash, Abnormal: o.Abnormal, Stalls: o.Total.Counters["stall"], Errors: o.Total.Errors,
		ErrorCodes: map[string]int64{}, AssetLatency: map[string]quantiles{}, Exits: []botExit{}}
	for k, v := range o.Total.Counters {
		for _, p := range errorPrefixes {
			if strings.HasPrefix(k, p) {
				r.ErrorCodes[strings.TrimPrefix(k, p)] += v
			}
		}
	}
	for k, q := range o.Total.Latency {
		if k == classAsset || strings.HasPrefix(k, classAsset+".") {
			r.AssetLatency[k] = q
		}
	}
	for _, b := range o.PerBot {
		if b.Exit != "" {
			r.Exits = append(r.Exits, botExit{Account: b.Account, Exit: b.Exit})
		}
	}
	return r
}

func fnum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func renderP2Report(r p2Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# P2 负载报告（make load-p2）\n\n- 开始：%s，时长 %s 秒，机器人 %d，脚本 %s\n- 服务端构建 %s，配置哈希 %s\n\n",
		r.StartedAt, fnum(r.DurationS), r.Bots, r.Behavior, r.ServerBuild, r.ConfigHash)
	fmt.Fprintf(&b, "- 异常退出：%d\n- 卡死：%d\n- 错误计数：%d\n\n", r.Abnormal, r.Stalls, r.Errors)
	b.WriteString("## 资产命令延迟（毫秒）\n\n| 类别 | 次数 | P50 | P95 | P99 | 最大 |\n|---|---|---|---|---|---|\n")
	for _, k := range sortedKeys(r.AssetLatency) {
		q := r.AssetLatency[k]
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %s |\n", k, q.Count, fnum(q.P50Ms), fnum(q.P95Ms), fnum(q.P99Ms), fnum(q.MaxMs))
	}
	b.WriteString("\n## 错误码分布\n\n| 错误码 | 次数 |\n|---|---|\n")
	for _, k := range sortedKeys(r.ErrorCodes) {
		fmt.Fprintf(&b, "| %s | %d |\n", k, r.ErrorCodes[k])
	}
	b.WriteString("\n## 异常退出\n\n")
	if len(r.Exits) == 0 {
		b.WriteString("无\n")
	}
	for _, e := range r.Exits {
		fmt.Fprintf(&b, "- %s：%s\n", e.Account, e.Exit)
	}
	return b.String()
}

// cmdReportP2 is shj-bot report-p2 -run run.json -out report.md [-json report.json].
func cmdReportP2(args []string, errOut io.Writer) int {
	fs := flag.NewFlagSet("report-p2", flag.ContinueOnError)
	fs.SetOutput(errOut)
	runFile := fs.String("run", "", "shj-bot run 的结果 JSON")
	mdFile := fs.String("out", "", "Markdown 报告")
	jsonFile := fs.String("json", "", "JSON 报告（可选）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := reportP2(*runFile, *mdFile, *jsonFile); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func reportP2(runFile, mdFile, jsonFile string) error {
	if runFile == "" || mdFile == "" {
		return errors.New("要 -run 与 -out")
	}
	raw, err := os.ReadFile(runFile)
	if err != nil {
		return fmt.Errorf("读运行结果：%w", err)
	}
	var o runOutput
	if err := json.Unmarshal(raw, &o); err != nil {
		return fmt.Errorf("解析运行结果：%w", err)
	}
	r := buildP2Report(o)
	if err := os.WriteFile(mdFile, []byte(renderP2Report(r)), 0o644); err != nil {
		return err
	}
	if jsonFile == "" {
		return nil
	}
	return writeJSON(jsonFile, io.Discard, r)
}
