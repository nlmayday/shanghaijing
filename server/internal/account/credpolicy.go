package account

import (
	"fmt"
	"strings"
	"unicode/utf8"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// CredentialPolicy bounds the account name and password (NFR-SEC-002: every
// client field is checked for length and charset). The design gives no
// values (ISS-150); they are runtime configuration and the provisional
// values live in the assembly, not here.
//
// Charsets (provisional, ISS-150): an account name is ASCII letters, digits
// and underscore, compared case-insensitively; a password is printable ASCII
// without space (0x21–0x7E).
type CredentialPolicy struct {
	NameMinChars     int
	NameMaxChars     int
	PasswordMinChars int
	PasswordMaxChars int
}

// Validate rejects inconsistent bounds.
func (p CredentialPolicy) Validate() error {
	if p.NameMinChars < 1 || p.NameMaxChars < p.NameMinChars || p.PasswordMinChars < 1 || p.PasswordMaxChars < p.PasswordMinChars {
		return fmt.Errorf("account: bad credential policy %+v", p)
	}
	return nil
}

func nameChar(r rune) bool {
	return r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func passwordChar(r rune) bool { return r >= 0x21 && r <= 0x7e }

// NormalizeAccountName checks the account name and returns the login
// identifier stored in account_credentials (lower case).
func (p CredentialPolicy) NormalizeAccountName(name string) (string, error) {
	n := utf8.RuneCountInString(name)
	if n < p.NameMinChars || n > p.NameMaxChars {
		return "", failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_LENGTH, "account_name", "length %d outside [%d, %d]", n, p.NameMinChars, p.NameMaxChars)
	}
	for _, r := range name {
		if !nameChar(r) {
			return "", failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET, "account_name", "character outside [A-Za-z0-9_]")
		}
	}
	return strings.ToLower(name), nil
}

// CheckPassword checks length and charset; the password is never echoed.
func (p CredentialPolicy) CheckPassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < p.PasswordMinChars || n > p.PasswordMaxChars {
		return failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_LENGTH, "password", "length outside [%d, %d]", p.PasswordMinChars, p.PasswordMaxChars)
	}
	for _, r := range pw {
		if !passwordChar(r) {
			return failf(pb.ErrorCode_ERROR_CODE_ACCOUNT_PASSWORD_CHARSET, "password", "character outside printable ASCII")
		}
	}
	return nil
}
