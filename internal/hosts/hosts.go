// Package hosts compares the names of other machines, which people allow and applications ask for.
package hosts

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

const (
	// usualPort is that of encrypted web pages. Any other one is a part of the name.
	usualPort = 443
	longest   = 253
	// below stands before a name for all that end with it.
	below = "*."
)

var form = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)

// host is a name or address with a port.
type host struct {
	name string // Addresses of IPv6 have their brackets.
	port uint16
}

func (h host) String() string {
	if h.port == usualPort {
		return h.name
	}
	return h.address()
}

func (h host) address() string { return h.name + ":" + strconv.Itoa(int(h.port)) }

func parse(text string) (host, error) {
	h := host{name: text, port: usualPort}
	if colon := strings.LastIndexByte(text, ':'); colon > strings.LastIndexByte(text, ']') {
		port, err := strconv.ParseUint(text[colon+1:], 10, 16)
		if err != nil || port == 0 {
			return host{}, fmt.Errorf("%q has no valid port", text)
		}
		h = host{name: text[:colon], port: uint16(port)}
	}
	if strings.HasPrefix(h.name, "[") {
		address, err := netip.ParseAddr(strings.TrimSuffix(h.name[1:], "]"))
		if err != nil || !strings.HasSuffix(h.name, "]") || !address.Is6() || address.Zone() != "" {
			return host{}, fmt.Errorf("%q is not an address", text)
		}
		if h.name = "[" + address.String() + "]"; address.Is4In6() {
			h.name = address.Unmap().String()
		}
		return h, nil
	}
	h.name = strings.ToLower(strings.TrimSuffix(h.name, "."))
	if len(h.name) > longest || !form.MatchString(h.name) {
		return host{}, fmt.Errorf("%q is not the name of a host", text)
	}
	return h, nil
}

// Canonical returns the only spelling of a host, without the port if that is the usual one.
func Canonical(text string) (string, error) {
	h, err := parse(text)
	if err != nil {
		return "", err
	}
	return h.String(), nil
}

// CheckPattern accepts what Match understands: a host, or all below a name, such as "*.example.org".
func CheckPattern(pattern string) error {
	_, err := parse(strings.TrimPrefix(pattern, below))
	return err
}

// Match tells whether one of the patterns stands for a host.
func Match(patterns []string, text string) bool {
	wanted, err := parse(text)
	if err != nil {
		return false
	}
	for _, pattern := range patterns {
		name, all := strings.CutPrefix(pattern, below)
		allowed, err := parse(name)
		if err != nil || allowed.port != wanted.port {
			continue
		}
		if !all && allowed.name == wanted.name || all && strings.HasSuffix(wanted.name, "."+allowed.name) {
			return true
		}
	}
	return false
}

// Address is where to connect to, always with the port.
func Address(text string) (string, error) {
	h, err := parse(text)
	return h.address(), err
}

// IP returns the address if the host is one, instead of a name.
func IP(text string) (netip.Addr, bool) {
	address, err := Address(text)
	if err != nil {
		return netip.Addr{}, false
	}
	name, _, err := net.SplitHostPort(address)
	if err != nil {
		return netip.Addr{}, false
	}
	ip, err := netip.ParseAddr(name)
	return ip, err == nil
}
