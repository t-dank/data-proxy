// Package netutil has client IP and IP allow list helpers.
package netutil

import (
	"net/http"
	"net/netip"
)

// ParsePrefix accepts "10.0.0.5" or "10.0.0.0/8".
func ParsePrefix(s string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Masked(), nil
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

// AllowList is a list of networks. An empty list allows every address.
type AllowList []netip.Prefix

func ParseAllowList(entries []string) (AllowList, error) {
	var l AllowList
	for _, e := range entries {
		p, err := ParsePrefix(e)
		if err != nil {
			return nil, err
		}
		l = append(l, p)
	}
	return l, nil
}

func (l AllowList) Allows(ip netip.Addr) bool {
	if len(l) == 0 {
		return true
	}
	for _, n := range l {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// RemoteIP ignores X-Forwarded-For on purpose: the caller sets it, so it
// would let anyone bypass allow lists.
func RemoteIP(r *http.Request) netip.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr().Unmap()
}
