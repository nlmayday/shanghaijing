package gmapi

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// TestRenameTable is the configuration of RenameTestCharacters.
const TestRenameTable = "liveops/test_character_rename"

// maxSuffixChars: one SHA-256 sum gives eight 32-bit draws.
const maxSuffixChars = sha256.Size / 4

// RowSource is the part of a configuration snapshot BindTestRenameRules
// reads; *gamedata.Snapshot implements it.
type RowSource interface {
	ActiveRows(table string) []map[string]any
}

// TestRenameRules is liveops/test_character_rename (总指挥 2026-12-08).
type TestRenameRules struct {
	// ReadablePrefixes: a test character whose name starts with one of
	// them is left alone.
	ReadablePrefixes []string
	// NamePrefix and SuffixChars characters of Pool make a new name.
	NamePrefix  string
	SuffixChars int
	Pool        []rune
	// MaxAttempts bounds the candidates tried per character.
	MaxAttempts int
}

// BindTestRenameRules reads the single active row of TestRenameTable.
func BindTestRenameRules(src RowSource) (TestRenameRules, error) {
	rows := src.ActiveRows(TestRenameTable)
	if len(rows) != 1 {
		return TestRenameRules{}, fmt.Errorf("gmapi: %s has %d active rows, want 1", TestRenameTable, len(rows))
	}
	row := rows[0]
	var r TestRenameRules
	raw, _ := row["readable_prefixes"].([]any)
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			return TestRenameRules{}, fmt.Errorf("gmapi: %s readable_prefixes holds %T", TestRenameTable, v)
		}
		r.ReadablePrefixes = append(r.ReadablePrefixes, s)
	}
	r.NamePrefix, _ = row["name_prefix"].(string)
	pool, _ := row["name_char_pool"].(string)
	r.Pool = []rune(pool)
	suffix, ok1 := row["name_suffix_chars_count"].(int64)
	attempts, ok2 := row["max_name_attempts_count"].(int64)
	if !ok1 || !ok2 {
		return TestRenameRules{}, fmt.Errorf("gmapi: %s counts are not integers", TestRenameTable)
	}
	r.SuffixChars, r.MaxAttempts = int(suffix), int(attempts)
	return r, r.Validate()
}

// Validate checks the rules can produce names. Whether the names are legal
// is account/names' call (CFG-X-TEST-RENAME, and NormalizeName at run time).
func (r TestRenameRules) Validate() error {
	switch {
	case len(r.ReadablePrefixes) == 0 || r.NamePrefix == "":
		return errors.New("gmapi: test rename needs readable prefixes and a name prefix")
	case len(r.Pool) == 0:
		return errors.New("gmapi: test rename needs a character pool")
	case r.SuffixChars < 1 || r.SuffixChars > maxSuffixChars:
		return fmt.Errorf("gmapi: test rename suffix of %d characters outside 1..%d", r.SuffixChars, maxSuffixChars)
	case r.MaxAttempts < 1:
		return errors.New("gmapi: test rename needs at least one attempt")
	}
	return nil
}

// Readable reports whether a name starts with a readable prefix (both
// NFKC-normalised).
func (r TestRenameRules) Readable(name string) bool {
	n := norm.NFKC.String(name)
	for _, p := range r.ReadablePrefixes {
		if p != "" && strings.HasPrefix(n, norm.NFKC.String(p)) {
			return true
		}
	}
	return false
}

// Candidate is the attempt-th new name of a character: NamePrefix plus
// SuffixChars pool characters chosen from SHA-256("<id>:<attempt>"), each
// by a big-endian 32-bit word modulo the pool size.
func (r TestRenameRules) Candidate(characterID int64, attempt int) string {
	sum := sha256.Sum256([]byte(strconv.FormatInt(characterID, 10) + ":" + strconv.Itoa(attempt)))
	var b strings.Builder
	b.WriteString(r.NamePrefix)
	for i := 0; i < r.SuffixChars && i < maxSuffixChars; i++ {
		b.WriteRune(r.Pool[binary.BigEndian.Uint32(sum[4*i:])%uint32(len(r.Pool))])
	}
	return b.String()
}
