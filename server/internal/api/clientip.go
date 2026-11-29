package api

import (
	"net/http"
	"net/netip"
	"strings"
)

// ClientIPFunc returns the client address of a request.
type ClientIPFunc func(*http.Request) string

// RemoteAddrIP is the peer address without any proxy header, in canonical
// text form (IPv6 per RFC 5952; persist/README.md §6.2).
func RemoteAddrIP(r *http.Request) string {
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().Unmap().String()
	}
	if a, err := netip.ParseAddr(r.RemoteAddr); err == nil {
		return a.Unmap().String()
	}
	return r.RemoteAddr
}

// TrustedProxyIP takes the client address from X-Real-IP when the peer is
// one of the trusted proxies (the site's nginx), and the peer address
// otherwise, so a client cannot spoof its address to dodge IP limits.
func TrustedProxyIP(trusted []netip.Prefix) ClientIPFunc {
	return func(r *http.Request) string {
		peer := RemoteAddrIP(r)
		pa, err := netip.ParseAddr(peer)
		if err != nil {
			return peer
		}
		for _, p := range trusted {
			if !p.Contains(pa) {
				continue
			}
			if a, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
				return a.Unmap().String()
			}
			return peer
		}
		return peer
	}
}
