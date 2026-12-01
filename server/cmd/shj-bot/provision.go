package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// provisioner registers bot accounts until the pool holds n ready ones,
// spacing registrations so it uses at most share-pct of the per-IP hourly
// registrations (ACCOUNT-AUTH-RATE-V1 ip.register_*) and waiting out a
// rate limit instead of hammering it.
type provisioner struct {
	c          common
	p          *pool
	label      string
	pace, wait time.Duration
	out        io.Writer
}

func cmdProvision(args []string, out, errOut io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	fs.SetOutput(errOut)
	var c common
	c.bind(fs, getenv)
	n := fs.Int("n", 100, "账号池要达到的就绪账号数")
	label := fs.String("label", "", "账号名批次标记（默认随机）")
	share := fs.Int("share-pct", 50, "最多用掉每 IP 每小时注册上限的百分之几（给同一出口的试玩与端到端测试留余量）")
	viaGM := fs.Bool("gm", false, "走 GM 批量建号接口（只在 dev、test；口令读环境变量 SHJ_GM_KEY），不受注册限流约束；默认走注册接口")
	gmURL := fs.String("gm-url", gmURLDefault(getenv), "GM 接口地址（内网入口，默认开发机 18010；也可用 SHJ_GM_URL）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := c.check(); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	var gm *gmClient
	if *viaGM {
		var err error
		if gm, err = newGMClient(*gmURL, getenv("SHJ_GM_KEY")); err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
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
		wait: time.Duration(int64(r.IPRegisterWindow)/max(r.IPRegisterCount, 1)) * time.Millisecond,
		pace: time.Duration(int64(r.IPRegisterWindow)*100/max(r.IPRegisterCount*int64(min(max(*share, 1), 100)), 1)) * time.Millisecond}
	fill := func() error { return pr.fill(ctx, *n) }
	if gm != nil {
		fill = func() error { return pr.fillViaGM(ctx, gm, *n, pr.finishAccount) }
	}
	if err := fill(); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func (pr *provisioner) fill(ctx context.Context, n int) error {
	start := len(pr.p.take(len(pr.p.Accounts), nil))
	for i := start; i < n && ctx.Err() == nil; i++ {
		if i > start {
			sleepCtx(ctx, pr.pace)
		}
		if err := pr.one(ctx, i); err != nil {
			return err
		}
		fmt.Fprintf(pr.out, "%s 账号池 %d/%d\n", time.Now().Format("15:04:05"), i+1, n)
	}
	return nil
}

// one registers account i, retrying the same name after a rate limit
// (the password is kept in the pool before the account exists).
func (pr *provisioner) one(ctx context.Context, i int) error {
	a := poolAccount{Name: accountName(pr.label, i), Password: newPassword()}
	pr.p.add(a)
	if err := pr.p.save(); err != nil {
		return err
	}
	for ctx.Err() == nil {
		s := newSession(sessionConfig{base: pr.c.base, build: pr.c.build}, a, newStats())
		err := provisionOne(ctx, s, uint64(time.Now().UnixNano()))
		code := errCode(err)
		if code == pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED || code == pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED {
			fmt.Fprintf(pr.out, "%s 限流（%s），%v 后再试\n", time.Now().Format("15:04:05"), codeName(code), pr.wait)
			sleepCtx(ctx, pr.wait)
			continue
		}
		if err != nil {
			return err
		}
		s.acct.CharacterID = s.charID
		pr.p.add(s.acct)
		return pr.p.save()
	}
	return ctx.Err()
}

// provisionOne registers (an already registered name is fine: a retry
// after a rate limit), logs in and creates the character.
func provisionOne(ctx context.Context, s *session, seed uint64) error {
	if err := s.register(ctx); err != nil && errCode(err) != pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN {
		return err
	}
	if err := s.login(ctx); err != nil {
		return err
	}
	return s.ensureCharacter(ctx, seed)
}
