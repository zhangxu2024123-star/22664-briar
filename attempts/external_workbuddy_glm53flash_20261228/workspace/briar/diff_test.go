package briar

import (
	"fmt"
	"math/rand"
	"testing"
)

type model struct {
	m   map[uint64]uint32 // key: addr<<8|bits -> via
	gen uint64
}

func mkey(p Prefix) uint64 { return uint64(p.Addr)<<8 | uint64(p.Bits) }

func newModel() *model { return &model{m: make(map[uint64]uint32)} }

func (md *model) lookup(addr uint32) (uint32, Prefix, bool) {
	best := -1
	var bp Prefix
	var bv uint32
	for k, v := range md.m {
		p := Prefix{Addr: uint32(k >> 8), Bits: uint8(k & 0xff)}
		if p.Contains(addr) && int(p.Bits) > best {
			best = int(p.Bits)
			bp = p
			bv = v
		}
	}
	if best < 0 {
		return 0, Prefix{}, false
	}
	return bv, bp, true
}

func TestDifferentialRandom(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for iter := 0; iter < 300; iter++ {
		f := NewFIB()
		md := newModel()
		var hist []string
		fail := func(format string, args ...any) {
			t.Fatalf("iter %d\nhistory:\n%s\n"+format,
				append([]any{iter, fmt.Sprint(hist)}, args...)...)
		}
		for step := 0; step < 400; step++ {
			switch r.Intn(3) {
			case 0:
				p := Prefix{Addr: r.Uint32(), Bits: uint8(r.Intn(35))}
				via := r.Uint32()
				hist = append(hist, fmt.Sprintf("Set(%#x/%d, %d)", p.Addr, p.Bits, via))
				if p.Bits > 32 {
					if err := f.Set(p, via); err == nil {
						fail("step %d: Set(%v) expected error", step, p)
					}
				} else {
					cp := canonicalPrefix(p)
					_, existed := md.m[mkey(cp)]
					oldVia := md.m[mkey(cp)]
					md.m[mkey(cp)] = via
					if err := f.Set(p, via); err != nil {
						fail("step %d: Set(%v): %v", step, p, err)
					}
					if !existed || oldVia != via {
						md.gen++
					}
				}
			case 1:
				p := Prefix{Addr: r.Uint32(), Bits: uint8(r.Intn(35))}
				hist = append(hist, fmt.Sprintf("Delete(%#x/%d)", p.Addr, p.Bits))
				if p.Bits > 32 {
					if _, err := f.Delete(p); err == nil {
						fail("step %d: Delete(%v) expected error", step, p)
					}
				} else {
					cp := canonicalPrefix(p)
					_, existed := md.m[mkey(cp)]
					delete(md.m, mkey(cp))
					removed, err := f.Delete(p)
					if err != nil {
						fail("step %d: Delete(%v): %v", step, p, err)
					}
					if removed != existed {
						fail("step %d: Delete(%v) removed=%v want %v", step, p, removed, existed)
					}
					if existed {
						md.gen++
					}
				}
			case 2:
				n := r.Intn(6)
				ops := make([]Op, n)
				valid := true
				var descs string
				for i := 0; i < n; i++ {
					p := Prefix{Addr: r.Uint32(), Bits: uint8(r.Intn(35))}
					op := Op{Prefix: p, Via: r.Uint32(), Delete: r.Intn(2) == 0}
					ops[i] = op
					descs += fmt.Sprintf(" {%#x/%d via=%d del=%v}", p.Addr, p.Bits, op.Via, op.Delete)
					if p.Bits > 32 {
						valid = false
					}
				}
				hist = append(hist, "Apply(["+descs+"])")
				err := f.Apply(ops)
				if !valid {
					if err == nil {
						fail("step %d: Apply expected error", step)
					}
				} else {
					if err != nil {
						fail("step %d: Apply: %v", step, err)
					}
					changed := false
					for _, op := range ops {
						cp := canonicalPrefix(op.Prefix)
						if op.Delete {
							if _, ok := md.m[mkey(cp)]; ok {
								delete(md.m, mkey(cp))
								changed = true
							}
						} else {
							if old, ok := md.m[mkey(cp)]; !ok || old != op.Via {
								changed = true
							}
							md.m[mkey(cp)] = op.Via
						}
					}
					if changed {
						md.gen++
					}
				}
			}
			if f.Len() != len(md.m) {
				fail("step %d: Len=%d want %d", step, f.Len(), len(md.m))
			}
			if f.Generation() != md.gen {
				fail("step %d: Gen=%d want %d", step, f.Generation(), md.gen)
			}
			for q := 0; q < 8; q++ {
				a := r.Uint32()
				v1, p1, ok1 := f.Lookup(a)
				v2, p2, ok2 := md.lookup(a)
				if ok1 != ok2 || v1 != v2 || p1 != p2 {
					fail("step %d: Lookup(%#x) = (%d,%v,%v) want (%d,%v,%v)", step, a, v1, p1, ok1, v2, p2, ok2)
				}
			}
			for k := range md.m {
				a := uint32(k >> 8)
				v1, p1, ok1 := f.Lookup(a)
				v2, p2, ok2 := md.lookup(a)
				if ok1 != ok2 || v1 != v2 || p1 != p2 {
					fail("step %d: Lookup(route %#x) = (%d,%v,%v) want (%d,%v,%v)", step, a, v1, p1, ok1, v2, p2, ok2)
				}
			}
		}
	}
}
