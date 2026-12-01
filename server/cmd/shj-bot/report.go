package main

import (
	"bufio"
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

// P1-G04 thresholds (docs/tasks/P1/README.md P1-G04; engineering initial
// values, reviewed after the first P1 measurement, ISS-046).
const (
	g04LoopP99Ms   = 15
	g04AcceptP95Ms = 250
)

// serverMetrics is what the server says about its map loop during a run
// (a JSON file: the loop metrics the GM port will serve, A.md 他方请求).
type serverMetrics struct {
	Players   int       `json:"players"`
	Monsters  int       `json:"monsters"`
	Ticks     uint64    `json:"ticks"`
	Overruns  uint64    `json:"overruns"`
	ErrorLogs int       `json:"error_logs"`
	Loop      quantiles `json:"loop"`
}

// reportInput is everything shj-bot report reads.
type reportInput struct {
	Hardware string
	Run      runOutput
	Server   *serverMetrics
	Bench    []reviewRow
	Notes    string
}

// reviewRow is one benchmark beside its engineering initial value.
type reviewRow struct {
	Name       string  `json:"name"`
	MeasuredNs float64 `json:"measured_ns"`
	LimitNs    float64 `json:"limit_ns"`
	Verdict    string  `json:"verdict"`
	Source     string  `json:"source"`
}

// loadReport is a validated report.
type loadReport struct {
	in        reportInput
	G04Loop   bool `json:"g04_loop_ok"`
	G04Accept bool `json:"g04_accept_ok"`
	// missing lists required fields absent from the input; the report is
	// still written (marked) but the tool fails.
	missing []string
}

// buildReport validates the required fields (P1-D13: hardware, build,
// configuration hash, players, monsters, duration, loop time and intent
// acceptance P50/P95/P99) and computes the G04 verdicts.
func buildReport(in reportInput) (*loadReport, error) {
	var missing []string
	need := func(ok bool, field string) {
		if !ok {
			missing = append(missing, field)
		}
	}
	need(strings.TrimSpace(in.Hardware) != "", "硬件")
	need(in.Run.ServerBuild != "" && in.Run.ServerBuild != "unknown", "构建版本")
	need(in.Run.ConfigHash != "" && in.Run.ConfigHash != "unknown", "配置哈希")
	need(in.Run.Bots > 0, "人数")
	need(in.Server != nil && in.Server.Monsters > 0, "怪物数")
	need(in.Run.DurationS > 0, "持续时间")
	need(in.Server != nil && in.Server.Loop.Count > 0, "循环耗时")
	need(in.Run.Total.Latency[classMove].Count > 0, "移动意图受理")
	need(in.Run.Total.Latency[classSkill].Count > 0, "技能意图受理")
	if in.Server == nil {
		in.Server = &serverMetrics{}
	}
	r := &loadReport{in: in, missing: missing}
	r.G04Loop = in.Server.Loop.P99Ms <= g04LoopP99Ms && in.Server.Overruns == 0
	lat := in.Run.Total.Latency
	r.G04Accept = lat[classMove].P95Ms <= g04AcceptP95Ms && lat[classSkill].P95Ms <= g04AcceptP95Ms &&
		in.Run.Total.Errors == 0 && in.Server.ErrorLogs == 0
	if len(missing) > 0 {
		r.G04Loop, r.G04Accept = false, false
		return r, fmt.Errorf("报告缺必填字段：%s", strings.Join(missing, "、"))
	}
	return r, nil
}

func verdict(ok bool) string {
	if ok {
		return "达标"
	}
	return "未达标"
}

func (r *loadReport) markdown(w io.Writer) {
	in, lat := r.in, r.in.Run.Total.Latency
	fmt.Fprintf(w, "# P1 负载报告\n\n")
	if len(r.missing) > 0 {
		fmt.Fprintf(w, "> **不完整：缺必填字段 %s，报告不能作为门禁依据。**\n\n", strings.Join(r.missing, "、"))
	}
	fmt.Fprintf(w, "## 运行概况\n\n| 字段 | 值 |\n|---|---|\n")
	for _, kv := range [][2]string{
		{"硬件", in.Hardware}, {"构建版本", in.Run.ServerBuild}, {"配置哈希", in.Run.ConfigHash},
		{"人数", strconv.Itoa(in.Run.Bots)}, {"怪物数", strconv.Itoa(in.Server.Monsters)},
		{"持续时间", fmt.Sprintf("%.0f 秒", in.Run.DurationS)}, {"开始时间", in.Run.StartedAt},
		{"行为", in.Run.Behavior + " / " + in.Run.MoveMode}, {"异常退出", strconv.Itoa(in.Run.Abnormal)},
	} {
		fmt.Fprintf(w, "| %s | %s |\n", kv[0], kv[1])
	}
	fmt.Fprintf(w, "\n## 分位（毫秒）\n\n| 项 | P50 | P95 | P99 |\n|---|---|---|---|\n")
	row := func(name string, q quantiles) {
		if q.Count == 0 {
			fmt.Fprintf(w, "| %s | 缺 | 缺 | 缺 |\n", name)
			return
		}
		fmt.Fprintf(w, "| %s | %.1f | %.1f | %.1f |\n", name, q.P50Ms, q.P95Ms, q.P99Ms)
	}
	row("循环耗时", in.Server.Loop)
	row("移动意图受理", lat[classMove])
	row("技能意图受理", lat[classSkill])
	fmt.Fprintf(w, "\n## P1-G04\n\n")
	r.g04(w)
	tl := lat["tick_late"]
	fmt.Fprintf(w, "\n## 客户端侧循环观察\n\n世界帧到达偏移的趋势 %.0f ppm（正：tick 落后于墙钟，即积压；负：服务端循环时钟偏快）；"+
		"去趋势后的帧迟到 P50 %.1f、P95 %.1f、P99 %.1f、最大 %.1f 毫秒（含网络抖动，是循环耗时波动的上界）。\n",
		in.Run.Total.TickRatePPM, tl.P50Ms, tl.P95Ms, tl.P99Ms, tl.MaxMs)
	r.counters(w)
	r.review(w)
	if in.Notes != "" {
		fmt.Fprintf(w, "\n%s\n", strings.TrimSpace(in.Notes))
	}
}

// g04 writes the two P1-G04 verdicts; without server loop metrics neither
// is judged.
func (r *loadReport) g04(w io.Writer) {
	in, lat := r.in, r.in.Run.Total.Latency
	if in.Server.Loop.Count == 0 {
		fmt.Fprintf(w, "- 没有服务端循环指标：两项都不判定（服务端错误日志也未取得）。机器人侧：移动受理 P95 %.1f、技能受理 P95 %.1f 毫秒，机器人错误 %d\n",
			lat[classMove].P95Ms, lat[classSkill].P95Ms, in.Run.Total.Errors)
		return
	}
	fmt.Fprintf(w, "- 单次循环 P99 ≤ %d 毫秒、无积压：实测 P99 %.1f 毫秒，超时 tick %d / %d，%s\n",
		g04LoopP99Ms, in.Server.Loop.P99Ms, in.Server.Overruns, in.Server.Ticks, verdict(r.G04Loop))
	fmt.Fprintf(w, "- 意图受理 P95 ≤ %d 毫秒、无错误：移动 %.1f、技能 %.1f 毫秒，机器人错误 %d，服务端错误日志 %d，%s\n",
		g04AcceptP95Ms, lat[classMove].P95Ms, lat[classSkill].P95Ms, in.Run.Total.Errors, in.Server.ErrorLogs, verdict(r.G04Accept))
}

func (r *loadReport) counters(w io.Writer) {
	c := r.in.Run.Total.Counters
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(w, "\n## 计数\n\n")
	for _, k := range keys {
		fmt.Fprintf(w, "- %s：%d\n", k, c[k])
	}
}

func (r *loadReport) review(w io.Writer) {
	fmt.Fprintf(w, "\n## 阈值复核（ISS-046）\n\n| 基准 | 实测（中位数） | 工程初值 | 结论 | 出处 |\n|---|---|---|---|---|\n")
	for _, b := range r.in.Bench {
		m := "—"
		if b.MeasuredNs > 0 {
			m = fmtNs(b.MeasuredNs)
		}
		fmt.Fprintf(w, "| %s | %s | %s | %s | %s |\n", b.Name, m, fmtNs(b.LimitNs), b.Verdict, b.Source)
	}
}

func fmtNs(ns float64) string {
	switch {
	case ns >= 1e6:
		return fmt.Sprintf("%.2f 毫秒", ns/1e6)
	case ns >= 1e3:
		return fmt.Sprintf("%.2f 微秒", ns/1e3)
	}
	return fmt.Sprintf("%.0f 纳秒", ns)
}

// benchLimit is one benchmark threshold of a P1 task (single op, ns).
type benchLimit struct {
	name    string // package path under internal/, then the benchmark
	limitNs float64
	source  string
}

// benchLimits are the engineering initial values in the P1 task files.
var benchLimits = []benchLimit{
	{"world/zone.BenchmarkZoneTickEmpty", 20e3, "P1-A01（且零分配）"},
	{"world/mapdata.BenchmarkSegmentBlocked", 1e3, "P1-A02"},
	{"world/mapdata/nav.BenchmarkPath40m", 200e3, "P1-A02"},
	{"world/move.BenchmarkMoveValidate", 2e3, "P1-A04"},
	{"world/aoi.BenchmarkAOI200", 2e6, "P1-A06"},
	{"world/sync.BenchmarkSync200", 5e6, "P1-A07"},
	{"world/combat/hit.BenchmarkHitFan5", 3e3, "P1-A10"},
	{"world/combat/resolve.BenchmarkResolveHit", 5e3, "P1-A11"},
	{"world/ai.BenchmarkChase60", 2e6, "P1-A14"},
	{"gateway.BenchmarkEnvelopeDecode", 1e3, "P1-B08"},
	{"gateway.BenchmarkRateLimit", 200, "P1-B08"},
}

// thresholdReview reads go test -bench output and pairs each P1 threshold
// with the median of its runs.
func thresholdReview(benchFile string) ([]reviewRow, error) {
	runs, err := readBenchRuns(benchFile)
	if err != nil {
		return nil, err
	}
	var out []reviewRow
	for _, l := range benchLimits {
		row := reviewRow{Name: l.name, LimitNs: l.limitNs, Source: l.source, Verdict: "未实测"}
		if v := runs[l.name]; len(v) > 0 {
			sort.Float64s(v)
			row.MeasuredNs = v[len(v)/2]
			switch {
			case row.MeasuredNs > l.limitNs:
				row.Verdict = "超出（建议调整阈值或优化）"
			case row.MeasuredNs > 0.8*l.limitNs:
				row.Verdict = "达标（余量小，建议复核）"
			default:
				row.Verdict = "达标"
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// readBenchRuns maps "<pkg under internal/>.<Benchmark>" to its ns/op runs.
func readBenchRuns(file string) (map[string][]float64, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	runs := map[string][]float64{}
	pkg := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if p, ok := strings.CutPrefix(line, "pkg: "); ok {
			if _, rest, found := strings.Cut(p, "/internal/"); found {
				pkg = rest
			} else {
				pkg = p[strings.LastIndex(p, "/")+1:]
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "Benchmark") || fields[3] != "ns/op" {
			continue
		}
		name := fields[0]
		if i := strings.LastIndex(name, "-"); i > 0 {
			name = name[:i]
		}
		if v, err := strconv.ParseFloat(fields[2], 64); err == nil {
			runs[pkg+"."+name] = append(runs[pkg+"."+name], v)
		}
	}
	return runs, sc.Err()
}

func cmdReport(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(errOut)
	runFile := fs.String("run", "", "shj-bot run 的结果 JSON")
	serverFile := fs.String("server", "", "服务端循环指标 JSON（players、monsters、ticks、overruns、error_logs、loop 分位）")
	hardware := fs.String("hardware", os.Getenv("SHJ_LOAD_HARDWARE"), "被测机器的硬件说明（默认取 SHJ_LOAD_HARDWARE）")
	benchFile := fs.String("bench", "", "go test -bench 输出（make bench 的 reports/bench.txt），用于阈值复核")
	notesFile := fs.String("notes", "", "附在报告末尾的说明（Markdown）")
	outFile := fs.String("out", "", "报告 Markdown 写到这里（默认标准输出）")
	jsonFile := fs.String("json", "", "报告 JSON 写到这里")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	in, err := loadReportInput(*runFile, *serverFile, *hardware, *benchFile, *notesFile)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	r, err := buildReport(in)
	rc := r.write(*outFile, *jsonFile, out, errOut)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return rc
}

func loadReportInput(runFile, serverFile, hardware, benchFile, notesFile string) (reportInput, error) {
	in := reportInput{Hardware: hardware}
	if runFile == "" {
		return in, errors.New("要给 -run")
	}
	if err := readJSON(runFile, &in.Run); err != nil {
		return in, err
	}
	if serverFile != "" {
		in.Server = &serverMetrics{}
		if err := readJSON(serverFile, in.Server); err != nil {
			return in, err
		}
	}
	if benchFile != "" {
		rows, err := thresholdReview(benchFile)
		if err != nil {
			return in, fmt.Errorf("读基准结果：%w", err)
		}
		in.Bench = rows
	}
	if notesFile != "" {
		b, err := os.ReadFile(notesFile)
		if err != nil {
			return in, err
		}
		in.Notes = string(b)
	}
	return in, nil
}

func readJSON(file string, v any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s：%w", file, err)
	}
	return nil
}

func (r *loadReport) write(mdFile, jsonFile string, out, errOut io.Writer) int {
	var b strings.Builder
	r.markdown(&b)
	if mdFile == "" {
		fmt.Fprint(out, b.String())
	} else if err := os.WriteFile(mdFile, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if jsonFile != "" {
		body := map[string]any{"input": r.in, "missing": r.missing, "g04_loop_ok": r.G04Loop, "g04_accept_ok": r.G04Accept}
		if err := writeJSON(jsonFile, out, body); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	return 0
}
