# README_FOR_SOLVER — Briar

Read `TASK.md` first. This file is just the quick operating guide.

## What you received

```
TASK.md                 full contract, scope and performance gates
PROBLEM.md              same text as TASK.md
README_FOR_SOLVER.md    this file
starter/
  go.mod                frozen
  prefix.go             public types, parse/format helpers
  fib.go                FIB implementation (edit)
  briar_test.go         public tests (frozen)
  cmd/briarbench/main.go public benchmark driver (frozen)
```

The starter passes its public tests; it is just slow. `prefix.go` contains the public `Prefix`
and `Op` types plus the parsing helpers; you may reorganize non-test `.go` files in the module
root, but do not change exported names, signatures, constants, error values or documented
behaviour. Only implementation files outside `cmd/` are copied into the grader's fresh module;
tests and the public benchmark driver are not used for grading and must stay unchanged.

## Quick local loop

```sh
# in the starter directory
go test -count=1 ./...
go run ./cmd/briarbench -workload all -seed 2026122801
```

`briarbench` prints one JSON line per workload (`workload`, `ns`, `digest`, `seed`, `reps`,
`queries`, `lookup_alloc_bytes`). `ns` is measured inside the process after `GOMAXPROCS(1)`.
To compare with the baseline, before editing copy the pristine `starter/` somewhere (for
example `..\starter_orig\`) and run the same command there. The hidden grader runs its own
frozen driver with different seeds, sizes and prefix-length mix, alternates baseline/submission
rounds on the same machine, and compares digests.

Useful options:

```sh
go run ./cmd/briarbench -workload lookup -reps 20
go run ./cmd/briarbench -workload churn -reps 20
```

`-reps` repeats a workload in one process and reports the average number of nanoseconds; this
is handy for the fast implementation. Do not change the benchmark driver.

You can add your own `*_test.go` files while developing. They are ignored by the grader, so
keep the frozen `briar_test.go` untouched. Check your work with:

```sh
gofmt -l .
go vet ./...
```

## What is graded

Blocking: compiles with the frozen module/tests/benchmark; all public and hidden oracle tests
pass; benchmark digests match the frozen baseline in every sampled run; the measured
`lookup_alloc_bytes / queries` ratio is at most 16 bytes per lookup; median A/B speedups satisfy
`lookup ≥ 12×`, `churn ≥ 8×`, aggregate geometric mean `≥ 10×`, with every worst sampled round
at least `0.6×` its workload gate; only allowed standard-library imports; provided files
unchanged. Failure of any blocking item means no credit.

Points beyond blocking cover algorithmic quality, representation choices, memory behaviour,
added tests, scope discipline and Go style (the grader's report records vet/gofmt results). A
fast-but-wrong implementation is worthless: the hidden oracle uses independent randomized
models, not just the public tests.

## Ideas, not requirements

The starter's hot spot is `Lookup`: it scans every route and calls `Contains` per route. A
path-compressed binary radix trie (Patricia trie) is a natural answer; a per-prefix-length hash
table plus a bitmap of occupied lengths is another. Any correct design is fine; the gates are
behavioural. Do not optimize only the first query, hard-code the public sizes or seed, or cache
query answers: the hidden queries are fresh random addresses, mixed with route mutations, and
the allocation budget is enforced.

Look at the generation rule carefully. `Apply` is a transaction: validation is all-or-nothing
and the generation counter advances once for the whole batch if any op changed the table **at
the moment it was applied** — an insert followed by a delete of a fresh prefix still counts,
even though the net route set is unchanged. No-op upserts/deletes and empty batches do not
count. Also remember that callers may pass non-canonical `Prefix{Addr, Bits}` struct literals
(host bits set) and that `Apply` must neither alias nor modify the caller's slice.
`tests` for the hidden suite include churn streams that mix upserts, replaces and deletes, so
your index must support deletion, re-insertion and fallback to shorter routes at full speed.

## Toolchain

Go 1.24.x, no network, no third-party modules. Run `go version` to confirm. The environment
must keep `GOTOOLCHAIN=local` if you use a vendored/offline setup. Source is pure Go; do not
use assembly, cgo or `unsafe`.
