package gmapi

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
)

// EnvKey is the environment variable holding the GM debug key (P1-D07;
// example in .env.example). Requests carry it in HeaderGMKey.
const EnvKey = "SHJ_GM_KEY"

// minKeyLen is the shortest accepted GM key.
const minKeyLen = 16

// KeyFromEnv reads the GM debug key; a missing or short key is an error so
// the process refuses to start (P1-D11).
func KeyFromEnv(getenv func(string) string) (string, error) {
	k := getenv(EnvKey)
	if len(k) < minKeyLen {
		return "", fmt.Errorf("gmapi: %s must be set to at least %d characters", EnvKey, minKeyLen)
	}
	return k, nil
}

// ErrPublicAddr is returned for a listen address that is not on the
// loopback or a private network.
var ErrPublicAddr = errors.New("gmapi: GM interface may only listen on a loopback or private address (NFR-SEC-004)")

// CheckListenAddr accepts only an explicit loopback or private address
// (RFC 1918, IPv6 unique-local) or "localhost". Unspecified hosts
// (0.0.0.0, ::, empty) bind every interface, public ones included, and are
// refused like public addresses and other host names.
func CheckListenAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("gmapi: listen address %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !(ip.IsLoopback() || ip.IsPrivate()) {
		return fmt.Errorf("%w: %q", ErrPublicAddr, addr)
	}
	return nil
}

// Listen checks the address and listens; the GM server refuses to start on
// a public address (P1-D07, P1-G02).
func Listen(addr string) (net.Listener, error) {
	if err := CheckListenAddr(addr); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("gmapi: listen %s: %w", addr, err)
	}
	return ln, nil
}
