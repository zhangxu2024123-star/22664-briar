package briar_test

// Hidden oracle tests for order 22664 (briar FIB performance optimization).
//
// These tests treat the package as a black box: they only use the exported
// API and compare it with independent models written here (a map of canonical
// prefixes plus a linear longest-match scan). They are copied into a fresh
// module together with the candidate implementation and a frozen public test.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"testing"

	"briar"
)

// ---------------------------------------------------------------------------
// Independent model
// ---------------------------------------------------------------------------

type hiddenOracle struct {
	routes map[briar.Prefix]uint32
	gen    uint64
}

func newHiddenOracle() *hiddenOracle {
	return &hiddenOracle{routes: make(map[briar.Prefix]uint32)}
}

func hiddenMask(bits uint8) uint32 {
	if bits == 0 {
		return 0
	}
	return ^uint32(0) << (32 - bits)
}

func hiddenCanon(p briar.Prefix) briar.Prefix {
	return briar.Prefix{Addr: p.Addr & hiddenMask(p.Bits), Bits: p.Bits}
}

func (o *hiddenOracle) apply(ops []briar.Op) error {
	for i := range ops {
		if ops[i].Prefix.Bits > 32 {
			return briar.ErrInvalidPrefix
		}
	}
	changed := false
	for i := range ops {
		op := ops[i]
		p := hiddenCanon(op.Prefix)
		if op.Delete {
			if _, ok := o.routes[p]; ok {
				delete(o.routes, p)
				changed = true
			}
			continue
		}
		if old, ok := o.routes[p]; ok {
			if old != op.Via {
				o.routes[p] = op.Via
				changed = true
			}
			continue
		}
		o.routes[p] = op.Via
		changed = true
	}
	if changed {
		o.gen++
	}
	return nil
}

func (o *hiddenOracle) lookup(addr uint32) (uint32, briar.Prefix, bool) {
	bestBits := -1
	var (
		best briar.Prefix
		via  uint32
	)
	for p, v := range o.routes {
		if int(p.Bits) <= bestBits {
			continue
		}
		if addr&hiddenMask(p.Bits) == p.Addr {
			bestBits = int(p.Bits)
			best = p
			via = v
		}
	}
	if bestBits < 0 {
		return 0, briar.Prefix{}, false
	}
	return via, best, true
}

func hiddenPick(rng *rand.Rand, o *hiddenOracle) uint32 {
	if len(o.routes) > 0 && rng.Intn(2) == 0 {
		n := rng.Intn(len(o.routes))
		for p := range o.routes {
			if n == 0 {
				return p.Addr | (rng.Uint32() &^ hiddenMask(p.Bits))
			}
			n--
		}
	}
	switch rng.Intn(10) {
	case 0:
		return 0
	case 1:
		return ^uint32(0)
	}
	return rng.Uint32()
}

func hiddenCheck(t *testing.T, f *briar.FIB, o *hiddenOracle, rng *rand.Rand, label string) {
	t.Helper()
	if got := f.Len(); got != len(o.routes) {
		t.Fatalf("%s: Len()=%d, oracle=%d", label, got, len(o.routes))
	}
	if got := f.Generation(); got != o.gen {
		t.Fatalf("%s: Generation()=%d, oracle=%d", label, got, o.gen)
	}
	for i := 0; i < 6; i++ {
		a := hiddenPick(rng, o)
		gv, gp, gok := f.Lookup(a)
		wv, wp, wok := o.lookup(a)
		if gok != wok || gv != wv || gp != wp {
			t.Fatalf("%s: Lookup(%#08x)=(%d,%v,%v), oracle=(%d,%v,%v)", label, a, gv, gp, gok, wv, wp, wok)
		}
		if gok && gp.Addr&hiddenMask(gp.Bits) != gp.Addr {
			t.Fatalf("%s: Lookup(%#08x) returned non-canonical prefix %v", label, a, gp)
		}
	}
}

func hiddenRandOp(rng *rand.Rand, allowInvalid bool) briar.Op {
	bits := uint8(rng.Intn(33))
	if allowInvalid && rng.Intn(100) < 3 {
		bits = uint8(33 + rng.Intn(6))
	}
	return briar.Op{
		Prefix: briar.Prefix{Addr: rng.Uint32(), Bits: bits},
		Via:    rng.Uint32(),
		Delete: rng.Intn(3) == 0,
	}
}

