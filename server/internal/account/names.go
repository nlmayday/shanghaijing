package account

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// EnvNameWordlistPath names the full sensitive-word list file
// (DEC-2026-113). The list is injected per environment and never enters the
// public repository.
const EnvNameWordlistPath = "SHJ_NAME_WORDLIST_PATH"

// NameRules is account/names (02_requirements/15§3.1; DEC-2026-106③,
// DEC-2026-113): length, normalisation, allowed scripts, forbidden
// character classes and the minimal impersonation list. Sensitive is the
// injected full word list (empty in dev/test without one).
type NameRules struct {
	MinChars       int
	MaxChars       int
	Normalization  string   // NFKC
	AllowedScripts []string // HAN
	ForbiddenCls   []string // CONTROL, WHITESPACE, ZERO_WIDTH, PUNCTUATION, SYMBOL
	Impersonation  []string
	Sensitive      []string
}

var scriptTables = map[string]*unicode.RangeTable{"HAN": unicode.Han}

func zeroWidth(r rune) bool {
	// ZERO WIDTH SPACE, NON-JOINER, JOINER, WORD JOINER, NO-BREAK SPACE
	// (BOM), MONGOLIAN VOWEL SEPARATOR.
	switch r {
	case 0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF, 0x180E:
		return true
	}
	return false
}

var classTests = map[string]func(rune) bool{
	"CONTROL":     func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) },
	"WHITESPACE":  unicode.IsSpace,
	"ZERO_WIDTH":  zeroWidth,
	"PUNCTUATION": unicode.IsPunct,
	"SYMBOL":      unicode.IsSymbol,
}

// Validate checks the rules refer only to known scripts, classes and forms.
func (n NameRules) Validate() error {
	if n.MinChars < 1 || n.MaxChars < n.MinChars {
		return fmt.Errorf("account: name length %d..%d", n.MinChars, n.MaxChars)
	}
	if n.Normalization != "NFKC" {
		return fmt.Errorf("account: unsupported name normalisation %q", n.Normalization)
	}
	for _, s := range n.AllowedScripts {
		if scriptTables[s] == nil {
			return fmt.Errorf("account: unknown script %q", s)
		}
	}
	for _, c := range n.ForbiddenCls {
		if classTests[c] == nil {
			return fmt.Errorf("account: unknown character class %q", c)
		}
	}
	return nil
}

func nameErr(code pb.ErrorCode, detail string) error { return failf(code, "name", "%s", detail) }

// fold is the comparison key of a word: NFKC then lower case.
func fold(s string) string { return strings.ToLower(norm.NFKC.String(s)) }

// NormalizeName runs the pipeline of 15§3.1 except uniqueness: Unicode
// normalisation, length, forbidden characters, impersonation, allowed
// scripts and sensitive words. It returns the normalised key stored in
// character_names.
func (n NameRules) NormalizeName(name string) (string, error) {
	key := norm.NFKC.String(name)
	if c := utf8.RuneCountInString(key); c < n.MinChars || c > n.MaxChars {
		return "", nameErr(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LENGTH, fmt.Sprintf("length %d outside [%d, %d]", c, n.MinChars, n.MaxChars))
	}
	for _, r := range key {
		for _, cls := range n.ForbiddenCls {
			if classTests[cls](r) {
				return "", nameErr(classCode(cls), "forbidden character class "+cls)
			}
		}
	}
	low := strings.ToLower(key)
	for _, w := range n.Impersonation {
		if f := fold(w); f != "" && strings.Contains(low, f) {
			return "", nameErr(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_IMPERSONATION, "impersonates official staff")
		}
	}
	for _, r := range key {
		if !n.scriptAllowed(r) {
			return "", nameErr(outsideScriptCode(r), "character outside allowed scripts")
		}
	}
	for _, w := range n.Sensitive {
		if f := fold(w); f != "" && strings.Contains(low, f) {
			return "", nameErr(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SENSITIVE, "sensitive word")
		}
	}
	return key, nil
}

// visibleClasses are the forbidden classes a player can see and is told
// about as "symbols or spaces" (CHARACTER_NAME_SYMBOL). Invisible classes
// (control, zero width) stay CHARACTER_NAME_FORBIDDEN_CHAR.
var visibleClasses = map[string]bool{"WHITESPACE": true, "PUNCTUATION": true, "SYMBOL": true}

func classCode(cls string) pb.ErrorCode {
	if visibleClasses[cls] {
		return pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SYMBOL
	}
	return pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_FORBIDDEN_CHAR
}

// outsideScriptCode tells Latin letters and digits (full-width forms are
// already folded by NFKC) apart from other scripts.
func outsideScriptCode(r rune) pb.ErrorCode {
	if unicode.Is(unicode.Latin, r) || unicode.IsNumber(r) {
		return pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT
	}
	return pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_FORBIDDEN_CHAR
}

func (n NameRules) scriptAllowed(r rune) bool {
	for _, s := range n.AllowedScripts {
		if unicode.Is(scriptTables[s], r) {
			return true
		}
	}
	return false
}

// ErrWordlistRequired is returned when a formal environment starts without
// a readable full word list (DEC-2026-113).
var ErrWordlistRequired = errors.New("account: " + EnvNameWordlistPath + " must name a readable word list in formal environments")

// LoadSensitiveWords reads the injected word list: one word per line,
// blank lines and lines starting with # ignored. In a formal environment a
// missing variable or unreadable file is an error and the process must not
// start; in dev and test a missing variable yields no extra words (the
// minimal list of account/names still applies).
func LoadSensitiveWords(env Environment, getenv func(string) string) ([]string, error) {
	path := getenv(EnvNameWordlistPath)
	if path == "" {
		if env.Formal() {
			return nil, fmt.Errorf("%w: variable not set", ErrWordlistRequired)
		}
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if env.Formal() {
			return nil, fmt.Errorf("%w: %v", ErrWordlistRequired, err)
		}
		return nil, fmt.Errorf("account: word list: %w", err)
	}
	defer func() { _ = f.Close() }()
	return readWords(f)
}

func readWords(r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		w := strings.TrimSpace(sc.Text())
		if w == "" || strings.HasPrefix(w, "#") {
			continue
		}
		out = append(out, w)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("account: word list: %w", err)
	}
	return out, nil
}
