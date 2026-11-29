package account

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2Params are the Argon2id cost parameters (NFR-SEC-001). They come
// from the runtime configuration, never from code; verification always uses
// the parameters stored in the hash string, so they can be raised later
// without invalidating existing hashes (P1-B02).
type Argon2Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
	SaltBytes uint32
	KeyBytes  uint32
}

// Floors below which a parameter set is refused as a configuration error.
// They are not tuning values: RFC 9106 §3.1 requires at least 8×p KiB of
// memory, a 16-byte salt is the RFC's recommended minimum, and a tag shorter
// than 16 bytes is not a meaningful password hash.
const (
	minSaltBytes = 16
	minKeyBytes  = 16
)

// ErrBadHash marks a stored hash string that cannot be parsed.
var ErrBadHash = errors.New("account: malformed password hash")

// Validate rejects parameter sets that cannot produce a sound hash.
func (p Argon2Params) Validate() error {
	switch {
	case p.Time == 0:
		return errors.New("account: argon2 time must be at least 1")
	case p.Threads == 0:
		return errors.New("account: argon2 threads must be at least 1")
	case p.MemoryKiB < 8*uint32(p.Threads):
		return fmt.Errorf("account: argon2 memory %d KiB below 8×threads", p.MemoryKiB)
	case p.SaltBytes < minSaltBytes:
		return fmt.Errorf("account: argon2 salt %d bytes below %d", p.SaltBytes, minSaltBytes)
	case p.KeyBytes < minKeyBytes:
		return fmt.Errorf("account: argon2 key %d bytes below %d", p.KeyBytes, minKeyBytes)
	}
	return nil
}

var b64 = base64.RawStdEncoding

// HashPassword returns the PHC string
// $argon2id$v=19$m=<KiB>,t=<time>,p=<threads>$<salt>$<hash> with a fresh
// salt read from random (crypto/rand in production).
func HashPassword(password string, p Argon2Params, random io.Reader) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	salt := make([]byte, p.SaltBytes)
	if _, err := io.ReadFull(random, salt); err != nil {
		return "", fmt.Errorf("account: salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, p.KeyBytes)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.MemoryKiB, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

type parsedHash struct {
	params Argon2Params
	salt   []byte
	key    []byte
}

func parseHash(phc string) (parsedHash, error) {
	var out parsedHash
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return out, ErrBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return out, ErrBadHash
	}
	p := &out.params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.MemoryKiB, &p.Time, &p.Threads); err != nil {
		return out, ErrBadHash
	}
	var err error
	if out.salt, err = b64.DecodeString(parts[4]); err != nil {
		return out, ErrBadHash
	}
	if out.key, err = b64.DecodeString(parts[5]); err != nil {
		return out, ErrBadHash
	}
	p.SaltBytes, p.KeyBytes = uint32(len(out.salt)), uint32(len(out.key))
	if p.Validate() != nil {
		return out, ErrBadHash
	}
	return out, nil
}

// VerifyPassword checks password against a PHC string using the parameters
// recorded in it. The comparison is constant-time.
func VerifyPassword(password, phc string) (bool, error) {
	h, err := parseHash(phc)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), h.salt, h.params.Time, h.params.MemoryKiB, h.params.Threads, h.params.KeyBytes)
	return subtle.ConstantTimeCompare(got, h.key) == 1, nil
}