// ---------------------------------------------------------------------------
// Parsing and prefix value semantics
// ---------------------------------------------------------------------------

func hiddenIP4(a, b, c, d uint32) uint32 {
	return a<<24 | b<<16 | c<<8 | d
}

func TestHiddenParsePrefixOracle(t *testing.T) {
	type validCase struct {
		in   string
		addr uint32
		bits uint8
	}
	valid := []validCase{
		{"0.0.0.0/0", hiddenIP4(0, 0, 0, 0), 0},
		{"255.255.255.255/32", hiddenIP4(255, 255, 255, 255), 32},
		{"10.1.2.3/8", hiddenIP4(10, 0, 0, 0), 8},
		{"192.168.1.77/24", hiddenIP4(192, 168, 1, 0), 24},
		{"172.16.5.9/12", hiddenIP4(172, 16, 0, 0), 12},
		{"1.2.3.4/31", hiddenIP4(1, 2, 3, 4), 31},
		{"127.0.0.1/0", hiddenIP4(0, 0, 0, 0), 0},
		{"8.8.8.8/17", hiddenIP4(8, 8, 0, 0), 17},
		{"10.0.0.0/9", hiddenIP4(10, 0, 0, 0), 9},
		{"203.0.113.5/32", hiddenIP4(203, 0, 113, 5), 32},
		{"100.64.0.1/10", hiddenIP4(100, 64, 0, 0), 10},
		{"198.51.100.77/30", hiddenIP4(198, 51, 100, 76), 30},
		{"1.2.3.4/1", hiddenIP4(0, 0, 0, 0), 1},
		{"128.0.0.1/1", hiddenIP4(128, 0, 0, 0), 1},
		{"223.255.255.255/15", hiddenIP4(223, 254, 0, 0), 15},
		{"0.0.0.0/32", hiddenIP4(0, 0, 0, 0), 32},
		{"9.9.9.9/24", hiddenIP4(9, 9, 9, 0), 24},
		{"55.66.77.88/27", hiddenIP4(55, 66, 77, 64), 27},
	}
	for _, c := range valid {
		p, err := briar.ParsePrefix(c.in)
		if err != nil || p.Addr != c.addr || p.Bits != c.bits {
			t.Fatalf("ParsePrefix(%q)=(%#x,%d,%v), want (%#x,%d,nil)", c.in, p.Addr, p.Bits, err, c.addr, c.bits)
		}
		wantStr := fmt.Sprintf("%d.%d.%d.%d/%d", c.addr>>24, c.addr>>16&255, c.addr>>8&255, c.addr&255, c.bits)
		if got := p.String(); got != wantStr {
			t.Fatalf("(%q).String()=%q, want %q", c.in, got, wantStr)
		}
		back, err := briar.ParsePrefix(p.String())
		if err != nil || back != p {
			t.Fatalf("round trip of %q failed: %v %v", p.String(), back, err)
		}
	}

	bad := []string{
		"", "/", "/24", "1.2.3.4", "1.2.3.4/", "1.2.3.4/33", "1.2.3.4/34", "1.2.3.4/99",
		"1.2.3.4/100", "1.2.3.4/-1", "1.2.3.4/+24", "1.2.3.4/ 24", "1.2.3.4/24 ",
		" 1.2.3.4/24", "1.2.3.4 /24", "1.2.3.4/2 4", "1.2.3.4/24\n", "1.2.3.4/24\t",
		"1.2.3.4/024", "1.2.3.4/00", "1.2.3.4/01", "1.2.3.4/2a", "1.2.3.4/0x18",
		"1.2.3.4/24/24", "1.2.3.4//24", "1.2.3.4/24.", "1.2.3.4/24.0", "1.2.3.4/32extra",
		"1.2.3.4/3.2", "1.2.3.4/4294967296", "01.2.3.4/24", "1.02.3.4/24", "1.2.03.4/24",
		"1.2.3.04/24", "001.2.3.4/24", "1.2.3.256/24", "256.2.3.4/24", "1.2.3.1000/24",
		"1.2.3/24", "1.2.3.4.5/24", "1.2/24", "1.2.3./24", "1..3.4/24", ".1.2.3.4/24",
		"1.2.3.4:24", "1.2.3.4/24:0", "1.2.3.4/255.255.255.0", "1.2.3.4/0.0.0.0",
		"::1/128", "::ffff:1.2.3.4/24", "1.2.3.4%eth0/24", "1.2.3.4/24\ufeff",
		"1.2.3.4/24/", "1.2.3.4/+0", "1.2.3.4/*", "1.2.3.4/24\x00", "\x001.2.3.4/24",
		"１２７.0.0.1/8", "1.2.3.4/２４", "1.2.3.4/24\x0b", "1.2.3.4/0 ",
	}
	for _, s := range bad {
		p, err := briar.ParsePrefix(s)
		if err == nil {
			t.Fatalf("ParsePrefix(%q)={%#x,%d}, want error", s, p.Addr, p.Bits)
		}
		if !errors.Is(err, briar.ErrInvalidPrefix) {
			t.Fatalf("ParsePrefix(%q) error %v does not wrap ErrInvalidPrefix", s, err)
		}
	}
}

