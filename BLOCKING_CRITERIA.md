# BLOCKING CRITERIA — order 22664 (Briar IPv4 FIB performance optimization)

All items in this file are **blocking**. If any one fails, the submission score is **0 / 100**
regardless of partial credit elsewhere. `verifier/verify.py` computes every item and writes
`report["passed"]`, `report["criteria"]` and `report["blocking_failures"]`; exit code 0 means
all blocking criteria pass.

Official command (run from the order root):

```powershell
py -3 verifier\verify.py --submission <module-root> --rounds 5 `
  --json <report.json> --log-dir <log-dir>
```

`<module-root>` is the directory containing `go.mod` and the solver's implementation `.go`
files. If a returned workspace has a `starter/` subdirectory, pass either the starter directory
or its parent; the verifier resolves `path`, `path/starter`, `path/workspace`,
`path/workspace/starter`, `path/solver_release/starter` in that order.

## B1 — Verifier integrity
`verifier/frozen_manifest.json` must exist and every listed verifier/baseline/public-test/bench
file (including `verify.py` itself) must match its SHA-256. The manifest check is skipped only
if the manifest is absent (development mode); the delivered package includes it. A tampered
verifier/baseline is an environment failure, not a candidate failure.

## B2 — Scope and frozen files
The candidate module root must contain **unmodified**:

* `go.mod` — byte-identical to `verifier/baseline/go.mod` (`module briar`, `go 1.24`);
* `briar_test.go` — SHA-256 equal to `verifier/public_test.go`;
* `cmd/briarbench/main.go` — SHA-256 equal to `verifier/public_bench_main.go`.

No symlinks anywhere in the submission tree. At least one implementation `.go` file must exist.
Only non-test `.go` files outside `cmd/` (and outside `vendor/`) are copied into the grader's
fresh module; all other files are ignored. Candidate tests are ignored for grading, so adding
your own `*_test.go` is allowed and encouraged, but editing the provided test file is not.

**Why blocking:** the hidden verifier always uses its own frozen copies of the module, tests
and benchmark, so a changed public test cannot buy points; the check enforces the stated "do
not weaken tests" contract.

## B3 — Static policy
Every package copied into the fresh module (import path `briar` or beginning `briar/`) must
import only allowed standard-library packages. Forbidden direct imports:
`unsafe`, `os`, `os/exec`, `os/signal`, `syscall`, `plugin`, `net`, `net/http`, `net/netip`,
`runtime`, `runtime/cgo`, `runtime/debug`, `runtime/pprof`, `runtime/trace`, `reflect`,
`testing`, `embed`, `C`. Source must not contain `//go:linkname`, `//go:embed` or
`//go:noescape`. Import detection uses
`go list -e -f '{{.ImportPath}}|{{join .Imports ","}}' ./...`, so comments cannot trigger a
false positive. `CGO_ENABLED=0` is forced and `go.mod` has no `require`s, so no third-party
module can be introduced.

## B4 — Build and all frozen correctness tests
`go test -count=1 -timeout=240s -json .` in the fresh module (candidate implementation + frozen
`go.mod` + frozen public test + `verifier/tests/hidden_test.go`) must exit 0 with no failed
top-level tests. The delivered suite has **21** top-level tests:

* 11 frozen public tests: `TestPublicApplyIsAtomic`, `TestPublicApplyOrderAndGeneration`,
  `TestPublicDeleteRevivesShorterRoute`, `TestPublicLookupLongestPrefixMatch`,
  `TestPublicNestedPrefixes`, `TestPublicNoMatch`, `TestPublicNonCanonicalPrefixStruct`,
  `TestPublicParsePrefix`, `TestPublicParsePrefixRejects`, `TestPublicPrefixBasics`,
  `TestPublicSetDeleteAndGeneration`;
* 10 hidden tests: `TestHiddenAllPrefixLengthsOracle`, `TestHiddenApplyAtomicityOracle`,
  `TestHiddenApplyNoAliasing`, `TestHiddenApplySemanticsOracle`,
  `TestHiddenChurnDifferentialOracle`, `TestHiddenFuzzSeedCorpus`,
  `TestHiddenLookupDifferentialOracle`, `TestHiddenParsePrefixOracle`,
  `TestHiddenPrefixMethodsBoundary`, `FuzzHiddenApplyLookup` (fuzz target whose seed corpus
  runs under `go test`; its per-seed subtests are also reported).

