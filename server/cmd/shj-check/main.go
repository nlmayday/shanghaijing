// Command shj-check runs the repository checks that `make check` needs beyond
// gofmt, go vet and staticcheck (docs/tasks/P0/D.md P0-D01):
//
//	shj-check cover   -profile c.out [-min 80] [-dirs internal/rules,...]
//	shj-check imports [-root server]
//	shj-check forbid  [-root server]
//	shj-check bench   -old base.txt -new cur.txt [-max-slowdown 20] [-overrides file]
//	shj-check guard   [-paths list|-]      design and art paths must not be committed
//	shj-check secrets [-files list|-]      internal addresses, passwords, tokens
//	shj-check scope   [-files list|-] [-incoming list] [-norace dirs]   what make check-quick has to run
//	shj-check version
//
// Exit codes: 0 pass, 1 check failed, 2 usage or input error.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Stdout))
}

// runMain dispatches to a subcommand and returns the process exit code.
func runMain(args []string, out io.Writer) int {
	if len(args) == 0 {
		usage(out)
		return exitUsage
	}
	cmds := map[string]func([]string, io.Writer) int{
		"cover":   runCover,
		"imports": runImports,
		"forbid":  runForbid,
		"bench":   runBench,
		"guard":   runGuard,
		"secrets": runSecrets,
		"images":  runImages,
		"scope":   runScope,
		"version": func([]string, io.Writer) int { fmt.Fprintln(out, buildinfo.Get()); return exitOK },
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		fmt.Fprintf(out, "shj-check: unknown subcommand %q\n", args[0])
		usage(out)
		return exitUsage
	}
	return cmd(args[1:], out)
}

func usage(out io.Writer) {
	fmt.Fprintln(out, "usage: shj-check cover|imports|forbid|bench|guard|secrets|images|scope|version [flags]")
}