func TestHiddenPrefixMethodsBoundary(t *testing.T) {
	for bits := 0; bits <= 32; bits++ {
		b := uint8(bits)
		base := hiddenIP4(10, 20, 30, 40) & hiddenMask(b)
		p := briar.Prefix{Addr: base | (hiddenIP4(1, 2, 3, 4) &^ hiddenMask(b)), Bits: b}
		if !p.Valid() {
			t.Fatalf("/%d reported invalid", bits)
		}
		if !p.Contains(0) && bits == 0 {
			t.Fatal("/0 must contain 0")
		}
		if b == 0 {
			if !p.Contains(0) || !p.Contains(^uint32(0)) {
				t.Fatal("/0 must contain every address")
			}
			if p.String() != "0.0.0.0/0" {
				t.Fatalf("non-canonical /0 String()=%q", p.String())
			}
			continue
		}
		lo := base
		hi := base | ^hiddenMask(b)
		if !p.Contains(lo) || !p.Contains(hi) {
			t.Fatalf("/%d prefix must contain its first (%#x) and last (%#x) address", bits, lo, hi)
		}
		if base != 0 && p.Contains(base-1) {
			t.Fatalf("/%d prefix must not contain the address before its network", bits)
		}
		if hi != ^uint32(0) && p.Contains(hi+1) {
			t.Fatalf("/%d prefix must not contain the address after its broadcast", bits)
		}
		want := fmt.Sprintf("%d.%d.%d.%d/%d", base>>24, base>>16&255, base>>8&255, base&255, bits)
		if got := p.String(); got != want {
			t.Fatalf("/%d String()=%q, want %q", bits, got, want)
		}
	}
	for _, bits := range []uint8{33, 34, 100, 255} {
		p := briar.Prefix{Addr: 0xffffffff, Bits: bits}
		if p.Valid() || p.Contains(0) || p.Contains(0xffffffff) || p.String() != "invalid" {
			t.Fatalf("invalid prefix %+v misbehaves: valid=%v contains=%v string=%q", p, p.Valid(), p.Contains(0), p.String())
		}
	}
	// Contains must ignore host bits of the receiver.
	a := briar.Prefix{Addr: hiddenIP4(10, 20, 30, 40), Bits: 16}
	if !a.Contains(hiddenIP4(10, 20, 255, 255)) || a.Contains(hiddenIP4(10, 21, 0, 0)) {
		t.Fatal("Contains() does not mask the receiver's host bits correctly")
	}
}

// ---------------------------------------------------------------------------
// Apply / generation semantics
// ---------------------------------------------------------------------------

