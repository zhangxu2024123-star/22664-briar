// Command briarbench is the public benchmark driver for the briar FIB.
//
// It prints one JSON object per workload with the elapsed nanoseconds, a
// checksum ("digest") of everything the workload observed and, for the lookup
// workload, the bytes allocated while the lookup loop ran. The hidden grader
// uses a different driver with different sizes and seeds; this program only
// exists so a solver can measure locally.
package main

import (
	"flag"
	"fmt"
	"runtime"
	"time"

	"briar"
)

const (
	pubLookupRoutes = 1536
	pubLookupQuery  = 8192

	pubChurnPool     = 1024
	pubChurnInitial  = 512
	pubChurnSteps    = 32
	pubChurnBatch    = 8
	pubChurnPerStep  = 96
	pubChurnQueryTot = pubChurnSteps * pubChurnPerStep
)

type rng struct{ state uint64 }

func (r *rng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) u32() uint32 { return uint32(r.next() >> 32) }

func mix(h, v uint64) uint64 {
	h ^= v
	return h * 1099511628211
}

func mask(bits uint8) uint32 {
	if bits == 0 {
		return 0
	}
	return ^uint32(0) << (32 - bits)
}

func prefixKey(p briar.Prefix) uint64 {
	return uint64(p.Addr)<<8 | uint64(p.Bits)
}

func pickLength(r *rng) uint8 {
	switch v := r.next() % 100; {
	case v < 30:
		return 24
	case v < 48:
		return 28
	case v < 62:
		return 16
	case v < 72:
		return 20
	case v < 80:
		return 22
	case v < 88:
		return 26
	case v < 94:
		return 30
	case v < 97:
		return 32
	case v < 99:
		return 12
	default:
		return 8
	}
}

// genPrefixes generates n distinct canonical prefixes. The first one is the
// default route 0.0.0.0/0. The length mix deliberately spans short and long
// prefixes.
func genPrefixes(r *rng, n int) []briar.Prefix {
	out := make([]briar.Prefix, 0, n)
	seen := make(map[uint64]struct{}, n*2)
	add := func(bits uint8, addr uint32) bool {
		addr &= mask(bits)
		k := uint64(addr)<<8 | uint64(bits)
		if _, ok := seen[k]; ok {
			return false
		}
		seen[k] = struct{}{}
		out = append(out, briar.Prefix{Addr: addr, Bits: bits})
		return true
	}
	add(0, 0)
	for len(out) < n {
		bits := pickLength(r)
		add(bits, r.u32())
	}
	return out
}

func routeVia(i int) uint32 {
	return uint32(i)*2654435761 + 0x1020304
}

func queryDigest(h uint64, f *briar.FIB, a uint32) uint64 {
	via, matched, ok := f.Lookup(a)
	var flags uint64
	if ok {
		flags = 1
	}
	h = mix(h, flags|uint64(matched.Bits)<<1|uint64(matched.Addr)<<8)
	return mix(h, uint64(via))
}

type lookupInput struct {
	ops     []briar.Op
	queries []uint32
}

func makeLookupInput(seed int64) lookupInput {
	r := &rng{state: uint64(seed) ^ 0x7a3d91c5e2b48f61}
	routes := genPrefixes(r, pubLookupRoutes)
	ops := make([]briar.Op, len(routes))
	for i, p := range routes {
		ops[i] = briar.Op{Prefix: p, Via: routeVia(i)}
	}
	qs := make([]uint32, pubLookupQuery)
	for i := range qs {
		qs[i] = r.u32()
	}
	return lookupInput{ops: ops, queries: qs}
}

type workloadResult struct {
	digest        uint64
	queries       uint64
	allocBytes    uint64
	allocMeasures bool
}

func runLookup(in lookupInput) workloadResult {
	f := briar.NewFIB()
	h := uint64(1469598103934665603)
	if err := f.Apply(in.ops); err != nil {
		panic(err)
	}
	h = mix(h, uint64(f.Len()))

	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	for _, a := range in.queries {
		h = queryDigest(h, f, a)
	}
	runtime.ReadMemStats(&m1)

	h = mix(h, f.Generation())
	h = mix(h, uint64(f.Len()))
	return workloadResult{
		digest:        h,
		queries:       uint64(len(in.queries)),
		allocBytes:    m1.TotalAlloc - m0.TotalAlloc,
		allocMeasures: true,
	}
}

