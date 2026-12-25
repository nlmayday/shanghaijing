package account

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-150 ruling: account name 4–20 of [A-Za-z0-9_], case-insensitive;
// password 8–64 printable ASCII (space included).
func TestCredentialRules(t *testing.T) {
	p := testPolicy
	names := []struct {
		in   string
		want string
		code pb.ErrorCode
	}{
		{"abc", "", pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_LENGTH},
		{"abcd", "abcd", 0},
		{"Abc_9", "abc_9", 0},
		{strings.Repeat("a", 20), strings.Repeat("a", 20), 0},
		{strings.Repeat("a", 21), "", pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_LENGTH},
		{"ab-c1", "", pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET},
		{"名字名字", "", pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET},
	}
	for _, c := range names {
		got, err := p.NormalizeAccountName(c.in)
		if c.code != 0 {
			if CodeOf(err) != c.code {
				t.Errorf("name %q: %v, want %s", c.in, err, c.code)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("name %q: %q %v", c.in, got, err)
		}
	}
	pws := []struct {
		in   string
		code pb.ErrorCode
	}{
		{"1234567", pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH},
		{"12345678", 0},
		{"pass word ~!", 0},
		{strings.Repeat("x", 64), 0},
		{strings.Repeat("x", 65), pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH},
		{"pässword1", pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_CHARSET},
		{"pass\tword", pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_CHARSET},
	}
	for _, c := range pws {
		err := p.CheckPassword(c.in)
		if c.code == 0 && err != nil || c.code != 0 && CodeOf(err) != c.code {
			t.Errorf("password %q: %v, want %v", c.in, err, c.code)
		}
	}
}

// A hash made with other parameters than the configured ones needs a
// rehash; one made with the same parameters does not.
func TestNeedsRehash(t *testing.T) {
	phc, err := HashPassword(testPw, testArgon2, strings.NewReader(strings.Repeat("s", 16)))
	if err != nil {
		t.Fatal(err)
	}
	if NeedsRehash(phc, testArgon2) {
		t.Error("same parameters flagged")
	}
	for _, p := range []Argon2Params{
		{MemoryKiB: 128, Time: 1, Threads: 1, SaltBytes: 16, KeyBytes: 32},
		{MemoryKiB: 64, Time: 2, Threads: 1, SaltBytes: 16, KeyBytes: 32},
		{MemoryKiB: 64, Time: 1, Threads: 2, SaltBytes: 16, KeyBytes: 32},
		{MemoryKiB: 64, Time: 1, Threads: 1, SaltBytes: 32, KeyBytes: 32},
		{MemoryKiB: 64, Time: 1, Threads: 1, SaltBytes: 16, KeyBytes: 64},
	} {
		if !NeedsRehash(phc, p) {
			t.Errorf("%+v not flagged", p)
		}
	}
	if !NeedsRehash("garbage", testArgon2) {
		t.Error("unparsable hash not flagged")
	}
}

// Logging in with a hash made under old parameters stores a new hash with
// the configured parameters; a wrong password changes nothing.
func TestLoginRehashesOldParameters(t *testing.T) {
	h := newHarness(t)
	registered(t, h, "alice")
	ctx := context.Background()
	before, _ := h.accts.CredentialByIdentifier(ctx, MethodPwd, "alice")
	newer := Argon2Params{MemoryKiB: 128, Time: 2, Threads: 1, SaltBytes: 16, KeyBytes: 32}
	h.svc.cfg.Argon2 = newer
	if _, err := login(h, "alice", testPw+"x"); CodeOf(err) != pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS {
		t.Fatalf("wrong password: %v", err)
	}
	if c, _ := h.accts.CredentialByIdentifier(ctx, MethodPwd, "alice"); c.SecretHash != before.SecretHash {
		t.Error("wrong password rehashed")
	}
	if _, err := login(h, "alice", testPw); err != nil {
		t.Fatal(err)
	}
	after, _ := h.accts.CredentialByIdentifier(ctx, MethodPwd, "alice")
	if !strings.HasPrefix(after.SecretHash, "$argon2id$v=19$m=128,t=2,p=1$") {
		t.Errorf("hash after login %q", after.SecretHash)
	}
	if _, err := login(h, "alice", testPw); err != nil {
		t.Errorf("login with rehashed password: %v", err)
	}
}

// At most HashConcurrency Argon2 computations run at once; a request that
// cannot get a slot within HashWait fails with UNAVAILABLE and is not
// counted as a login failure.
func TestHashConcurrencyLimit(t *testing.T) {
	h := newHarness(t)
	registered(t, h, "alice")
	h.svc.gate = newHashGate(1, 30*time.Millisecond)
	release := make(chan struct{})
	entered := make(chan struct{})
	var calls atomic.Int32
	realVerify := h.svc.verify
	h.svc.verify = func(pw, phc string) (bool, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		return realVerify(pw, phc)
	}
	var wg sync.WaitGroup
	var firstErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, firstErr = login(h, "alice", testPw)
	}()
	<-entered
	_, err := login(h, "alice", testPw)
	if CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("second login while gate full: %v", err)
	}
	if _, err := h.svc.Register(context.Background(), RegisterInput{AgreementVersion: testAgreement, AccountName: "bobby", Password: testPw}); CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("register while gate full: %v", err)
	}
	close(release)
	wg.Wait()
	if firstErr != nil {
		t.Errorf("first login: %v", firstErr)
	}
	if n := len(h.limiter.failures); n != 0 {
		t.Errorf("%d failures recorded for busy logins", n)
	}
	if _, err := login(h, "alice", testPw); err != nil {
		t.Errorf("login after release: %v", err)
	}
}

// The service refuses a missing hash concurrency limit or wait.
func TestNewServiceRejectsBadHashGate(t *testing.T) {
	h := newHarness(t)
	for _, mod := range []func(*Config){
		func(c *Config) { c.HashConcurrency = 0 },
		func(c *Config) { c.HashWait = 0 },
	} {
		c := h.svc.cfg
		mod(&c)
		if _, err := NewService(c, h.svc.d); err == nil {
			t.Errorf("config %+v accepted", c)
		}
	}
}