func TestHiddenApplySemanticsOracle(t *testing.T) {
	f := briar.NewFIB()
	o := newHiddenOracle()
	rng := rand.New(rand.NewSource(12345))
	check := func(label string) { t.Helper(); hiddenCheck(t, f, o, rng, label) }

	check("empty")
	if err := f.Apply(nil); err != nil {
		t.Fatal(err)
	}
	check("nil-apply")
	if err := f.Apply([]briar.Op{}); err != nil {
		t.Fatal(err)
	}
	check("empty-apply")

	p8 := briar.Prefix{Addr: hiddenIP4(10, 0, 0, 0), Bits: 8}
	p16 := briar.Prefix{Addr: hiddenIP4(10, 1, 0, 0), Bits: 16}
	steps := [][]briar.Op{
		{{Prefix: p8, Via: 1}},
		{{Prefix: p8, Via: 1}},
		{{Prefix: p8, Via: 2}},
		{{Prefix: p16, Via: 3}, {Prefix: p16, Delete: true}},
		{{Prefix: p16, Delete: true}},
		{{Prefix: p8, Delete: true}, {Prefix: p8, Delete: true}},
		{{Prefix: p8, Via: 5}},
		{{Prefix: p16, Via: 6}, {Prefix: p16, Via: 7}, {Prefix: p16, Delete: true}, {Prefix: p16, Via: 8}},
	}
	for i, ops := range steps {
		if err := f.Apply(ops); err != nil {
			t.Fatalf("step %d Apply: %v", i, err)
		}
		if err := o.apply(ops); err != nil {
			t.Fatalf("oracle step %d Apply: %v", i, err)
		}
		check(fmt.Sprintf("apply-step-%d", i))
	}
	// The key insert-then-delete-a-fresh-prefix case: generation advances even
	// though the net route set is unchanged.
	genBefore := f.Generation()
	p24 := briar.Prefix{Addr: hiddenIP4(10, 1, 2, 0), Bits: 24}
	if err := f.Apply([]briar.Op{{Prefix: p24, Via: 100}, {Prefix: p24, Delete: true}}); err != nil {
		t.Fatal(err)
	}
	if err := o.apply([]briar.Op{{Prefix: p24, Via: 100}, {Prefix: p24, Delete: true}}); err != nil {
		t.Fatal(err)
	}
	if f.Generation() != genBefore+1 {
		t.Fatalf("insert+delete of a fresh prefix: generation %d -> %d, want +1", genBefore, f.Generation())
	}
	check("insert-delete-fresh")
	if _, _, ok := f.Lookup(hiddenIP4(10, 1, 2, 3)); !ok {
		t.Fatal("route unexpectedly missing after insert+delete-fresh transaction")
	}

	// Set/Delete convenience methods follow the same rules.
	if err := f.Set(briar.Prefix{Addr: hiddenIP4(192, 168, 7, 9), Bits: 16}, 44); err != nil {
		t.Fatal(err)
	}
	o.apply([]briar.Op{{Prefix: briar.Prefix{Addr: hiddenIP4(192, 168, 7, 9), Bits: 16}, Via: 44}})
	check("noncanonical-set")
	vs, ms, ok := f.Lookup(hiddenIP4(192, 168, 7, 9))
	if !ok || vs != 44 || ms != (briar.Prefix{Addr: hiddenIP4(192, 168, 0, 0), Bits: 16}) {
		t.Fatalf("non-canonical Set lookup = %d %v %v", vs, ms, ok)
	}
	removed, err := f.Delete(briar.Prefix{Addr: hiddenIP4(192, 168, 7, 9), Bits: 16})
	if err != nil || !removed {
		t.Fatalf("Delete non-canonical = %v, %v", removed, err)
	}
	o.apply([]briar.Op{{Prefix: briar.Prefix{Addr: hiddenIP4(192, 168, 7, 9), Bits: 16}, Delete: true}})
	check("noncanonical-delete")

	// Set with the same value twice and Delete absent do not advance.
	g := f.Generation()
	if err := f.Set(briar.Prefix{Addr: hiddenIP4(10, 0, 0, 0), Bits: 8}, 5); err != nil {
		t.Fatal(err)
	}
	if err := f.Set(briar.Prefix{Addr: hiddenIP4(10, 0, 0, 0), Bits: 8}, 5); err != nil {
		t.Fatal(err)
	}
	if f.Generation() != g {
		t.Fatalf("no-op Set advanced generation %d -> %d", g, f.Generation())
	}
	if removed, err := f.Delete(briar.Prefix{Addr: hiddenIP4(172, 16, 0, 0), Bits: 12}); err != nil || removed {
		t.Fatalf("Delete absent = %v, %v", removed, err)
	}
	if f.Generation() != g {
		t.Fatalf("absent Delete advanced generation %d -> %d", g, f.Generation())
	}
}