The hidden tests use only the exported API and independent models: a canonical-prefix map with
a linear longest-match scan and its own byte-by-byte prefix parser/validator, plus directed
boundary cases. They cover strict parsing, `/0` and `/32`, all 33 prefix lengths, boundary
addresses (`0`, `2^32-1`), non-canonical struct prefixes, atomic rejection of invalid batches,
operation ordering inside `Apply`, `Set`/`Delete` no-op generation rules, the
insert-then-delete-in-one-batch generation rule, `Apply` not aliasing or mutating the caller's
slice, randomised differential churn, and a fuzz target. Any failed hidden test blocks even if
the public tests pass. Build failure or test timeout blocks.

## B5 — Benchmark digest matches the frozen baseline
The verifier builds its own frozen benchmark driver (`verifier/bench/main.go`, different sizes,
seeds and prefix-length mix from the public driver) against (a) the frozen baseline
implementation in `verifier/baseline/` and (b) the candidate implementation. It runs a
baseline warm-up, a candidate probe, then alternating rounds with the same hidden seed
(default `2026122803`). Both workloads (`lookup`, `churn`) must emit one JSON line; every
workload digest must equal the baseline digest for that seed in the probe and every sampled
run. A digest mismatch means a behavioural divergence in a timed path even if the unit tests
missed it. The digest covers `Len`, `Generation` after every transaction, every lookup's
found flag / matched canonical prefix / next hop, and the final `Len`/`Generation`.

The workloads are:

* `lookup`: one `Apply` of 8,192 distinct mixed-length prefixes (`/0` plus lengths 8..32), then
  49,152 random queries;
* `churn`: an initial `Apply` of 2,560 prefixes drawn from a 6,144-prefix pool, then 160
  alternating transactions (12 ops each: upserts, replaces, deletes) each followed by 512
  random queries.

A different seed passed with `--seed <n>` must also match; the report records the seed.

## B6 — Allocation budget
The hidden driver reads `runtime.MemStats.TotalAlloc` immediately before and after each timed
lookup loop only (never around `Apply`/`Set`/`Delete`), and reports
`lookup_alloc_bytes` and `queries`. For both workloads, in the candidate probe and every
candidate round, `lookup_alloc_bytes / queries` must be at most **16 bytes per lookup**. The
starter and the delivered reference both report 0. This blocks per-query scratch slices, maps,
closures or memoisation caches. The verifier records the maximum observed ratio and its budget
in `benchmark.allocation[workload]`.

## B7 — Performance gates (same-session A/B)
Timing is measured inside the driver after `GOMAXPROCS(1)` with `GOGC=100`; the verifier runs
5 rounds by default and alternates baseline→candidate and candidate→baseline order. Candidate
timing uses an adaptive inner repetition count chosen from the candidate probe (target at
least 8 ms of in-process time per workload, capped at 20, never applied to the baseline) so a
fast candidate's average is above the timer noise floor. `median_ns` is the median over
rounds. Baseline values are re-measured in the same session; absolute numbers vary by
machine/load.

Blocking conditions, for `w ∈ {lookup, churn}`:

```
speedup_median[w] = median_ns(baseline[w]) / max(median_ns(candidate[w]), 1)
```

| workload | `speedup_median` | worst single-round speedup must be ≥ |
|---|---:|---:|
| lookup | **≥ 12.0×** | **≥ 7.2×** (0.6 × gate) |
| churn | **≥ 8.0×** | **≥ 4.8×** (0.6 × gate) |
| aggregate geometric mean | **≥ 10.0×** | (per-workload min-round rule applies) |

The geometric mean is taken over the two `speedup_median` values. Failure of either workload
gate, the aggregate gate, or the worst-round floor blocks. Borderline ratios come from real
noise; the report keeps every raw per-round `ns` in `benchmark.rounds` so a reviewer can
reproduce or re-run. The 5-round reference evidence shows a noisy baseline on the shared
machine (median lookup 303× but worst round 127×); the 0.6× floor is what guards a single
unlucky round, and the gates are far above the starter (~1.2×) and the partial negative control
(lookup 6.7×, aggregate 7.3×).

**Why blocking:** these thresholds are the point of the task. A correct but naive starter
(a linear whole-table scan on every lookup) or a partial length-bucket scan stays at single
digit speedup and does not deliver the requested performance-optimization artifact.

## Non-blocking quality signals (see RUBRIC.md for points)
`go vet .` and `gofmt -l <copied implementation files>` are recorded in the report as
`vet_ok` / `gofmt_clean`; they are quality signals only and never change a blocking result.
The reference passes both. Added candidate tests are not copied/run by the grader; they are
assessed for the test-quality rubric category from the submission source.
