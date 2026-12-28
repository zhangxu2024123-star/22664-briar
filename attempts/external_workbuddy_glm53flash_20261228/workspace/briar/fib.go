package briar

import "math/bits"

// The FIB is backed by a path-compressed binary radix trie (a Patricia trie)
// stored in a flat slice of nodes. Each node represents the canonical prefix
// formed by the path bits from the root plus its own compressed skip segment;
// the node stores that full prefix (pfx) and its length (plen).
//
// Invariants:
//   - node 0 is the root: plen == 0, its prefix matches every address;
//   - along any root-to-node path the node lengths strictly increase, so a
//     lookup walks at most 33 nodes;
//   - a node with route set stores the route whose canonical prefix is exactly
//     (pfx, plen);
//   - child[0]/child[1] are indexes into the node slice, or -1 when absent.
//
// Because of path compression the traversal only visits nodes whose prefixes
// are actual prefixes of the queried address, so a lookup touches far fewer
// nodes than the address has bits. Lookup allocates nothing.
//
// Nodes are never unlinked when routes are deleted (the route flag is simply
// cleared), which keeps deletion O(depth) and avoids re-balancing; emptied
// leaves remain in place as transparent pass-through nodes. The node count is
// bounded by roughly twice the number of distinct prefixes ever inserted.
// The node slice holds no pointers, so it is cheap for the GC.

type fibNode struct {
	child [2]int32 // child index by address bit, -1 if absent
	pfx   uint32   // full canonical prefix (path bits + skip segment)
	plen  uint8    // length of pfx in bits, 0..32
	route bool     // true if a route is stored at this node
	via   uint32   // next hop of the stored route
}

// FIB is an IPv4 longest-prefix-match forwarding table.
//
// The zero value is not ready for use; create one with NewFIB. A FIB is not
// safe for concurrent use.
type FIB struct {
	nodes []fibNode
	count int
	gen   uint64
}

// NewFIB returns an empty forwarding table with generation 0.
func NewFIB() *FIB {
	f := &FIB{nodes: make([]fibNode, 1, 64)}
	f.nodes[0] = fibNode{child: [2]int32{-1, -1}}
	return f
}

func canonicalPrefix(p Prefix) Prefix {
	return Prefix{Addr: p.Addr & maskFor(p.Bits), Bits: p.Bits}
}

// newNode appends a node and returns its index. It may reallocate the node
// slice, so callers must not hold *fibNode pointers across the call.
func (f *FIB) newNode(pfx uint32, plen uint8, route bool, via uint32, c0, c1 int32) int32 {
	f.nodes = append(f.nodes, fibNode{child: [2]int32{c0, c1}, pfx: pfx, plen: plen, route: route, via: via})
	return int32(len(f.nodes) - 1)
}

// bitAt returns bit i (counted from the most significant bit) of addr.
func bitAt(addr uint32, i int) uint32 {
	return (addr >> (31 - i)) & 1
}

// prefixTop returns the top l bits of addr (0 for l == 0).
func prefixTop(addr uint32, l uint8) uint32 {
	if l == 0 {
		return 0
	}
	return addr >> (32 - l)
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
	if f.insertRoute(p.Addr, p.Bits, via) {
		f.gen++
	}
	return nil
}