func TestHiddenApplyAtomicityOracle(t *testing.T) {
	for _, seed := range []int64{3, 19, 2026} {
		rng := rand.New(rand.NewSource(seed))
		f := briar.NewFIB()
		o := newHiddenOracle()
		for round := 0; round < 40; round++ {
			// A random valid batch first.
			n := 1 + rng.Intn(7)
			valid := make([]briar.Op, n)
			for i := range valid {
				valid[i] = hiddenRandOp(rng, false)
			}
			if err := f.Apply(valid); err != nil {
				t.Fatalf("seed %d round %d: valid Apply returned %v", seed, round, err)
			}
			o.apply(valid)

			// Now build a batch that is valid except for one bad op at a
			// varying position. Nothing may change and the error is returned.
			bad := make([]briar.Op, 0, n+1)
			for i := 0; i < n; i++ {
				bad = append(bad, hiddenRandOp(rng, false))
			}
			pos := rng.Intn(len(bad) + 1)
			bad = append(bad, briar.Op{})
			copy(bad[pos+1:], bad[pos:])
			bad[pos] = briar.Op{
				Prefix: briar.Prefix{Addr: rng.Uint32(), Bits: uint8(33 + rng.Intn(10))},
				Via:    rng.Uint32(),
			}
			genBefore, lenBefore := f.Generation(), f.Len()
			var before []uint32
			for i := 0; i < 8; i++ {
				before = append(before, hiddenPick(rng, o))
			}
			err := f.Apply(bad)
			if !errors.Is(err, briar.ErrInvalidPrefix) {
				t.Fatalf("seed %d round %d: Apply with invalid op at %d returned %v", seed, round, pos, err)
			}
			if f.Generation() != genBefore || f.Len() != lenBefore {
				t.Fatalf("seed %d round %d: failed Apply changed len/gen: len %d->%d gen %d->%d", seed, round, lenBefore, f.Len(), genBefore, f.Generation())
			}
			for _, a := range before {
				gv, gp, gok := f.Lookup(a)
				wv, wp, wok := o.lookup(a)
				if gok != wok || gv != wv || gp != wp {
					t.Fatalf("seed %d round %d: failed Apply changed Lookup(%#x): (%d,%v,%v) want (%d,%v,%v)", seed, round, a, gv, gp, gok, wv, wp, wok)
				}
			}
			hiddenCheck(t, f, o, rng, fmt.Sprintf("seed-%d-round-%d", seed, round))
		}
		// Bits above 32 are rejected by Set and Delete too.
		if err := f.Set(briar.Prefix{Addr: rng.Uint32(), Bits: 40}, 1); !errors.Is(err, briar.ErrInvalidPrefix) {
			t.Fatalf("Set Bits=40 returned %v", err)
		}
		if _, err := f.Delete(briar.Prefix{Addr: rng.Uint32(), Bits: 40}); !errors.Is(err, briar.ErrInvalidPrefix) {
			t.Fatalf("Delete Bits=40 returned %v", err)
		}
		hiddenCheck(t, f, o, rng, fmt.Sprintf("seed-%d-final", seed))
	}
}

// ---------------------------------------------------------------------------
// Randomised differential and churn oracles
// ---------------------------------------------------------------------------

