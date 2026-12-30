package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// gmBatch is how many accounts one GM call carries (each costs an Argon2id
// hash on the server; the server accepts up to 200).
const gmBatch = 50

// gmTimeout bounds one GM call (a full batch hashes for a few seconds).
const gmTimeout = 2 * time.Minute

// GM request headers (gmapi.HeaderGMKey and friends; shj-bot does not import
// gmapi).
const (
	gmHeaderKey      = "X-Shj-Gm-" + "Key"
	gmHeaderSession  = "X-Shj-Gm-Session"
	gmHeaderOperator = "X-Shj-Gm-Operator"
	gmOperator       = "shj-bot"
)

// gmURLDefault is SHJ_GM_URL, else the dev host's internal GM entry (18010,
// deploy/PORTS.md).
func gmURLDefault(getenv func(string) string) string {
	if u := getenv("SHJ_GM_URL"); u != "" {
		return u
	}
	if h := getenv("SHJ_DEV_HOST"); h != "" {
		return "http://" + h + ":18010"
	}
	return ""
}

// gmClient calls GM methods: ProvisionBotAccounts (DEC-2026-142①) and the
// elite recheck's test commands (shj-bot elite). The key
// comes from the environment (SHJ_GM_KEY), never from a file or a flag.
type gmClient struct {
	base    string
	key     string
	session string
	http    *http.Client
}

func newGMClient(base, key string) (*gmClient, error) {
	if base == "" {
		return nil, errors.New("没有 GM 地址：给 -gm-url，或设置 SHJ_GM_URL / SHJ_DEV_HOST")
	}
	if key == "" {
		return nil, errors.New("没有 GM 口令：设置环境变量 SHJ_GM_KEY")
	}
	return &gmClient{base: strings.TrimRight(base, "/"), key: key, session: "shj-bot-" + requestID()[:8],
		http: &http.Client{Timeout: gmTimeout}}, nil
}

// provision asks the server to create the accounts and returns its results.
func (g *gmClient) provision(ctx context.Context, specs []*pb.BotAccountSpec) (*pb.ProvisionBotAccountsResponse, error) {
	var out pb.ProvisionBotAccountsResponse
	if err := g.call(ctx, "ProvisionBotAccounts", &pb.ProvisionBotAccountsRequest{Accounts: specs}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// call posts one GmDebugService method (protojson in and out); a refusal
// comes back as an apiError with the ErrorReply's code.
func (g *gmClient) call(ctx context.Context, method string, in, out proto.Message) error {
	body, err := protojson.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/shj.v1.GmDebugService/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(gmHeaderKey, g.key)
	req.Header.Set(gmHeaderSession, g.session)
	req.Header.Set(gmHeaderOperator, gmOperator)
	req.Header.Set("X-Request-Id", requestID())
	resp, err := g.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%s: read: %w", method, err)
	}
	if resp.StatusCode != http.StatusOK {
		var reply pb.ErrorReply
		if err := protojson.Unmarshal(raw, &reply); err != nil {
			return &apiError{Status: resp.StatusCode, Detail: method + ": non-ErrorReply body"}
		}
		return &apiError{Status: resp.StatusCode, Code: reply.GetCode(), Detail: method + ": " + reply.GetDetail()}
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: decode: %w", method, err)
	}
	return nil
}

// fillViaGM tops the pool up to n ready accounts through the GM interface,
// which skips the per-IP registration limit. Names and passwords go into the
// pool file before the call (an interrupted run can repeat it: existing
// names are fine), then finish logs each account in and creates its
// character.
func (pr *provisioner) fillViaGM(ctx context.Context, g *gmClient, n int, finish func(context.Context, poolAccount) (poolAccount, error)) error {
	start := len(pr.p.take(len(pr.p.Accounts), nil))
	for lo := start; lo < n && ctx.Err() == nil; lo += gmBatch {
		hi := min(lo+gmBatch, n)
		batch := make([]poolAccount, 0, hi-lo)
		specs := make([]*pb.BotAccountSpec, 0, hi-lo)
		for i := lo; i < hi; i++ {
			a := poolAccount{Name: accountName(pr.label, i), Password: newPassword()}
			pr.p.add(a)
			batch = append(batch, a)
			specs = append(specs, &pb.BotAccountSpec{AccountName: a.Name, Password: a.Password})
		}
		if err := pr.p.save(); err != nil {
			return err
		}
		if _, err := g.provision(ctx, specs); err != nil {
			return err
		}
		for _, a := range batch {
			done, err := finish(ctx, a)
			if err != nil {
				return fmt.Errorf("%s：%w", a.Name, err)
			}
			pr.p.add(done)
		}
		if err := pr.p.save(); err != nil {
			return err
		}
		fmt.Fprintf(pr.out, "%s 账号池 %d/%d\n", time.Now().Format("15:04:05"), hi, n)
	}
	return ctx.Err()
}

// finishAccount logs a GM-created account in and creates its character.
func (pr *provisioner) finishAccount(ctx context.Context, a poolAccount) (poolAccount, error) {
	s := newSession(sessionConfig{base: pr.c.base, build: pr.c.build}, a, newStats())
	for ctx.Err() == nil {
		err := finishOne(ctx, s, uint64(time.Now().UnixNano()))
		code := errCode(err)
		if code == pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED {
			fmt.Fprintf(pr.out, "%s 限流（%s），%v 后再试\n", time.Now().Format("15:04:05"), codeName(code), pr.wait)
			sleepCtx(ctx, pr.wait)
			continue
		}
		if err != nil {
			return a, err
		}
		s.acct.CharacterID = s.charID
		return s.acct, nil
	}
	return a, ctx.Err()
}

// finishOne logs in and ensures the character (the account already exists).
func finishOne(ctx context.Context, s *session, seed uint64) error {
	if err := s.login(ctx); err != nil {
		return err
	}
	return s.ensureCharacter(ctx, seed)
}
