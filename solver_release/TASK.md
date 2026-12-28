# Briar — make an atomic IPv4 longest-prefix forwarding table fast without changing its contract

**Domain:** network protocol stack (userspace forwarding information base) · **Type:** performance optimization · **Difficulty:** expert  
**Language/toolchain:** Go 1.24, standard library only

## Scenario

`briar` is a small userspace IPv4 forwarding information base (FIB). A router control plane
uses it to program routes; the packet path calls `Lookup` for every packet. The package has
three parts:

* **prefix value type** — `Prefix`, `Op`, `ErrInvalidPrefix`, `ParsePrefix`, `Prefix.String`,
  `Prefix.Valid`, `Prefix.Contains` (`prefix.go`);
* **transactional route table** — `NewFIB`, `FIB.Set`, `FIB.Delete`, `FIB.Apply`, `FIB.Len`,
  `FIB.Generation` (`fib.go`);
* **longest-prefix-match query** — `FIB.Lookup(addr) (via uint32, matched Prefix, ok bool)`.

The starter in `starter/` is functionally correct and its public tests pass. It is deliberately
straightforward: `Lookup` walks the flat route slice and calls `Contains` on every entry, so one
query costs O(number of routes) with a shift/mask compare per route. The starter's `Apply`,
`Set` and `Delete` maintain a map for exact-prefix identity and a swap-removed slice for the hot
loop, which is cheap to update but expensive to query.

Your job is to replace the naive query path (and whatever bookkeeping it needs) with efficient
algorithms and data structures while preserving **all** observable behaviour. The hidden grader
uses workloads large enough that the starter is dominated by repeated whole-table scans, plus
randomised mutation streams that check the exact transaction and generation semantics. A trie
that is fast but gets `/0`, host-bit canonicalisation, deletion/fallback or the generation rule
wrong scores zero.

## Workspace (clean starter)

```
go.mod                      module/version — frozen, do not change
prefix.go                   Prefix, Op, ErrInvalidPrefix, parsing/formatting helpers
fib.go                      FIB implementation (edit)
briar_test.go               public smoke tests — frozen, do not change
cmd/briarbench/main.go      public benchmark driver — frozen, do not change
README_FOR_SOLVER.md        how to work locally
```

You may edit, replace, split or add implementation `.go` files in the module root. Additional
helper subpackages under the module root are allowed (no external modules). The grader compiles
every non-test `.go` file **outside `cmd/`** from your returned module against frozen copies of
`go.mod`, `briar_test.go` and its own hidden tests and hidden benchmark driver. It ignores any
edits inside `cmd/`, ignores your tests, and rejects changes to the frozen files.

Rules:

* Use only the Go standard library; no modules, `go.sum`, cgo, assembly, `unsafe`,
  `go:linkname`, `go:embed`, `go:noescape`, `os`, `os/exec`, `syscall`, `plugin`, `reflect`,
  `runtime`, `testing`, `embed` or network packages (`net`, `net/http`, `net/netip`, …) in
  implementation code.
* Keep every exported name, field, type, method signature and error value compatible. Do not
  change the public API. `ErrInvalidPrefix` must remain the returned error (wrapping it with
  `errors.Is` must still work; returning it directly is what the starter does).
* No concurrent use is required; the types are not safe for concurrent use. Deterministic
  single-goroutine behaviour is what is graded. Do not start goroutines.
* The hidden grader is black-box and oracle based. Special-casing the public seeds, public
  benchmark sizes, test names, digests, call stacks or timer values is not a solution. A lookup
  cache that remembers benchmark addresses is not a solution either: the timed queries are
  fresh random addresses and the grader enforces an allocation budget.
* `go.mod` says `go 1.24`. Go 1.24.x is required; `GOTOOLCHAIN=local`, `CGO_ENABLED=0`,
  `GOMAXPROCS=1` are used by the grader.

## Behaviour contract (authoritative details are in the starter source comments)

### Prefix values and parsing

`Prefix{Addr uint32, Bits uint8}` is an IPv4 prefix. Addr is a 32-bit address in host byte
order. Bits is the number of leading network bits, 0..32. Addr may carry host bits; **every**
FIB operation ignores them (mask them off) and the canonical result has them cleared. Methods
must tolerate non-canonical struct literals as well as results of `ParsePrefix`.

* `Prefix.Valid()` is true iff `Bits <= 32`.
* `Prefix.Contains(addr)` is false for `Bits > 32`; true for `Bits == 0`; otherwise compares
  the masked top Bits bits of `Addr` and `addr`.
* `Prefix.String()` returns the canonical CIDR form with host bits cleared
  (`"10.0.0.0/8"`); for `Bits > 32` it returns `"invalid"`.
* `ParsePrefix(s)` accepts exactly `"a.b.c.d/n"`: four dotted decimal octets (1–3 ASCII digits
  each, value 0..255, **no leading zero** unless the octet is the single digit `"0"`), a
  mandatory slash, then a prefix length that is `"0"` or a decimal 1..32 with **no leading
  zero** (no digits beyond what is needed: `"024"` and `"00"` are invalid). No whitespace,
  signs, IPv6, zone, extra slash or trailing characters. Host bits in the input are allowed
  and are cleared in the returned `Prefix`. Every malformed input returns `ErrInvalidPrefix`.

### Longest-prefix-match query

`Lookup(addr)` returns the next hop, the matching canonical prefix and `true` for the route
with the **greatest prefix length** whose prefix contains `addr`. If no route contains `addr`
it returns `(0, Prefix{}, false)`. A `/0` route matches every address. Prefixes of the same
length are disjoint, so the answer is deterministic and independent of insertion order. The
returned prefix is canonical (`matched.Addr &^ mask(matched.Bits) == 0`).

