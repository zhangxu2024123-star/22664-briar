package briar

import "math/bits"

// radixNode is one node of a path-compressed binary radix trie (a Patricia
// trie) over the 32 bits of an IPv4 address.
//
// Invariants:
//   - the node's depth is the number of leading address bits fixed by the
//     path from the root; addr's top depth bits are that path (host bits of
//     addr are zero for every node except the root);
//   - depths strictly increase from parent to child and a child is stored in
//     child[bit(addr, parent.depth)];
//   - a node exists only if it carries a route (hasRoute) or has two
//     children, so a trie with n routes has fewer than 2n+1 non-root nodes;
//   - all routes below a node match the node's prefix.
//
// A lookup walks at most 33 nodes (32 bits), independent of the table size.
// Insert and delete walk the same root-to-leaf path and splice/split at most
// one node, also in O(32) time.
type radixNode struct {
	addr     uint32
	via      uint32
	child    [2]*radixNode
	depth    uint8
	hasRoute bool
}

// FIB is an IPv4 longest-prefix-match forwarding table.
//
// The zero value is not ready for use; create one with NewFIB. A FIB is not
// safe for concurrent use.
type FIB struct {
	root  *radixNode
	count int
	gen   uint64
}

// NewFIB returns an empty forwarding table with generation 0.
func NewFIB() *FIB {
	return &FIB{root: &radixNode{}}
}

// maskFor returns the network mask for bits leading bits. It must only be
// called with bits <= 32. (Defined in prefix.go.)

func canonicalPrefix(p Prefix) Prefix {
	return Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
}

// bitAt returns the address bit at index depth (0 is the most significant).
// depth must be < 32.
func bitAt(addr uint32, depth uint8) int {
	return int((addr >> (31 - depth)) & 1)
}

// samePrefix reports whether a and b agree on their leading depth bits.
func samePrefix(a, b uint32, depth uint8) bool {
	if depth == 0 {
		return true
	}
	shift := 32 - depth
	return a>>shift == b>>shift
}

// commonBits returns the number of equal leading bits of a and b, capped at
// limit.
func commonBits(a, b uint32, limit int) int {
	x := a ^ b
	if x == 0 {
		return limit
	}
	lz := bits.LeadingZeros32(x)
	if lz > limit {
		return limit
	}
	return lz
}

// insertRoute inserts or replaces the route for p and reports whether the
// table changed. p's host bits are ignored.
func (f *FIB) insertRoute(p Prefix, via uint32) bool {
	p = canonicalPrefix(p)
	n := f.root
	for {
		if n.depth == p.Bits {
			if n.hasRoute {
				if n.via == via {
					return false
				}
				n.via = via
				return true
			}
			n.hasRoute = true
			n.via = via
			f.count++
			return true
		}
		// n.depth < p.Bits: descend toward p's bit at n.depth.
		b := bitAt(p.Addr, n.depth)
		c := n.child[b]
		if c == nil {
			n.child[b] = &radixNode{addr: p.Addr, via: via, depth: p.Bits, hasRoute: true}
			f.count++
			return true
		}
		if c.depth <= p.Bits && samePrefix(c.addr, p.Addr, c.depth) {
			n = c
			continue
		}

		// c and p diverge before c's end (or p is an ancestor of c).
		limit := int(c.depth)
		if int(p.Bits) < limit {
			limit = int(p.Bits)
		}
		common := commonBits(c.addr, p.Addr, limit)
		if common == int(p.Bits) {
			// p is a strict ancestor of c: splice a new route node above c.
			fresh := &radixNode{addr: p.Addr, via: via, depth: p.Bits, hasRoute: true}
			fresh.child[bitAt(c.addr, p.Bits)] = c
			n.child[b] = fresh
			f.count++
			return true
		}

		// Split the edge: a new branching node at the first differing bit.
		branch := &radixNode{addr: p.Addr & maskFor(uint8(common)), depth: uint8(common)}
		branch.child[bitAt(c.addr, uint8(common))] = c
		fresh := &radixNode{addr: p.Addr, via: via, depth: p.Bits, hasRoute: true}
		branch.child[bitAt(p.Addr, uint8(common))] = fresh
		n.child[b] = branch
		f.count++
		return true
	}
}

