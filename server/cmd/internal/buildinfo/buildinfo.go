// Package buildinfo carries the version stamp of every binary under
// server/cmd (P0-D01): commit, build time and the hash of the data/config
// snapshot the binary was built next to. The Makefile sets them with
//
//	-ldflags "-X <pkg>.commit=... -X <pkg>.builtAt=... -X <pkg>.configHash=..."
//
// A binary built without the Makefile (go run, go test) reports Unknown.
package buildinfo

import "fmt"

// Unknown is reported for a value the linker did not set.
const Unknown = "unknown"

// Set by the linker; see the package comment.
var (
	commit     = Unknown
	builtAt    = Unknown
	configHash = Unknown
)

// Info is the version stamp of the running binary.
type Info struct {
	Commit     string `json:"commit"`
	BuiltAt    string `json:"built_at"`
	ConfigHash string `json:"config_hash"`
}

// Get returns the stamp, with Unknown for any value left empty.
func Get() Info {
	return Info{Commit: orUnknown(commit), BuiltAt: orUnknown(builtAt), ConfigHash: orUnknown(configHash)}
}

// String formats the stamp for logs and --version output; the config hash is
// shortened to its first 12 characters (data/README.md §7).
func (i Info) String() string {
	return fmt.Sprintf("commit=%s built_at=%s config_hash=%s", i.Commit, i.BuiltAt, short(i.ConfigHash))
}

func orUnknown(s string) string {
	if s == "" {
		return Unknown
	}
	return s
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
