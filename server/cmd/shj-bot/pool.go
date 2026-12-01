package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Fixed bot prefixes (P1-D09: bot accounts carry a fixed prefix). The
// character prefix is Han because character names allow Han only.
const (
	botAccountPrefix   = "bot_"
	botCharacterPrefix = "傀儡"
)

// accountName is bot_<run>_<i> (ISS-150: 4–20 of [a-z0-9_]).
func accountName(run string, i int) string {
	return botAccountPrefix + run + "_" + strconv.Itoa(i)
}

// isBotAccount tells bot accounts from player accounts.
func isBotAccount(name string) bool { return strings.HasPrefix(name, botAccountPrefix) }

// hanDigits are 32 common Han characters used as base-32 digits for the
// character name suffix; none is punctuation or an impersonation word.
var hanDigits = []rune("甲乙丙丁戊己庚辛壬癸子丑寅卯辰巳午未申酉戌亥春夏秋冬金木水火土风")

// characterName is 傀儡 plus n in base 32 Han digits (at most 6, so the
// name stays within 8 characters).
func characterName(n uint64) string {
	var d []rune
	n %= 1 << 30
	for {
		d = append(d, hanDigits[n%32])
		n /= 32
		if n == 0 {
			break
		}
	}
	return botCharacterPrefix + string(d)
}

// newPassword is 24 random printable ASCII characters without space.
func newPassword() string {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!#%+-=?@^_"
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// poolAccount is one registered bot account.
type poolAccount struct {
	Name        string `json:"name"`
	Password    string `json:"password"`
	CharacterID string `json:"character_id,omitempty"`
}

// pool is the local file of registered bot accounts (outside git, 0600):
// registration is limited per IP per hour (ACCOUNT-AUTH-RATE-V1), so
// runs reuse accounts. Not safe for concurrent use.
type pool struct {
	file     string
	Accounts []poolAccount `json:"accounts"`
}

func loadPool(file string) (*pool, error) {
	p := &pool{file: file}
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读账号池 %s：%w", file, err)
	}
	if err := json.Unmarshal(b, p); err != nil {
		return nil, fmt.Errorf("账号池 %s 格式不对：%w", file, err)
	}
	return p, nil
}

// add inserts a, or replaces the account of the same name.
func (p *pool) add(a poolAccount) {
	for i := range p.Accounts {
		if p.Accounts[i].Name == a.Name {
			p.Accounts[i] = a
			return
		}
	}
	p.Accounts = append(p.Accounts, a)
}

// save merges with the file (another process may have added accounts),
// then writes it atomically with owner-only permissions, under an
// exclusive lock.
func (p *pool) save() error {
	if err := os.MkdirAll(filepath.Dir(p.file), 0o700); err != nil {
		return fmt.Errorf("建账号池目录：%w", err)
	}
	lock, err := os.OpenFile(p.file+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("账号池加锁：%w", err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("账号池加锁：%w", err)
	}
	defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }()
	disk, err := loadPool(p.file)
	if err != nil {
		return err
	}
	for _, d := range disk.Accounts {
		mine := false
		for i, a := range p.Accounts {
			if a.Name == d.Name {
				mine = true
				if a.CharacterID == "" && d.CharacterID != "" {
					p.Accounts[i] = d
				}
			}
		}
		if !mine {
			p.Accounts = append(p.Accounts, d)
		}
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := p.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("写账号池：%w", err)
	}
	return os.Rename(tmp, p.file)
}

// take returns up to n ready accounts (registered, with a character) not
// in busy, in file order.
func (p *pool) take(n int, busy map[string]bool) []poolAccount {
	var out []poolAccount
	for _, a := range p.Accounts {
		if len(out) == n {
			break
		}
		if !busy[a.Name] && a.CharacterID != "" {
			out = append(out, a)
		}
	}
	return out
}
