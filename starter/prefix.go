// Package briar implements a small userspace IPv4 forwarding information base
// (FIB): a longest-prefix-match table whose routes can be changed atomically.
package briar

import (
	"errors"
	"strconv"
)

// ErrInvalidPrefix is returned whenever a prefix is malformed or has more
// than 32 significant bits.
var ErrInvalidPrefix = errors.New("briar: invalid prefix")

// Prefix is an IPv4 prefix in host byte order: Addr is a 32-bit address and
// Bits is the number of leading network bits (0..32). Addr may carry host
// bits; every FIB operation treats those bits as if they were zero.
type Prefix struct {
	Addr uint32
	Bits uint8
}

// Op is one mutation in an Apply batch. Delete removes the route for Prefix;
// otherwise Prefix is inserted (or its next hop is replaced by Via).
type Op struct {
	Prefix Prefix
	Via    uint32
	Delete bool
}

// maskFor returns the network mask for bits leading bits. It must only be
// called with bits <= 32.
func maskFor(bits uint8) uint32 {
	if bits == 0 {
		return 0
	}
	return ^uint32(0) << (32 - bits)
}

// Valid reports whether the prefix length is in 0..32.
func (p Prefix) Valid() bool { return p.Bits <= 32 }

// Contains reports whether addr falls inside p. A prefix with more than 32
// bits contains nothing.
func (p Prefix) Contains(addr uint32) bool {
	if p.Bits > 32 {
		return false
	}
	if p.Bits == 0 {
		return true
	}
	mask := maskFor(p.Bits)
	return addr&mask == p.Addr&mask
}

// String returns the canonical CIDR form of a valid prefix ("10.0.0.0/8").
// Host bits are always masked off. It returns "invalid" when Bits > 32.
func (p Prefix) String() string {
	if p.Bits > 32 {
		return "invalid"
	}
	a := p.Addr & maskFor(p.Bits)
	return strconv.Itoa(int(a>>24)) + "." +
		strconv.Itoa(int(a>>16&0xff)) + "." +
		strconv.Itoa(int(a>>8&0xff)) + "." +
		strconv.Itoa(int(a&0xff)) + "/" +
		strconv.Itoa(int(p.Bits))
}

// parseOctet parses one dotted-decimal octet: 1-3 ASCII digits, value 0..255,
// no leading zero unless the octet is exactly "0".
func parseOctet(t string) (uint32, bool) {
	if len(t) == 0 || len(t) > 3 {
		return 0, false
	}
	if len(t) > 1 && t[0] == '0' {
		return 0, false
	}
	var v uint32
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return 0, false
		}
		v = v*10 + uint32(t[i]-'0')
	}
	if v > 255 {
		return 0, false
	}
	return v, true
}

// parsePrefixLength parses the prefix length after the slash: 1-2 ASCII
// digits, value 0..32, no leading zero unless the value is zero.
func parsePrefixLength(t string) (uint8, bool) {
	if len(t) == 0 || len(t) > 2 {
		return 0, false
	}
	if len(t) > 1 && t[0] == '0' {
		return 0, false
	}
	var v int
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return 0, false
		}
		v = v*10 + int(t[i]-'0')
	}
	if v > 32 {
		return 0, false
	}
	return uint8(v), true
}

// ParsePrefix parses a strict IPv4 CIDR string of the form "a.b.c.d/n".
// Each octet is one to three decimal digits with no leading zero (unless the
// octet is exactly "0"); n is "0" or a decimal number 1..32 with no leading
// zero. The slash is mandatory. No spaces, signs, IPv6 or zone suffixes are
// accepted. Host bits are allowed in the input and are cleared: the returned
// prefix is canonical. Every malformed input returns ErrInvalidPrefix.
func ParsePrefix(s string) (Prefix, error) {
	slash := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			if slash >= 0 {
				return Prefix{}, ErrInvalidPrefix
			}
			slash = i
		}
	}
	if slash <= 0 || slash == len(s)-1 {
		return Prefix{}, ErrInvalidPrefix
	}
	ipPart := s[:slash]
	lenPart := s[slash+1:]

	var addr uint32
	start := 0
	octets := 0
	for i := 0; i <= len(ipPart); i++ {
		if i == len(ipPart) || ipPart[i] == '.' {
			if octets >= 4 {
				return Prefix{}, ErrInvalidPrefix
			}
			v, ok := parseOctet(ipPart[start:i])
			if !ok {
				return Prefix{}, ErrInvalidPrefix
			}
			addr = addr<<8 | v
			octets++
			start = i + 1
		}
	}
	if octets != 4 {
		return Prefix{}, ErrInvalidPrefix
	}
	bits, ok := parsePrefixLength(lenPart)
	if !ok {
		return Prefix{}, ErrInvalidPrefix
	}
	return Prefix{Addr: addr & maskFor(bits), Bits: bits}, nil
}
