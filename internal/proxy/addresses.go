package proxy

import (
	"errors"
	"net"
	"net/netip"
	"slices"
)

var (
	errMachine = errors.New("it leads to this machine itself")
	errLocal   = errors.New("it leads to the local network, which only hosts in the configuration may do")
)

// localNetworks are those that are not on the internet, in addition to what the standard library knows.
var localNetworks = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // Shared by customers of a provider, and used by Tailscale.
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
}

var (
	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")
	broadcast   = netip.MustParseAddr("255.255.255.255")
	// translated addresses lead to those of IPv4 in their last bytes.
	translated = netip.MustParsePrefix("64:ff9b::/96")
)

// networksOf returns the machine's own addresses, each with the size of its network.
func networksOf(addresses []net.Addr) ([]netip.Prefix, error) {
	var own []netip.Prefix
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		if err != nil {
			return nil, err
		}
		own = append(own, prefix)
	}
	return own, nil
}

// checkAddress refuses the machine itself in any case, and its local networks unless they are allowed.
func checkAddress(ip netip.Addr, own []netip.Prefix, local bool) error {
	ip = ip.Unmap().WithZone("")
	if translated.Contains(ip) {
		bytes := ip.As16()
		ip = netip.AddrFrom4([4]byte(bytes[12:]))
	}
	switch {
	case isMachine(ip, own):
		return errMachine
	case !local && isLocal(ip, own):
		return errLocal
	}
	return nil
}

func isMachine(ip netip.Addr, own []netip.Prefix) bool {
	return ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip == broadcast || thisNetwork.Contains(ip) ||
		slices.ContainsFunc(own, func(network netip.Prefix) bool { return network.Addr() == ip })
}

func isLocal(ip netip.Addr, own []netip.Prefix) bool {
	contains := func(network netip.Prefix) bool { return network.Masked().Contains(ip) }
	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || slices.ContainsFunc(localNetworks, contains) || slices.ContainsFunc(own, contains)
}
