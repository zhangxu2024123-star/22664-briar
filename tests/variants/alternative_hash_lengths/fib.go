package briar

import "math/bits"

// FIB is an alternative correct implementation: one hash table per prefix
// length, plus a bit mask of non-empty lengths. A lookup probes the occupied
// lengths from longest to shortest and returns the first hit. This is a
// different data structure from the reference radix trie and is used as an
// independent "another correct, fast solution passes" control.
type FIB struct {
	tables [33]map[uint32]uint32
	used   uint64
	count  int
	gen    uint64
}

// NewFIB returns an empty forwarding table with generation 0.
func NewFIB() *FIB { return &FIB{} }

func (f *FIB) setOne(p Prefix, via uint32) bool {
	p = Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
	l := p.Bits
	t := f.tables[l]
	if t == nil {
		t = make(map[uint32]uint32)
		f.tables[l] = t
	}
	if old, ok := t[p.Addr]; ok {
		if old == via {
			return false
		}
		t[p.Addr] = via
		return true
	}
	t[p.Addr] = via
	f.used |= uint64(1) << l
	f.count++
	return true
}

func (f *FIB) delOne(p Prefix) bool {
	p = Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
	l := p.Bits
	t := f.tables[l]
	if t == nil {
		return false
	}
	if _, ok := t[p.Addr]; !ok {
		return false
	}
	delete(t, p.Addr)
	f.count--
	if len(t) == 0 {
		f.used &^= uint64(1) << l
	}
	return true
}

// Set inserts or replaces the next hop for p.
func (f *FIB) Set(p Prefix, via uint32) error {
	if p.Bits > 32 {
		return ErrInvalidPrefix
	}
	if f.setOne(p, via) {
		f.gen++
	}
	return nil
}

// Delete removes the route for p.
func (f *FIB) Delete(p Prefix) (bool, error) {
	if p.Bits > 32 {
		return false, ErrInvalidPrefix
	}
	if f.delOne(p) {
		f.gen++
		return true, nil
	}
	return false, nil
}

// Apply applies ops in order as one transaction.
func (f *FIB) Apply(ops []Op) error {
	for i := range ops {
		if ops[i].Prefix.Bits > 32 {
			return ErrInvalidPrefix
		}
	}
	changed := false
	for i := range ops {
		op := &ops[i]
		if op.Delete {
			if f.delOne(op.Prefix) {
				changed = true
			}
		} else if f.setOne(op.Prefix, op.Via) {
			changed = true
		}
	}
	if changed {
		f.gen++
	}
	return nil
}

// Lookup returns the longest route whose prefix contains addr.
func (f *FIB) Lookup(addr uint32) (uint32, Prefix, bool) {
	for rem := f.used; rem != 0; {
		l := uint8(63 - bits.LeadingZeros64(rem))
		a := addr & maskFor(l)
		if via, ok := f.tables[l][a]; ok {
			return via, Prefix{Addr: a, Bits: l}, true
		}
		rem &^= uint64(1) << l
	}
	return 0, Prefix{}, false
}

// Len returns the number of distinct routes currently stored.
func (f *FIB) Len() int { return f.count }

// Generation returns the table's generation counter.
func (f *FIB) Generation() uint64 { return f.gen }
