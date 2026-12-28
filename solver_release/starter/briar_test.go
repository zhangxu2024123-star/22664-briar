package briar_test

import (
	"errors"
	"testing"

	"briar"
)

func testMask(bits uint8) uint32 {
	if bits == 0 {
		return 0
	}
	return ^uint32(0) << (32 - bits)
}

func mustPrefix(t *testing.T, s string) briar.Prefix {
	t.Helper()
	p, err := briar.ParsePrefix(s)
	if err != nil {
		t.Fatalf("ParsePrefix(%q) returned %v", s, err)
	}
	return p
}

func TestPublicParsePrefix(t *testing.T) {
	cases := []struct {
		in   string
		addr uint32
		bits uint8
		str  string
	}{
		{"0.0.0.0/0", 0x00000000, 0, "0.0.0.0/0"},
		{"255.255.255.255/32", 0xffffffff, 32, "255.255.255.255/32"},
		{"10.1.2.3/8", 0x0a000000, 8, "10.0.0.0/8"},
		{"192.168.1.77/24", 0xc0a80100, 24, "192.168.1.0/24"},
		{"172.16.5.9/12", 0xac100000, 12, "172.16.0.0/12"},
		{"1.2.3.4/31", 0x01020304, 31, "1.2.3.4/31"},
		{"127.0.0.1/0", 0x00000000, 0, "0.0.0.0/0"},
		{"8.8.8.8/17", 0x08080000, 17, "8.8.0.0/17"},
		{"10.0.0.0/9", 0x0a000000, 9, "10.0.0.0/9"},
	}
	for _, c := range cases {
		p := mustPrefix(t, c.in)
		if p.Addr != c.addr || p.Bits != c.bits {
			t.Fatalf("ParsePrefix(%q) = {%#x, %d}, want {%#x, %d}", c.in, p.Addr, p.Bits, c.addr, c.bits)
		}
		if got := p.String(); got != c.str {
			t.Fatalf("(%q).String() = %q, want %q", c.in, got, c.str)
		}
	}
}

func TestPublicParsePrefixRejects(t *testing.T) {
	bad := []string{
		"", "/", "/24", "10.0.0.0", "10.0.0.0/", "10.0.0.0/33", "10.0.0.0/-1",
		"10.0.0/24", "10.0.0.0.0/24", "10.0.0.256/24", "256.0.0.0/24",
		" 10.0.0.0/24", "10.0.0.0/24 ", "10.0.0.0/ 24", "010.0.0.0/8",
		"10.0.0.0/024", "10.0.0.0/24/1", "10.0.0.0/2a", "10..0.0/24",
		"::1/128",
	}
	for _, s := range bad {
		p, err := briar.ParsePrefix(s)
		if err == nil {
			t.Fatalf("ParsePrefix(%q) succeeded with %+v, want error", s, p)
		}
		if !errors.Is(err, briar.ErrInvalidPrefix) {
			t.Fatalf("ParsePrefix(%q) error %v does not wrap ErrInvalidPrefix", s, err)
		}
	}
}

func TestPublicPrefixBasics(t *testing.T) {
	p := briar.Prefix{Addr: 0x0a010203, Bits: 8}
	if !p.Valid() {
		t.Fatal("/8 prefix reported invalid")
	}
	if !p.Contains(0x0a000001) || !p.Contains(0x0affffff) {
		t.Fatal("/8 prefix did not contain addresses in its range")
	}
	if p.Contains(0x0b000001) {
		t.Fatal("/8 prefix contained an address outside its range")
	}
	if got := p.String(); got != "10.0.0.0/8" {
		t.Fatalf("String() = %q, want 10.0.0.0/8", got)
	}

	host := briar.Prefix{Addr: 0x01020304, Bits: 32}
	if !host.Contains(0x01020304) || host.Contains(0x01020305) {
		t.Fatal("/32 containment is wrong")
	}
	def := briar.Prefix{Bits: 0}
	if !def.Contains(0) || !def.Contains(0xffffffff) {
		t.Fatal("/0 must contain every address")
	}
	if got := (briar.Prefix{Addr: 0xdeadbeef, Bits: 0}).String(); got != "0.0.0.0/0" {
		t.Fatalf("String of non-canonical /0 = %q", got)
	}
	inv := briar.Prefix{Bits: 33}
	if inv.Valid() || inv.Contains(0) || inv.String() != "invalid" {
		t.Fatalf("invalid prefix methods disagree with the contract: %+v", inv)
	}
}