type churnStep struct {
	ops     []briar.Op
	queries []uint32
}

type churnInput struct {
	initOps []briar.Op
	steps   []churnStep
	queries uint64
}

func makeChurnInput(seed int64) churnInput {
	r := &rng{state: uint64(seed) ^ 0x2f6b41e9c3d75087}
	pool := genPrefixes(r, pubChurnPool)
	active := make(map[uint64]uint32, len(pool))
	initOps := make([]briar.Op, 0, pubChurnInitial)
	for i := 0; i < pubChurnInitial; i++ {
		p := pool[i]
		via := uint32(r.next())
		active[prefixKey(p)] = via
		initOps = append(initOps, briar.Op{Prefix: p, Via: via})
	}
	steps := make([]churnStep, 0, pubChurnSteps)
	var totalQueries uint64
	for s := 0; s < pubChurnSteps; s++ {
		ops := make([]briar.Op, 0, pubChurnBatch)
		for j := 0; j < pubChurnBatch; j++ {
			p := pool[int(r.next()%uint64(len(pool)))]
			k := prefixKey(p)
			if _, present := active[k]; present && r.next()%100 < 35 {
				delete(active, k)
				ops = append(ops, briar.Op{Prefix: p, Delete: true})
			} else {
				via := uint32(r.next())
				active[k] = via
				ops = append(ops, briar.Op{Prefix: p, Via: via})
			}
		}
		qs := make([]uint32, pubChurnPerStep)
		for j := range qs {
			qs[j] = r.u32()
		}
		totalQueries += uint64(len(qs))
		steps = append(steps, churnStep{ops: ops, queries: qs})
	}
	return churnInput{initOps: initOps, steps: steps, queries: totalQueries}
}

func runChurn(in churnInput) workloadResult {
	f := briar.NewFIB()
	h := uint64(1469598103934665603)
	if err := f.Apply(in.initOps); err != nil {
		panic(err)
	}
	h = mix(h, uint64(f.Len()))
	h = mix(h, f.Generation())
	for _, st := range in.steps {
		if err := f.Apply(st.ops); err != nil {
			panic(err)
		}
		h = mix(h, uint64(f.Len()))
		h = mix(h, f.Generation())
		for _, a := range st.queries {
			h = queryDigest(h, f, a)
		}
	}
	h = mix(h, uint64(f.Len()))
	h = mix(h, f.Generation())
	return workloadResult{digest: h, queries: in.queries}
}

func main() {
	workload := flag.String("workload", "all", "lookup, churn, or all")
	seed := flag.Int64("seed", 2026122801, "workload seed")
	reps := flag.Int("reps", 1, "repeat each workload and report the average time")
	flag.Parse()
	if *reps < 1 {
		*reps = 1
	}
	runtime.GOMAXPROCS(1)

	run := func(name string, fn func() workloadResult) {
		var totalNs int64
		var totalQueries uint64
		var totalAlloc uint64
		var digest uint64
		for k := 0; k < *reps; k++ {
			start := time.Now()
			res := fn()
			elapsed := time.Since(start).Nanoseconds()
			if k == 0 {
				digest = res.digest
			} else if res.digest != digest {
				panic("non-deterministic workload digest")
			}
			totalNs += elapsed
			totalQueries += res.queries
			totalAlloc += res.allocBytes
		}
		ns := totalNs / int64(*reps)
		fmt.Printf("{\"workload\":%q,\"ns\":%d,\"digest\":\"%016x\",\"seed\":%d,\"reps\":%d,\"queries\":%d,\"lookup_alloc_bytes\":%d}\n",
			name, ns, digest, *seed, *reps, totalQueries, totalAlloc)
	}

	lookupIn := makeLookupInput(*seed)
	churnIn := makeChurnInput(*seed)
	switch *workload {
	case "lookup":
		run("lookup", func() workloadResult { return runLookup(lookupIn) })
	case "churn":
		run("churn", func() workloadResult { return runChurn(churnIn) })
	case "all":
		run("lookup", func() workloadResult { return runLookup(lookupIn) })
		run("churn", func() workloadResult { return runChurn(churnIn) })
	default:
		fmt.Println("unknown workload")
	}
}
