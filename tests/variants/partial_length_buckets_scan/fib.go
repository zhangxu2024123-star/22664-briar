package briar

// FIB is a *partially* optimised but still correct control: routes are kept
// in 33 buckets by prefix length (so the general prefix length never has to
// be examined inside the inner loop) and Lookup probes buckets from longest
// to shortest. It still scans every route in every bucket up to the first
// match, so its work remains O(number of routes) per lookup. The verifier is
// expected to accept its correctness and digest but reject it on the
// performance gates.
type bucketEntry struct {
	addr uint32 // canonical network address
	via  uint32
}

type FIB struct {
	buckets [33][]bucketEntry
	index   map[Prefix]int
	count   int
	gen     uint64
}

// NewFIB returns an empty forwarding table with generation 0.
func NewFIB() *FIB {
	return &FIB{index: make(map[Prefix]int)}
}

func (f *FIB) setOne(p Prefix, via uint32) bool {
	p = Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
	if i, ok := f.index[p]; ok {
		if f.buckets[p.Bits][i].via == via {
			return false
		}
		f.buckets[p.Bits][i].via = via
		return true
	}
	f.index[p] = len(f.buckets[p.Bits])
	f.buckets[p.Bits] = append(f.buckets[p.Bits], bucketEntry{addr: p.Addr, via: via})
	f.count++
	return true
}

func (f *FIB) delOne(p Prefix) bool {
	p = Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
	i, ok := f.index[p]
	if !ok {
		return false
	}
	b := f.buckets[p.Bits]
	last := len(b) - 1
	if i != last {
		b[i] = b[last]
		f.index[Prefix{Addr: b[i].addr, Bits: p.Bits}] = i
	}
	b = b[:last]
	f.buckets[p.Bits] = b
	delete(f.index, p)
	f.count--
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
	for l := 32; l >= 0; l-- {
		b := f.buckets[l]
		if len(b) == 0 {
			continue
		}
		a := addr & maskFor(uint8(l))
		for i := range b {
			if b[i].addr == a {
				return b[i].via, Prefix{Addr: a, Bits: uint8(l)}, true
			}
		}
	}
	return 0, Prefix{}, false
}

// Len returns the number of distinct routes currently stored.
func (f *FIB) Len() int { return f.count }

// Generation returns the table's generation counter.
func (f *FIB) Generation() uint64 { return f.gen }