func TestPublicLookupLongestPrefixMatch(t *testing.T) {
	f := briar.NewFIB()
	for _, r := range []struct {
		cidr string
		via  uint32
	}{
		{"0.0.0.0/0", 1},
		{"10.0.0.0/8", 2},
		{"10.1.0.0/16", 3},
		{"10.1.2.0/24", 4},
		{"192.168.0.0/16", 5},
	} {
		if err := f.Set(mustPrefix(t, r.cidr), r.via); err != nil {
			t.Fatalf("Set(%s): %v", r.cidr, err)
		}
	}
	if f.Len() != 5 {
		t.Fatalf("Len() = %d, want 5", f.Len())
	}

	via, matched, ok := f.Lookup(0x0a010203)
	if !ok || via != 4 || matched.Addr != 0x0a010200 || matched.Bits != 24 {
		t.Fatalf("Lookup(10.1.2.3) = %d %v %v, want via 4 and 10.1.2.0/24", via, matched, ok)
	}
	via, matched, ok = f.Lookup(0x0a01ffff)
	if !ok || via != 3 || matched.Addr != 0x0a010000 || matched.Bits != 16 {
		t.Fatalf("Lookup(10.1.255.255) = %d %v %v, want via 3 and 10.1.0.0/16", via, matched, ok)
	}
	via, matched, ok = f.Lookup(0xc0a80101)
	if !ok || via != 5 || matched.Addr != 0xc0a80000 || matched.Bits != 16 {
		t.Fatalf("Lookup(192.168.1.1) = %d %v %v, want via 5", via, matched, ok)
	}
	via, matched, ok = f.Lookup(0x08080808)
	if !ok || via != 1 || matched.Addr != 0 || matched.Bits != 0 {
		t.Fatalf("Lookup(8.8.8.8) = %d %v %v, want default route via 1", via, matched, ok)
	}
}

func TestPublicNoMatch(t *testing.T) {
	f := briar.NewFIB()
	if via, matched, ok := f.Lookup(0x0a010203); ok || via != 0 || matched != (briar.Prefix{}) {
		t.Fatalf("empty FIB Lookup = %d %v %v, want zero values and ok=false", via, matched, ok)
	}
	if err := f.Set(mustPrefix(t, "10.0.0.0/8"), 9); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := f.Lookup(0x0b000001); ok {
		t.Fatal("Lookup outside every route must not match")
	}
}

