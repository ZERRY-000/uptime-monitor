package probe

import (
	"errors"
	"net/netip"
	"syscall"
)

var errNotPublic = errors.New("address is not public")

// Parts of the public ranges that are reserved for something else (IANA special-purpose registries).
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // "this network"
	netip.MustParsePrefix("100.64.0.0/10"),   // carrier NAT, also Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),    // protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // documentation
	netip.MustParsePrefix("192.88.99.0/24"),  // old 6to4 relays
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // documentation
	netip.MustParsePrefix("203.0.113.0/24"),  // documentation
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved, and broadcast
	netip.MustParsePrefix("2001::/23"),       // protocol assignments, also Teredo (hides an IPv4)
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
	netip.MustParsePrefix("2002::/16"),       // 6to4 (hides an IPv4)
	netip.MustParsePrefix("3fff::/20"),       // documentation
}

// All public IPv6 addresses are in here. Everything outside is refused without being listed.
var publicIPv6 = netip.MustParsePrefix("2000::/3")

// IsPublic reports whether ip is an ordinary address on the internet. Users choose the URLs, so
// without this check a monitor could reach the database next door or a cloud's 169.254.169.254.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap() // ::ffff:127.0.0.1 is 127.0.0.1
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false // loopback, link-local, multicast, unspecified, 10/8, 172.16/12, 192.168/16, fc00::/7
	}
	if ip.Is6() && !publicIPv6.Contains(ip) {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// guard returns a net.Dialer.Control function. Go calls it after the DNS lookup and right before
// each connect, with the IP it is about to use. Checking the URL's host earlier would not be
// enough: the name can resolve to another IP a moment later (DNS rebinding), and a redirect can
// lead anywhere.
func guard(allow func(netip.Addr) bool) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !allow(ap.Addr()) {
			return errNotPublic
		}
		return nil
	}
}