### Mutation semantics

Routes are keyed by their canonical prefix. `Set(p, via)` is exactly
`Apply([]Op{{Prefix: p, Via: via}})`. `Delete(p)` is exactly
`Apply([]Op{{Prefix: p, Delete: true}})` plus its `bool` result: true iff a route was removed.
`Set` returns `ErrInvalidPrefix` (and changes nothing) when `Bits > 32`; `Delete` returns
`(false, ErrInvalidPrefix)` in that case.

`Apply(ops)` is one transaction:

* **Validate everything first.** If any `op.Prefix.Bits > 32`, return `ErrInvalidPrefix` and
  leave the table, `Len` and `Generation` exactly as they were. Validation is not affected by
  whether the op is a delete.
* Otherwise apply the ops in slice order. A delete removes the canonical prefix if present
  (absent is a no-op). A non-delete upsert inserts the canonical prefix with its `Via`, or
  replaces an existing route's next hop. Later ops win over earlier ops for the same prefix.
* `Apply` never aliases the caller's slice: mutating `ops` after the call (or mutating it in a
  later call that reuses the same backing array) must not affect the table, and `Apply` must
  not modify the caller's ops.
* **Generation.** A new FIB starts at generation 0. `Set` advances it by exactly one iff a
  route was inserted or its next hop changed to a different value; no-op sets do not.
  `Delete` advances it by exactly one iff a route was removed. `Apply` advances it by exactly
  one for the whole batch iff **at least one op changed the table at the moment it was
  applied**; zero otherwise. The increment is not recomputed from the net before/after
  difference: a batch that inserts a fresh prefix and then deletes it again does change the
  table during the transaction, so it advances the generation by one even though the final
  route set equals the initial one. Inserting a prefix that already exists with the same next
  hop does not count; deleting an absent prefix does not count. An empty or nil batch is a
  successful no-op. Multiple effective changes in one batch still advance by exactly one.
* `Len()` is the number of distinct routes currently stored (after canonicalisation).

## Performance target (same-machine A/B)

The verifier builds the frozen starter and your submission with the same Go toolchain and runs
the same hidden checksummed workloads, alternating baseline and candidate order across rounds.
Typical shapes (sizes and seeds are hidden and different from the public driver):

* **lookup** — build a table of thousands of mixed-length prefixes (`/0`, `/8` … `/32`, with
  short and long prefixes interleaved, canonical and random next hops) in one `Apply`, then a
  long stream of random address lookups. All results, `Len`, `Generation` and route order
  queries are folded into a digest.
* **churn** — a large pool of mixed-length prefixes, an initial batch, then hundreds of
  alternating transactions (upserts, replaces and deletes drawn from the pool) each followed by
  a burst of random lookups. The digest also covers `Len` and `Generation` after every
  transaction. This blocks a static-only index that cannot update, and a lookup cache that is
  not invalidated by mutations.

Blocking performance gates use the median speedup against the frozen starter measured in the
same session:

| workload | median speedup required | worst single-round speedup required |
|---|---:|---:|
| lookup | **≥ 12.0×** | **≥ 7.2×** |
| churn | **≥ 8.0×** | **≥ 4.8×** |
| geometric mean of the two | **≥ 10.0×** | (per-workload rule applies) |

In addition, the `lookup_alloc_bytes` / `queries` ratio reported by the hidden driver (Go
`runtime.MemStats.TotalAlloc` deltas taken around the timed lookup loops only) must be at most
**16 bytes per lookup** in every candidate run, in both workloads. The starter and an
allocation-free index report 0. This blocks per-query scratch slices, maps and memoisation
caches. A fast implementation whose benchmark digest differs from the frozen baseline, whose
allocation budget is exceeded, or that fails any hidden correctness test is rejected regardless
of speed.

The hidden correctness suite is independent of the starter implementation: it includes ~21 top
level public + hidden tests, among them randomized differential oracles against a simple map +
linear-scan model, directed boundary cases for all 33 prefix lengths, `/0` and `/32`,
non-canonical struct literals, strict parser cases, atomicity of invalid batches, operation
ordering, generation edge cases (including insert-then-delete in one batch), no-aliasing of the
ops slice, churn sequences, and a fuzz target run over its seed corpus. The hidden driver
compares every timed result against the frozen baseline digest.

## Local commands

```sh
go test -count=1 ./...
go run ./cmd/briarbench -workload all -seed 2026122801
go run ./cmd/briarbench -workload lookup -reps 20
go run ./cmd/briarbench -workload churn -reps 20
```

Before editing, keep a copy of the pristine starter somewhere to measure baseline timings on
the same machine. `cmd/briarbench` prints one JSON object per workload with `ns`, a checksum
`digest`, `queries` and `lookup_alloc_bytes`. The hidden grader uses different seeds, sizes and
prefix-length mix, so your speedups should not depend on those constants. Check your work with
`gofmt -l .` and `go vet ./...`; both are recorded quality signals (not blocking gates).

## Submission

Return the final module root (the directory containing `go.mod` and your implementation
`.go` files). The grader copies your implementation files into a fresh module with frozen
`go.mod`, the public test, hidden tests and its hidden benchmark driver. It does not use your
tests or `cmd/`. Keep the provided `briar_test.go`, `go.mod` and `cmd/briarbench/main.go`
byte-for-byte unchanged. Failing a blocking criterion gives a zero score.
