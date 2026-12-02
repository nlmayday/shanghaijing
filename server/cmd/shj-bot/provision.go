package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"
)

// provisioner fills the pool up to n ready bot accounts through the GM
// interface (gmprovision.go); wait is how long a login rate limit is waited
// out instead of hammered.
type provisioner struct {
	c     common
	p     *pool
	label string
	wait  time.Duration
	out   io.Writer
}

func cmdProvision(args []string, out, errOut io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	fs.SetOutput(errOut)
	var c common
	c.bind(fs, getenv)
	n := fs.Int("n", 100, "账号池要达到的就绪账号数")
	label := fs.String("label", "", "账号名批次标记（默认随机）")
	gmURL := fs.String("gm-url", gmURLDefault(getenv), "GM 接口地址（内网入口，默认开发机 18010；也可用 SHJ_GM_URL）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := c.check(); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	// P2-B17: the player Register interface refuses bot_ names, so accounts
	// are only ever made through the GM interface; no key means stop.
	gm, err := newGMClient(*gmURL, getenv("SHJ_GM_KEY"))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	e, err := loadEnv(c.data, c.mapID)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	p, err := loadPool(c.accounts)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r := e.authRate
	pr := &provisioner{c: c, p: p, label: labelOr(*label), out: out,
		wait: time.Duration(int64(r.IPRegisterWindow)/max(r.IPRegisterCount, 1)) * time.Millisecond}
	if err := pr.fillViaGM(ctx, gm, *n, pr.finishAccount); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}