func TestPublicSetDeleteAndGeneration(t *testing.T) {
	f := briar.NewFIB()
	if f.Generation() != 0 {
		t.Fatalf("new FIB generation = %d, want 0", f.Generation())
	}
	p := mustPrefix(t, "10.0.0.0/8")
	if err := f.Set(p, 100); err != nil {
		t.Fatal(err)
	}
	if f.Generation() != 1 {
		t.Fatalf("after first Set generation = %d, want 1", f.Generation())
	}
	if err := f.Set(p, 100); err != nil {
		t.Fatal(err)
	}
	if f.Generation() != 1 {
		t.Fatalf("no-op Set advanced generation to %d", f.Generation())
	}
	if err := f.Set(p, 101); err != nil {
		t.Fatal(err)
	}
	if f.Generation() != 2 {
		t.Fatalf("changed next hop: generation = %d, want 2", f.Generation())
	}
	removed, err := f.Delete(mustPrefix(t, "10.0.0.0/8"))
	if err != nil || !removed || f.Generation() != 3 {
		t.Fatalf("Delete existing = %v, %v, generation %d", removed, err, f.Generation())
	}
	removed, err = f.Delete(p)
	if err != nil || removed || f.Generation() != 3 {
		t.Fatalf("Delete absent = %v, %v, generation %d", removed, err, f.Generation())
	}
	if err := f.Set(briar.Prefix{Bits: 33}, 1); !errors.Is(err, briar.ErrInvalidPrefix) {
		t.Fatalf("Set with Bits=33 returned %v", err)
	}
	if _, err := f.Delete(briar.Prefix{Bits: 33}); !errors.Is(err, briar.ErrInvalidPrefix) {
		t.Fatalf("Delete with Bits=33 returned %v", err)
	}
	if f.Generation() != 3 || f.Len() != 0 {
		t.Fatalf("invalid calls changed state: generation %d len %d", f.Generation(), f.Len())
	}
}

