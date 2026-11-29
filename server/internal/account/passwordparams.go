package account

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// CredentialParamSet is the credential parameter set (ISS-150 ruling): the
// account-name and password length bounds and the Argon2id parameters for
// new hashes. Old hashes keep verifying with the parameters inside their
// PHC string and are rehashed on the next successful login.
const CredentialParamSet = "ACCOUNT-PASSWORD-V1"

// bytesPerKiB converts argon2.memory_bytes to the KiB Argon2 takes.
const bytesPerKiB = 1024

// PasswordParams are the values of ACCOUNT-PASSWORD-V1.
type PasswordParams struct {
	Argon2 Argon2Params
	Policy CredentialPolicy
}

// BindPasswordParams reads ACCOUNT-PASSWORD-V1 from the loaded
// configuration.
func BindPasswordParams(src bind.Source) (PasswordParams, error) {
	r := bind.Resolver{Src: src}
	var err error
	get := func(key string) int64 {
		if err != nil {
			return 0
		}
		var v int64
		v, err = r.Int("param:" + CredentialParamSet + "/" + key)
		if err == nil && (v < 0 || v > math.MaxUint32) {
			err = fmt.Errorf("%s out of range: %d", key, v)
		}
		return v
	}
	mem := get("argon2.memory_bytes")
	out := PasswordParams{
		Argon2: Argon2Params{
			MemoryKiB: uint32(mem / bytesPerKiB),
			Time:      uint32(get("argon2.time_count")),
			Threads:   uint8(min(get("argon2.threads_count"), math.MaxUint8)),
			SaltBytes: uint32(get("argon2.salt_bytes")),
			KeyBytes:  uint32(get("argon2.key_bytes")),
		},
		Policy: CredentialPolicy{
			NameMinChars:     int(get("account_name.chars_min_count")),
			NameMaxChars:     int(get("account_name.chars_max_count")),
			PasswordMinChars: int(get("password.chars_min_count")),
			PasswordMaxChars: int(get("password.chars_max_count")),
		},
	}
	if err == nil && mem%bytesPerKiB != 0 {
		err = fmt.Errorf("argon2.memory_bytes %d is not a whole KiB", mem)
	}
	if err != nil {
		return PasswordParams{}, fmt.Errorf("account: %s: %w", CredentialParamSet, err)
	}
	if err := out.Argon2.Validate(); err != nil {
		return PasswordParams{}, err
	}
	return out, out.Policy.Validate()
}

// NeedsRehash reports whether phc was made with other parameters than p
// (or cannot be parsed), so a successful login should store a new hash.
func NeedsRehash(phc string, p Argon2Params) bool {
	h, err := parseHash(phc)
	return err != nil || h.params != p
}