// insertRoute upserts the route (pfx canonical, plen 0..32, via). It reports
// whether the table changed: a fresh insertion or a different next hop.
func (f *FIB) insertRoute(pfx uint32, plen uint8, via uint32) bool {
	parent := int32(-1)
	slot := uint32(0) // child slot of the current node under its parent
	idx := int32(0)
	for {
		n := &f.nodes[idx]
		l := n.plen
		if l > 0 && prefixTop(pfx, l) != prefixTop(n.pfx, l) {
			// The new prefix diverges from this node's skip segment. Split
			// the edge: create an intermediate node m for the common prefix
			// and hang both the old subtree and the new route below it.
			c := bits.LeadingZeros32(pfx ^ n.pfx)
			if c > int(plen) {
				c = int(plen)
			}
			// Here the parent's length < c < l and c <= plen hold.
			var m int32
			if c == int(plen) {
				// pfx is a proper prefix of the old node's prefix: the new
				// route node sits directly above the old subtree.
				b := bitAt(n.pfx, c)
				m = f.newNode(pfx, plen, true, via, -1, -1)
				f.nodes[m].child[b] = idx
				f.count++
			} else {
				bOld := bitAt(n.pfx, c)
				bNew := bitAt(pfx, c)
				leaf := f.newNode(pfx, plen, true, via, -1, -1)
				m = f.newNode(pfx&maskFor(uint8(c)), uint8(c), false, 0, -1, -1)
				f.nodes[m].child[bOld] = idx
				f.nodes[m].child[bNew] = leaf
				f.count++
			}
			if parent >= 0 {
				f.nodes[parent].child[slot] = m
			}
			return true
		}
		if l == plen {
			changed := false
			if !n.route {
				changed = true
				f.count++
			} else if n.via != via {
				changed = true
			}
			n.route = true
			n.via = via
			return changed
		}
		if l > plen {
			// Matched but the existing node is deeper than the new route:
			// the new prefix is a proper prefix of this subtree. Insert an
			// intermediate route node directly above it.
			b := bitAt(n.pfx, int(plen))
			m := f.newNode(pfx, plen, true, via, -1, -1)
			f.nodes[m].child[b] = idx
			if parent >= 0 {
				f.nodes[parent].child[slot] = m
			}
			f.count++
			return true
		}
		// l < plen: descend one edge towards the new prefix.
		b := bitAt(pfx, int(l))
		c := n.child[b]
		if c < 0 {
			leaf := f.newNode(pfx, plen, true, via, -1, -1)
			f.nodes[idx].child[b] = leaf
			f.count++
			return true
		}
		parent = idx
		slot = b
		idx = c
	}
}

// removeRoute deletes the route (pfx canonical, plen). It reports whether a
// route was present and removed. The node stays in the trie, transparent.
func (f *FIB) removeRoute(pfx uint32, plen uint8) bool {
	idx := int32(0)
	for {
		n := &f.nodes[idx]
		l := n.plen
		if l > 0 && prefixTop(pfx, l) != prefixTop(n.pfx, l) {
			return false
		}
		if l > plen {
			return false // no node with exactly this prefix length on the path
		}
		if l == plen {
			if !n.route {
				return false
			}
			n.route = false
			f.count--
			return true
		}
		c := n.child[bitAt(pfx, int(l))]
		if c < 0 {
			return false
		}
		idx = c
	}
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
	if f.removeRoute(p.Addr, p.Bits) {
		f.gen++
		return true, nil
	}
	return false, nil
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
			if f.removeRoute(p.Addr, p.Bits) {
				changed = true
			}
			continue
		}
		if f.insertRoute(p.Addr, p.Bits, op.Via) {
			changed = true
		}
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
//
// The walk descends from the root following address bits; path compression
// means only nodes whose prefix matches the top bits of addr are visited. The
// last matching route node on the path is the longest-prefix match.
func (f *FIB) Lookup(addr uint32) (uint32, Prefix, bool) {
	nodes := f.nodes
	idx := int32(0)
	best := int32(-1)
	for {
		n := &nodes[idx]
		l := n.plen
		if l > 0 && prefixTop(addr, l) != prefixTop(n.pfx, l) {
			break
		}
		if n.route {
			best = idx
		}
		if l == 32 {
			break
		}
		c := n.child[bitAt(addr, int(l))]
		if c < 0 {
			break
		}
		idx = c
	}
	if best < 0 {
		return 0, Prefix{}, false
	}
	n := &nodes[best]
	return n.via, Prefix{Addr: n.pfx, Bits: n.plen}, true
}

// Len returns the number of distinct routes currently stored.
func (f *FIB) Len() int { return f.count }

// Generation returns the table's generation counter. It starts at 0. See Set,
// Delete and Apply for the exact rules that advance it.
func (f *FIB) Generation() uint64 { return f.gen }