func TestPublicApplyOrderAndGeneration(t *testing.T) {
	f := briar.NewFIB()
	a := mustPrefix(t, "10.0.0.0/8")
	b := mustPrefix(t, "10.1.0.0/16")
	c := mustPrefix(t, "10.1.2.0/24")
	err := f.Apply([]briar.Op{
		{Prefix: a, Via: 1},
		{Prefix: b, Via: 2},
		{Prefix: c, Via: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Len() != 3 || f.Generation() != 1 {
		t.Fatalf("after batch: len=%d generation=%d, want 3 and 1", f.Len(), f.Generation())
	}

	// Several changes in one batch advance the generation only once; the last
	// upsert for a prefix wins.
	err = f.Apply([]briar.Op{
		{Prefix: b, Via: 20},
		{Prefix: b, Via: 21},
		{Prefix: a, Delete: true},
		{Prefix: a, Delete: true},
		{Prefix: mustPrefix(t, "192.168.0.0/16"), Via: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Len() != 3 || f.Generation() != 2 {
		t.Fatalf("after second batch: len=%d generation=%d, want 3 and 2", f.Len(), f.Generation())
	}
	via, matched, ok := f.Lookup(0x0a010203)
	if !ok || via != 3 || matched != c {
		t.Fatalf("lookup after batch = %d %v %v, want route %v via 3", via, matched, ok, c)
	}
	via, _, ok = f.Lookup(0x0a01ffff)
	if !ok || via != 21 {
		t.Fatalf("lookup of 10.1.255.255 = %d %v, want via 21 (10.1/16)", via, ok)
	}

	if err := f.Apply(nil); err != nil || f.Generation() != 2 {
		t.Fatalf("Apply(nil) = %v, generation %d", err, f.Generation())
	}
}

func TestPublicApplyIsAtomic(t *testing.T) {
	f := briar.NewFIB()
	if err := f.Apply([]briar.Op{
		{Prefix: mustPrefix(t, "10.0.0.0/8"), Via: 1},
		{Prefix: mustPrefix(t, "10.1.0.0/16"), Via: 2},
	}); err != nil {
		t.Fatal(err)
	}
	gen, n := f.Generation(), f.Len()
	err := f.Apply([]briar.Op{
		{Prefix: mustPrefix(t, "10.1.0.0/16"), Delete: true},
		{Prefix: mustPrefix(t, "192.168.0.0/16"), Via: 3},
		{Prefix: briar.Prefix{Bits: 33}, Via: 4},
	})
	if !errors.Is(err, briar.ErrInvalidPrefix) {
		t.Fatalf("Apply with invalid op returned %v", err)
	}
	if f.Generation() != gen || f.Len() != n {
		t.Fatalf("failed Apply changed state: generation %d->%d len %d->%d", gen, f.Generation(), n, f.Len())
	}
	if via, _, ok := f.Lookup(0x0a010203); !ok || via != 2 {
		t.Fatalf("failed Apply changed lookup: via=%d ok=%v", via, ok)
	}
}

func TestPublicDeleteRevivesShorterRoute(t *testing.T) {
	f := briar.NewFIB()
	for _, r := range []struct {
		cidr string
		via  uint32
	}{
		{"10.0.0.0/8", 1},
		{"10.1.0.0/16", 2},
		{"10.1.2.0/24", 3},
	} {
		if err := f.Set(mustPrefix(t, r.cidr), r.via); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Delete(mustPrefix(t, "10.1.0.0/16")); err != nil {
		t.Fatal(err)
	}
	via, matched, ok := f.Lookup(0x0a010203)
	if !ok || via != 3 || matched.Bits != 24 {
		t.Fatalf("after deleting /16 lookup = via %d bits %d ok %v, want /24 via 3", via, matched.Bits, ok)
	}
	if _, err := f.Delete(mustPrefix(t, "10.1.2.0/24")); err != nil {
		t.Fatal(err)
	}
	via, matched, ok = f.Lookup(0x0a010203)
	if !ok || via != 1 || matched.Bits != 8 {
		t.Fatalf("after deleting /24 lookup = via %d bits %d ok %v, want /8 via 1", via, matched.Bits, ok)
	}
}

func TestPublicNonCanonicalPrefixStruct(t *testing.T) {
	f := briar.NewFIB()
	if err := f.Set(briar.Prefix{Addr: 0x0a010203, Bits: 8}, 7); err != nil {
		t.Fatal(err)
	}
	via, matched, ok := f.Lookup(0x0a040506)
	if !ok || via != 7 || matched.Addr != 0x0a000000 || matched.Bits != 8 {
		t.Fatalf("non-canonical Set lookup = %d %v %v", via, matched, ok)
	}
	if err := f.Set(briar.Prefix{Addr: 0x0a000000, Bits: 16}, 8); err != nil {
		t.Fatal(err)
	}
	if via, _, _ := f.Lookup(0x0a000506); via != 8 {
		t.Fatalf("canonical /16 was not found: via=%d", via)
	}
	removed, err := f.Delete(briar.Prefix{Addr: 0x0a010203, Bits: 8})
	if err != nil || !removed {
		t.Fatalf("Delete of non-canonical /8 = %v, %v", removed, err)
	}
	if f.Len() != 1 {
		t.Fatalf("Len after delete = %d, want 1", f.Len())
	}
}

func TestPublicNestedPrefixes(t *testing.T) {
	f := briar.NewFIB()
	addr := uint32(0xcb007105) // 203.0.113.5
	for bits := uint8(0); bits <= 32; bits++ {
		p := briar.Prefix{Addr: addr & testMask(bits), Bits: bits}
		if err := f.Set(p, uint32(bits)); err != nil {
			t.Fatalf("Set /%d: %v", bits, err)
		}
	}
	if f.Len() != 33 {
		t.Fatalf("Len = %d, want 33", f.Len())
	}
	via, matched, ok := f.Lookup(addr)
	if !ok || via != 32 || matched.Bits != 32 || matched.Addr != addr {
		t.Fatalf("Lookup(nested /32) = via %d matched %v ok %v", via, matched, ok)
	}
	for bits := uint8(32); bits > 0; bits-- {
		p := briar.Prefix{Addr: addr & testMask(bits), Bits: bits}
		removed, err := f.Delete(p)
		if err != nil || !removed {
			t.Fatalf("Delete /%d = %v, %v", bits, removed, err)
		}
		via, matched, ok = f.Lookup(addr)
		if !ok || via != uint32(bits-1) || matched.Bits != bits-1 {
			t.Fatalf("after deleting /%d: via %d matched %v ok %v, want /%d", bits, via, matched, ok, bits-1)
		}
	}
}
