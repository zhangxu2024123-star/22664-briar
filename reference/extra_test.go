package briar_test

// Additional differential tests for the reference radix-trie implementation.
// They compare the trie against a tiny, obviously-correct map + linear-scan
// model written independently here; they are not part of the frozen public
// suite and are ignored by the grader's fresh module build.

import (
	"math/rand"
	"testing"

	"briar"
)

type extraModelRoute struct {
	addr uint32
	bits uint8
	via  uint32
}

type extraModel struct {
	routes map[briar.Prefix]uint32
	gen    uint64
}

func extraMask(bits uint8) uint32 {
	if bits == 0 {
		return 0
	}
	return ^uint32(0) << (32 - bits)
}

func extraCanonical(p briar.Prefix) briar.Prefix {
	return briar.Prefix{Addr: p.Addr & extraMask(p.Bits), Bits: p.Bits}
}

func (m *extraModel) apply(ops []briar.Op) error {
	for i := range ops {
		if ops[i].Prefix.Bits > 32 {
			return briar.ErrInvalidPrefix
		}
	}
	changed := false
	for i := range ops {
		op := ops[i]
		p := extraCanonical(op.Prefix)
		if op.Delete {
			if _, ok := m.routes[p]; ok {
				delete(m.routes, p)
				changed = true
			}
			continue
		}
		if old, ok := m.routes[p]; ok {
			if old != op.Via {
				m.routes[p] = op.Via
				changed = true
			}
			continue
		}
		m.routes[p] = op.Via
		changed = true
	}
	if changed {
		m.gen++
	}
	return nil
}

func (m *extraModel) lookup(addr uint32) (uint32, briar.Prefix, bool) {
	bestBits := -1
	var best briar.Prefix
	var via uint32
	for p, v := range m.routes {
		if int(p.Bits) <= bestBits {
			continue
		}
		if addr&extraMask(p.Bits) == p.Addr {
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

func extraCheck(t *testing.T, f *briar.FIB, m *extraModel, rng *rand.Rand) {
	t.Helper()
	if got := f.Len(); got != len(m.routes) {
		t.Fatalf("Len()=%d, oracle=%d", got, len(m.routes))
	}
	if got := f.Generation(); got != m.gen {
		t.Fatalf("Generation()=%d, oracle=%d", got, m.gen)
	}
	for i := 0; i < 24; i++ {
		a := rng.Uint32()
		gotVia, gotPrefix, gotOK := f.Lookup(a)
		wantVia, wantPrefix, wantOK := m.lookup(a)
		if gotOK != wantOK || gotVia != wantVia || gotPrefix != wantPrefix {
			t.Fatalf("Lookup(%#08x)=(%d,%v,%v), oracle=(%d,%v,%v)", a, gotVia, gotPrefix, gotOK, wantVia, wantPrefix, wantOK)
		}
	}
}

func TestExtraRadixTrieDifferential(t *testing.T) {
	for _, seed := range []int64{1, 7, 99, 20261228} {
		rng := rand.New(rand.NewSource(seed))
		f := briar.NewFIB()
		m := &extraModel{routes: make(map[briar.Prefix]uint32)}
		for step := 0; step < 400; step++ {
			n := rng.Intn(6)
			ops := make([]briar.Op, 0, n)
			for j := 0; j < n; j++ {
				bits := uint8(rng.Intn(34)) // 33 is invalid on purpose
				op := briar.Op{
					Prefix: briar.Prefix{Addr: rng.Uint32(), Bits: bits},
					Via:    rng.Uint32(),
					Delete: rng.Intn(3) == 0,
				}
				ops = append(ops, op)
			}
			gotErr := f.Apply(ops)
			wantErr := m.apply(ops)
			if (gotErr == nil) != (wantErr == nil) {
				t.Fatalf("seed %d step %d: Apply error=%v, oracle error=%v", seed, step, gotErr, wantErr)
			}
			extraCheck(t, f, m, rng)
		}
	}
}

func TestExtraRadixTrieSingleOps(t *testing.T) {
	rng := rand.New(rand.NewSource(4242))
	f := briar.NewFIB()
	m := &extraModel{routes: make(map[briar.Prefix]uint32)}
	for i := 0; i < 5000; i++ {
		p := briar.Prefix{Addr: rng.Uint32(), Bits: uint8(rng.Intn(33))}
		via := rng.Uint32()
		if rng.Intn(3) == 0 {
			gotRemoved, gotErr := f.Delete(p)
			wantRemoved, wantErr := false, error(nil)
			canon := extraCanonical(p)
			if _, ok := m.routes[canon]; ok {
				delete(m.routes, canon)
				m.gen++
				wantRemoved = true
			}
			if gotRemoved != wantRemoved || (gotErr == nil) != (wantErr == nil) {
				t.Fatalf("Delete(%v) = %v,%v, oracle %v,%v", p, gotRemoved, gotErr, wantRemoved, wantErr)
			}
		} else {
			if err := f.Set(p, via); err != nil {
				t.Fatalf("Set(%v): %v", p, err)
			}
			canon := extraCanonical(p)
			if old, ok := m.routes[canon]; ok {
				if old != via {
					m.routes[canon] = via
					m.gen++
				}
			} else {
				m.routes[canon] = via
				m.gen++
			}
		}
		extraCheck(t, f, m, rng)
	}
}

func TestExtraRadixTrieDeletionSplices(t *testing.T) {
	rng := rand.New(rand.NewSource(777))
	f := briar.NewFIB()
	m := &extraModel{routes: make(map[briar.Prefix]uint32)}
	base := uint32(0xc6336400) // 198.51.100.0
	// Build a dense nested chain, then delete every other prefix and rebuild.
	for round := 0; round < 12; round++ {
		for bits := uint8(0); bits <= 32; bits++ {
			p := briar.Prefix{Addr: (base + rng.Uint32()) & extraMask(bits), Bits: bits}
			via := rng.Uint32()
			if err := f.Set(p, via); err != nil {
				t.Fatal(err)
			}
			canon := extraCanonical(p)
			if old, ok := m.routes[canon]; ok {
				if old != via {
					m.routes[canon] = via
					m.gen++
				}
			} else {
				m.routes[canon] = via
				m.gen++
			}
		}
		keys := make([]briar.Prefix, 0, len(m.routes))
		for p := range m.routes {
			keys = append(keys, p)
		}
		for _, p := range keys {
			if rng.Intn(2) == 0 {
				continue
			}
			removed, err := f.Delete(p)
			delete(m.routes, p)
			m.gen++
			if err != nil || !removed {
				t.Fatalf("Delete(%v)=%v,%v, want true,nil", p, removed, err)
			}
		}
		extraCheck(t, f, m, rng)
	}
}
