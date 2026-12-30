// Command shj-bot drives bots through the real account HTTP interface and
// the WebSocket protocol (P1-D09), and turns their output into a load
// report (shj-bot report, P1-D13).
//
//	shj-bot run       -n 100 -duration 10m -behavior hunt -out run.json
//	shj-bot provision -n 100     create bot accounts into the pool through GM (needs SHJ_GM_KEY)
//	                             by the per-IP registration limit
//	shj-bot report    -run run.json -server server.json -out report.md
//	shj-bot chapter1  -out ch1.json -md ch1.md   one fresh character plays the tutorial and the
//	                             main chain (MQ101–MQ106) with no GM, recording the pacing
//	shj-bot run       -behavior loot   hunt and loot: kill, pick up, sell 凡品 and store at the camp (P2-D11)
//	shj-bot assets    -suite dup|race|reconnect|all -out assets.json   asset command suites (P2-D11)
//	shj-bot report-p2 -run run.json -out report.md   the P2 load report (make load-p2)
//	shj-bot elite     -fights 3 -out a10.json   P2-A10 dev host recheck: the G1 standard build
//	                             against the live map's elite (needs SHJ_GM_KEY, a bot_a10_ account)
//
// The target site comes from -base, SHJ_BOT_BASE_URL, or
// http://$SHJ_DEV_HOST:18020 (the player nginx entry, deploy/PORTS.md).
// Bot accounts live in a local pool file outside git (-accounts,
// SHJ_BOT_ACCOUNTS, default var/bot/accounts.json); passwords never leave it.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

func dispatch(args []string, out, errOut io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "用法：shj-bot run|provision|report|report-p2|assets|chapter1|elite [参数]")
		return 2
	}
	switch args[0] {
	case "run":
		return cmdRun(args[1:], out, errOut, getenv)
	case "provision":
		return cmdProvision(args[1:], out, errOut, getenv)
	case "chapter1":
		return cmdChapter1(args[1:], out, errOut, getenv)
	case "elite":
		return cmdElite(args[1:], out, errOut, getenv)
	case "report":
		return cmdReport(args[1:], out, errOut)
	case "report-p2":
		return cmdReportP2(args[1:], errOut)
	case "assets":
		return cmdAssets(args[1:], out, errOut, getenv)
	}
	fmt.Fprintf(errOut, "未知子命令 %q\n", args[0])
	return 2
}
