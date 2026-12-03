// Package outbound is the only way API code may call URLs that users or
// third parties supply (webhook endpoints, OIDC discovery). It refuses to
// connect to internal addresses, checking the IP actually dialled after DNS
// resolution so a hostname cannot be re-pointed at an internal service.
package outbound

import "net/netip"

// blockedPrefixes are ranges that are not reachable public internet hosts:
// shared/CGNAT, IETF protocol assignments, benchmarking, documentation,
// reserved, NAT64 (can translate to internal IPv4) and documentation IPv6.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
}

// BlockedAddress reports whether address must never be dialled by outbound
// requests. IPv4-mapped IPv6 addresses are judged as their IPv4 form.
func BlockedAddress(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsValid() ||
		address.IsUnspecified() ||
		address.IsLoopback() ||
		address.IsPrivate() ||
		address.IsLinkLocalUnicast() ||
		address.IsLinkLocalMulticast() ||
		address.IsInterfaceLocalMulticast() ||
		address.IsMulticast() {
		return true
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}