func TestHiddenLookupDifferentialOracle(t *testing.T) {
	for _, seed := range []int64{101, 202, 303, 404, 505, 606} {
		rng := rand.New(rand.NewSource(seed))
		f := briar.NewFIB()
		o := newHiddenOracle()
		for step := 0; step < 220; step++ {
			n := rng.Intn(8)
			ops := make([]briar.Op, 0, n)
			for i := 0; i < n; i++ {
				ops = append(ops, hiddenRandOp(rng, true))
			}
			gotErr := f.Apply(ops)
			wantErr := o.apply(ops)
			if (gotErr == nil) != (wantErr == nil) {
				t.Fatalf("seed %d step %d: Apply error=%v, oracle=%v", seed, step, gotErr, wantErr)
			}
			hiddenCheck(t, f, o, rng, fmt.Sprintf("seed-%d-step-%d", seed, step))
		}
		// Exhaustively compare a fixed address list against the oracle.
		addresses := []uint32{0, 1, ^uint32(0), 0x7fffffff, 0x80000000, 0x0a000001, 0x0a010203}
		for i := 0; i < 40; i++ {
			addresses = append(addresses, rng.Uint32())
		}
		for _, a := range addresses {
			gv, gp, gok := f.Lookup(a)
			wv, wp, wok := o.lookup(a)
			if gok != wok || gv != wv || gp != wp {
				t.Fatalf("seed %d: Lookup(%#08x)=(%d,%v,%v), oracle=(%d,%v,%v)", seed, a, gv, gp, gok, wv, wp, wok)
			}
		}
	}
}

func TestHiddenChurnDifferentialOracle(t *testing.T) {
	for _, seed := range []int64{7001, 7002, 7003} {
		rng := rand.New(rand.NewSource(seed))
		f := briar.NewFIB()
		o := newHiddenOracle()
		// Pool of valid canonical prefixes with a skewed length distribution,
		// inserted first in one batch.
		pool := make([]briar.Prefix, 0, 300)
		seen := make(map[briar.Prefix]bool)
		for len(pool) < 300 {
			bits := uint8(rng.Intn(33))
			p := briar.Prefix{Addr: rng.Uint32() & hiddenMask(bits), Bits: bits}
			if seen[p] {
				continue
			}
			seen[p] = true
			pool = append(pool, p)
		}
		initOps := make([]briar.Op, len(pool))
		for i, p := range pool {
			initOps[i] = briar.Op{Prefix: p, Via: rng.Uint32()}
		}
		if err := f.Apply(initOps); err != nil {
			t.Fatal(err)
		}
		o.apply(initOps)
		hiddenCheck(t, f, o, rng, fmt.Sprintf("churn-%d-init", seed))

		active := make(map[briar.Prefix]uint32, len(pool))
		for _, op := range initOps {
			active[op.Prefix] = op.Via
		}
		for step := 0; step < 600; step++ {
			p := pool[rng.Intn(len(pool))]
			via := rng.Uint32()
			if _, ok := active[p]; ok && rng.Intn(100) < 40 {
				removed, err := f.Delete(briar.Prefix{Addr: p.Addr | rng.Uint32()&^hiddenMask(p.Bits), Bits: p.Bits})
				delete(active, p)
				o.apply([]briar.Op{{Prefix: p, Delete: true}})
				if err != nil || !removed {
					t.Fatalf("seed %d step %d: Delete(%v)=%v,%v, want true,nil", seed, step, p, removed, err)
				}
			} else {
				// Sometimes use Set with host bits set, sometimes use a
				// multi-op transaction that also touches another prefix.
				if rng.Intn(2) == 0 {
					pp := briar.Prefix{Addr: p.Addr | rng.Uint32()&^hiddenMask(p.Bits), Bits: p.Bits}
					if err := f.Set(pp, via); err != nil {
						t.Fatalf("seed %d step %d: Set: %v", seed, step, err)
					}
					o.apply([]briar.Op{{Prefix: pp, Via: via}})
					active[p] = via
				} else {
					q := pool[rng.Intn(len(pool))]
					ops := []briar.Op{{Prefix: p, Via: via}, {Prefix: q, Via: via ^ 0x55555555}}
					if rng.Intn(4) == 0 {
						ops = append(ops, briar.Op{Prefix: q, Delete: true})
					}
					if err := f.Apply(ops); err != nil {
						t.Fatalf("seed %d step %d: Apply: %v", seed, step, err)
					}
					o.apply(ops)
					active[p] = via
					if ops[len(ops)-1].Delete {
						delete(active, q)
					} else {
						active[q] = via ^ 0x55555555
					}
				}
			}
			if step%7 == 0 {
				hiddenCheck(t, f, o, rng, fmt.Sprintf("churn-%d-step-%d", seed, step))
			}
		}
		// A deterministic sweep over every pool prefix plus boundaries.
		for _, p := range pool {
			for _, a := range []uint32{p.Addr, p.Addr | ^hiddenMask(p.Bits)} {
				gv, gp, gok := f.Lookup(a)
				wv, wp, wok := o.lookup(a)
				if gok != wok || gv != wv || gp != wp {
					t.Fatalf("seed %d final: Lookup(%#08x)=(%d,%v,%v), oracle=(%d,%v,%v)", seed, a, gv, gp, gok, wv, wp, wok)
				}
			}
		}
		hiddenCheck(t, f, o, rng, fmt.Sprintf("churn-%d-final", seed))
	}
}

func TestHiddenAllPrefixLengthsOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(9090))
	f := briar.NewFIB()
	o := newHiddenOracle()
	const anchor = uint32(0xcb007105) // 203.0.113.5
	for bits := uint8(0); bits <= 32; bits++ {
		for rep := 0; rep < 8; rep++ {
			addr := rng.Uint32()
			if rep == 0 {
				addr = anchor
			}
			op := briar.Op{Prefix: briar.Prefix{Addr: addr | (rng.Uint32() &^ hiddenMask(bits)), Bits: bits}, Via: rng.Uint32()}
			if err := f.Apply([]briar.Op{op}); err != nil {
				t.Fatal(err)
			}
			o.apply([]briar.Op{op})
			hiddenCheck(t, f, o, rng, fmt.Sprintf("bits-%d-rep-%d", bits, rep))
		}
	}
	// Deleting half of the chain revives shorter matches.
	for bits := uint8(1); bits <= 32; bits += 2 {
		addr := anchor & hiddenMask(bits)
		removed, err := f.Delete(briar.Prefix{Addr: addr, Bits: bits})
		o.apply([]briar.Op{{Prefix: briar.Prefix{Addr: addr, Bits: bits}, Delete: true}})
		if err != nil {
			t.Fatal(err)
		}
		_ = removed // may be false if a later random route overwrote this exact prefix
		hiddenCheck(t, f, o, rng, fmt.Sprintf("delete-chain-%d", bits))
	}
}

func TestHiddenApplyNoAliasing(t *testing.T) {
	f := briar.NewFIB()
	p := briar.Prefix{Addr: hiddenIP4(10, 1, 0, 0), Bits: 16}
	ops := []briar.Op{{Prefix: p, Via: 5}}
	if err := f.Apply(ops); err != nil {
		t.Fatal(err)
	}
	ops[0].Via = 99
	ops[0].Prefix = briar.Prefix{Addr: hiddenIP4(192, 168, 0, 0), Bits: 16}
	if via, matched, ok := f.Lookup(hiddenIP4(10, 1, 2, 3)); !ok || via != 5 || matched != p {
		t.Fatalf("mutating the ops slice after Apply changed the table: via=%d matched=%v ok=%v", via, matched, ok)
	}
	if f.Len() != 1 {
		t.Fatalf("Len after aliasing probe = %d, want 1", f.Len())
	}

	q := briar.Prefix{Addr: hiddenIP4(172, 16, 0, 0), Bits: 12}
	ops2 := []briar.Op{{Prefix: p, Delete: true}, {Prefix: q, Via: 7}}
	snapshot := append([]briar.Op(nil), ops2...)
	if err := f.Apply(ops2); err != nil {
		t.Fatal(err)
	}
	for i := range ops2 {
		if ops2[i] != snapshot[i] {
			t.Fatalf("Apply modified caller's ops[%d]", i)
		}
	}
	ops2[0].Delete = false
	ops2[0].Via = 123
	ops2[1].Via = 456
	if _, _, ok := f.Lookup(hiddenIP4(10, 1, 2, 3)); ok {
		t.Fatal("deleted route came back after mutating the ops slice")
	}
	if via, matched, ok := f.Lookup(hiddenIP4(172, 16, 0, 1)); !ok || via != 7 || matched != q {
		t.Fatalf("mutating the ops slice changed the new route: via=%d matched=%v ok=%v", via, matched, ok)
	}
	if f.Generation() != 2 {
		t.Fatalf("Generation after two changing calls = %d, want 2", f.Generation())
	}
}

