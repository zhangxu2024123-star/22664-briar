package briar

// fibEntry is one active route. The starter keeps routes in a flat slice and
// looks for the longest match by scanning the whole slice on every Lookup.
type fibEntry struct {
	prefix Prefix // canonical: host bits are zero
	via    uint32
}

// FIB is an IPv4 longest-prefix-match forwarding table.
//
// The zero value is not ready for use; create one with NewFIB. A FIB is not
// safe for concurrent use.
type FIB struct {
	entries []fibEntry
	index   map[Prefix]int
	count   int
	gen     uint64
}

// NewFIB returns an empty forwarding table with generation 0.
func NewFIB() *FIB {
	return &FIB{index: make(map[Prefix]int)}
}

func canonicalPrefix(p Prefix) Prefix {
	return Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
}

// Set inserts or replaces the next hop for p. Host bits in p.Addr are ignored
// and the stored prefix is canonical. A Bits value above 32 returns
// ErrInvalidPrefix and changes nothing.
//
// Generation semantics: the generation advances by exactly one when this call
// inserts a route that was absent or replaces a next hop with a different
// value. Re-setting an existing route to the same next hop is a no-op and
// leaves the generation unchanged. Set(p, via) is equivalent to Apply with
// the single upsert Op{Prefix: p, Via: via}.
func (f *FIB) Set(p Prefix, via uint32) error {
	if p.Bits > 32 {
		return ErrInvalidPrefix
	}
	p = canonicalPrefix(p)
	if i, ok := f.index[p]; ok {
		if f.entries[i].via != via {
			f.entries[i].via = via
			f.gen++
		}
		return nil
	}
	f.index[p] = len(f.entries)
	f.entries = append(f.entries, fibEntry{prefix: p, via: via})
	f.count++
	f.gen++
	return nil
}

// Delete removes the route for the canonical form of p. It reports whether a
// route was present. A Bits value above 32 returns ErrInvalidPrefix and
// changes nothing. A successful removal advances the generation by exactly
// one; deleting an absent prefix is a no-op that leaves the generation alone.
// Delete(p) is equivalent to Apply with the single delete Op{Prefix: p,
// Delete: true}.
func (f *FIB) Delete(p Prefix) (bool, error) {
	if p.Bits > 32 {
		return false, ErrInvalidPrefix
	}
	p = canonicalPrefix(p)
	i, ok := f.index[p]
	if !ok {
		return false, nil
	}
	last := len(f.entries) - 1
	if i != last {
		f.entries[i] = f.entries[last]
		f.index[f.entries[i].prefix] = i
	}
	f.entries = f.entries[:last]
	delete(f.index, p)
	f.count--
	f.gen++
	return true, nil
}

// Apply applies ops in order as one transaction.
//
// Every op is validated before anything changes: if any op has Prefix.Bits
// above 32 the call returns ErrInvalidPrefix and the table (including its
// generation) is left exactly as it was. Otherwise each op is applied in
// sequence: Delete removes the route for the canonical prefix if present;
// otherwise the op inserts the prefix or replaces its next hop. Later ops win
// over earlier ops for the same prefix.
//
// The generation advances by exactly one for the whole batch if at least one
// op changed the table at the moment it was applied, and by zero otherwise.
// The increment is not derived from the net before/after difference: a batch
// that inserts a fresh prefix and then deletes it again does change the table
// during the transaction, so it advances the generation by one even though the
// final route set equals the initial one. An empty (or nil) batch is a
// successful no-op. Apply never aliases the caller's ops slice: mutating ops
// after the call has no effect on the table.
func (f *FIB) Apply(ops []Op) error {
	for i := range ops {
		if ops[i].Prefix.Bits > 32 {
			return ErrInvalidPrefix
		}
	}
	changed := false
	for i := range ops {
		op := &ops[i]
		p := canonicalPrefix(op.Prefix)
		if op.Delete {
			if idx, ok := f.index[p]; ok {
				last := len(f.entries) - 1
				if idx != last {
					f.entries[idx] = f.entries[last]
					f.index[f.entries[idx].prefix] = idx
				}
				f.entries = f.entries[:last]
				delete(f.index, p)
				f.count--
				changed = true
			}
			continue
		}
		if idx, ok := f.index[p]; ok {
			if f.entries[idx].via != op.Via {
				f.entries[idx].via = op.Via
				changed = true
			}
			continue
		}
		f.index[p] = len(f.entries)
		f.entries = append(f.entries, fibEntry{prefix: p, via: op.Via})
		f.count++
		changed = true
	}
	if changed {
		f.gen++
	}
	return nil
}

// Lookup returns the longest route whose prefix contains addr.
//
// It returns the route's next hop, its canonical prefix (host bits zero), and
// whether any route matched. If no route contains addr it returns
// (0, Prefix{}, false). A prefix of length 0 matches every address. Routes of
// equal length are mutually exclusive for a given address, so the result is
// deterministic and independent of insertion order.
func (f *FIB) Lookup(addr uint32) (uint32, Prefix, bool) {
	bestBits := int16(-1)
	var (
		via     uint32
		matched Prefix
	)
	for i := range f.entries {
		e := &f.entries[i]
		if int16(e.prefix.Bits) > bestBits && e.prefix.Contains(addr) {
			bestBits = int16(e.prefix.Bits)
			via = e.via
			matched = e.prefix
		}
	}
	if bestBits < 0 {
		return 0, Prefix{}, false
	}
	return via, matched, true
}

// Len returns the number of distinct routes currently stored.
func (f *FIB) Len() int { return f.count }

// Generation returns the table's generation counter. It starts at 0. See Set,
// Delete and Apply for the exact rules that advance it.
func (f *FIB) Generation() uint64 { return f.gen }