// deleteRoute removes the route for p and reports whether it was present.
// The emptied node is spliced out and the path is re-compressed while it is
// a non-route node with fewer than two children.
func (f *FIB) deleteRoute(p Prefix) bool {
	p = canonicalPrefix(p)
	var (
		parents [40]*radixNode
		dirs    [40]int
	)
	level := 0
	n := f.root
	for n.depth < p.Bits {
		b := bitAt(p.Addr, n.depth)
		c := n.child[b]
		if c == nil || c.depth > p.Bits || !samePrefix(c.addr, p.Addr, c.depth) {
			return false
		}
		parents[level] = n
		dirs[level] = b
		level++
		n = c
	}
	if n.depth != p.Bits || !n.hasRoute {
		return false
	}
	n.hasRoute = false
	n.via = 0
	f.count--

	// Re-compress the path bottom-up. A non-root node with a route, or with
	// two children, is a necessary stop; anything else can be spliced out.
	for n != f.root && !n.hasRoute {
		if n.child[0] != nil && n.child[1] != nil {
			break
		}
		var child *radixNode
		if n.child[0] != nil {
			child = n.child[0]
		} else {
			child = n.child[1]
		}
		parents[level-1].child[dirs[level-1]] = child
		level--
		n = parents[level]
	}
	return true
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
	if f.insertRoute(p, via) {
		f.gen++
	}
	return nil
}

// Delete removes the route for the canonical form of p. It reports whether a
// route was present. A Bits value above 32 returns ErrInvalidPrefix and
// changes nothing. A successful removal advances the generation by exactly
// one; deleting an absent prefix is a no-op that leaves the generation alone.
func (f *FIB) Delete(p Prefix) (bool, error) {
	if p.Bits > 32 {
		return false, ErrInvalidPrefix
	}
	if f.deleteRoute(p) {
		f.gen++
		return true, nil
	}
	return false, nil
}

type netState struct {
	via uint32
	ok  bool
}

// exactRoute returns the route stored for exactly p, ignoring longer routes.
func (f *FIB) exactRoute(p Prefix) (uint32, bool) {
	p = canonicalPrefix(p)
	n := f.root
	for n.depth < p.Bits {
		b := bitAt(p.Addr, n.depth)
		c := n.child[b]
		if c == nil || c.depth > p.Bits || !samePrefix(c.addr, p.Addr, c.depth) {
			return 0, false
		}
		n = c
	}
	if n.depth != p.Bits || !n.hasRoute {
		return 0, false
	}
	return n.via, true
}

// BUG (deliberate negative control, not the reference): this variant computes
// the generation increment from the net before/after difference instead of
// from whether any op modified the table while it was being applied. A batch
// that inserts a fresh prefix and then deletes it again therefore leaves the
// generation unchanged, violating the documented contract. Everything else,
// including lookup performance, is the reference implementation.
func (f *FIB) Apply(ops []Op) error {
	for i := range ops {
		if ops[i].Prefix.Bits > 32 {
			return ErrInvalidPrefix
		}
	}
	before := make(map[Prefix]netState, len(ops))
	for i := range ops {
		p := canonicalPrefix(ops[i].Prefix)
		if _, seen := before[p]; !seen {
			v, ok := f.exactRoute(p)
			before[p] = netState{via: v, ok: ok}
		}
	}
	for i := range ops {
		op := &ops[i]
		if op.Delete {
			f.deleteRoute(op.Prefix)
		} else {
			f.insertRoute(op.Prefix, op.Via)
		}
	}
	for p, old := range before {
		v, ok := f.exactRoute(p)
		if ok != old.ok || (ok && v != old.via) {
			f.gen++
			break
		}
	}
	return nil
}

// Lookup returns the longest route whose prefix contains addr.
func (f *FIB) Lookup(addr uint32) (uint32, Prefix, bool) {
	n := f.root
	var (
		bestVia uint32
		best    Prefix
		found   bool
	)
	for n != nil {
		if n.depth != 0 && !samePrefix(n.addr, addr, n.depth) {
			break
		}
		if n.hasRoute {
			bestVia = n.via
			best = Prefix{Addr: n.addr, Bits: n.depth}
			found = true
		}
		if n.depth == 32 {
			break
		}
		n = n.child[bitAt(addr, n.depth)]
	}
	if !found {
		return 0, Prefix{}, false
	}
	return bestVia, best, true
}

// Len returns the number of distinct routes currently stored.
func (f *FIB) Len() int { return f.count }

// Generation returns the table's generation counter.
func (f *FIB) Generation() uint64 { return f.gen }