// ---------------------------------------------------------------------------
// Fuzz target: byte stream -> prefix operations and lookups
// ---------------------------------------------------------------------------

func hiddenFuzzRun(t *testing.T, data []byte) {
	t.Helper()
	f := briar.NewFIB()
	o := newHiddenOracle()
	rng := rand.New(rand.NewSource(int64(len(data))*7919 + 17))
	for i := 0; i+6 <= len(data); i += 6 {
		bits := uint8(data[i] % 36) // 33..35 are invalid on purpose
		addr := binary.LittleEndian.Uint32(data[i+1 : i+5])
		via := uint32(binary.LittleEndian.Uint16(data[i+4:i+6])) * 2654435761
		op := briar.Op{
			Prefix: briar.Prefix{Addr: addr | uint32(data[i+5])<<24, Bits: bits},
			Via:    via,
			Delete: data[i]&0x80 != 0,
		}
		gotErr := f.Apply([]briar.Op{op})
		wantErr := o.apply([]briar.Op{op})
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("byte offset %d: Apply error=%v oracle=%v", i, gotErr, wantErr)
		}
		if got, want := f.Len(), len(o.routes); got != want {
			t.Fatalf("byte offset %d: Len=%d want %d", i, got, want)
		}
		if got, want := f.Generation(), o.gen; got != want {
			t.Fatalf("byte offset %d: Generation=%d want %d", i, got, want)
		}
		for k := 0; k < 3; k++ {
			a := hiddenPick(rng, o)
			gv, gp, gok := f.Lookup(a)
			wv, wp, wok := o.lookup(a)
			if gok != wok || gv != wv || gp != wp {
				t.Fatalf("byte offset %d: Lookup(%#08x)=(%d,%v,%v) want (%d,%v,%v)", i, a, gv, gp, gok, wv, wp, wok)
			}
		}
	}
	// Finish with a fixed address sweep.
	for _, a := range []uint32{0, 1, 0xffffffff, 0x7fffffff, 0x80000000} {
		gv, gp, gok := f.Lookup(a)
		wv, wp, wok := o.lookup(a)
		if gok != wok || gv != wv || gp != wp {
			t.Fatalf("final Lookup(%#08x)=(%d,%v,%v) want (%d,%v,%v)", a, gv, gp, gok, wv, wp, wok)
		}
	}
}

func FuzzHiddenApplyLookup(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
	f.Add([]byte{0x08, 0x0a, 0x01, 0x02, 0x03, 0x2a, 0x00, 0x0a, 0x00, 0x00, 0x00, 0x01})
	f.Add([]byte{0x18, 0xc0, 0xa8, 0x01, 0x07, 0x05, 0x18, 0xc0, 0xa8, 0x01, 0x07, 0x09})
	f.Add([]byte{0x80, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x20, 0xff, 0xff, 0xff, 0xff, 0x7f})
	f.Add([]byte{0x21, 0x01, 0x02, 0x03, 0x04, 0x00, 0x20, 0x0a, 0x00, 0x00, 0x00, 0x03})
	f.Fuzz(func(t *testing.T, data []byte) {
		hiddenFuzzRun(t, data)
	})
}

func TestHiddenFuzzSeedCorpus(t *testing.T) {
	seeds := [][]byte{
		{},
		{0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
		{0x08, 0x0a, 0x01, 0x02, 0x03, 0x2a, 0x00, 0x0a, 0x00, 0x00, 0x00, 0x01},
		{0x18, 0xc0, 0xa8, 0x01, 0x07, 0x05, 0x18, 0xc0, 0xa8, 0x01, 0x07, 0x09},
		{0x80, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x20, 0xff, 0xff, 0xff, 0xff, 0x7f},
		{0x21, 0x01, 0x02, 0x03, 0x04, 0x00, 0x20, 0x0a, 0x00, 0x00, 0x00, 0x03},
		{0x99, 0xde, 0xad, 0xbe, 0xef, 0x42, 0x22, 0x10, 0x00, 0x00, 0x01, 0x77,
			0x41, 0x2c, 0x1d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16},
	}
	for i, data := range seeds {
		hiddenFuzzRun(t, data)
		_ = i
	}
}
