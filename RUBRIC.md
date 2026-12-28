# RUBRIC — order 22664 (Briar: atomic IPv4 longest-prefix FIB performance optimization)

This rubric is applied **after** the blocking criteria in `BLOCKING_CRITERIA.md`. If any blocking
criterion fails, the score is **0 / 100**. If all blocking criteria pass, award points from the
five dimensions below for a maximum of 100. The objective facts come from `verifier/verify.py`'s
JSON report (`passed`, `criteria`, `benchmark.*`, `vet_ok`, `gofmt_clean`,
`implementation_files`, `tests`); the remaining items are explicit source-review checkboxes so
two reviewers can reach the same result.

## 1. Performance headroom — 30 points

All two blocking median gates and the aggregate gate must already pass.

* 18 points: `lookup` and `churn` blocking median gates + aggregate gate all pass (already
  required for any score).
* +6 points if `benchmark.speedup_median["lookup"]` is at least **1.5 ×** its blocking
  threshold (i.e. ≥ 18.0×).
* +6 points if `benchmark.speedup_median["churn"]` is at least **1.5 ×** its blocking
  threshold (i.e. ≥ 12.0×).

Do not average away a failing workload: a last-round dip below the 0.6× floor blocks first.
The hidden rounds are same-session A/B measurements against the frozen baseline; absolute
numbers vary with machine load, so only the paired speedups are scored.

## 2. Algorithmic / implementation quality — 25 points

All-or-nothing per checkbox. Use the source files listed in `report["implementation_files"]`.

| # | Points | Checkbox |
|---|---:|---|
| 2.1 | 10 | The `Lookup` hot path no longer scans a flat route list. It uses a real index whose query work depends on the 32-bit address / prefix length, not on the number of routes (for example a binary or path-compressed radix/Patricia trie, a multi-bit/stride trie, or per-length hash tables with an occupied-length bitmap). The query allocates nothing in steady state (`benchmark.allocation[*].max_observed_bytes_per_lookup == 0`, or a justified constant well under the 16 B budget). |
| 2.2 | 8 | Mutations maintain the index incrementally: `Set`/`Delete`/`Apply` do not rebuild the whole structure per op, `Len` and `Generation` are updated incrementally, deletion restores fallback to shorter routes (no stale index entries), and insertion/deletion handle `/0`, `/32`, ancestor/descendant splits and path compression correctly. The churn workload is served by the same index. |
| 2.3 | 4 | Canonicalisation (host bits cleared) is applied consistently at every FIB entry point; `Apply` validates all ops before mutating, applies in slice order, and tracks "did any op change the table at the moment it was applied" per op to advance the generation by exactly one (including insert-then-delete of a fresh prefix). No aliasing of the caller's ops slice. |
| 2.4 | 3 | New representations/algorithms are documented in comments (invariants, complexity, why correctness holds), with no unexplained dead code or debug prints. The exported API comments/behaviour stay compatible. |

A solution that gets speedup by caching benchmark outputs, inspecting call stacks or timer
values, branching on public seeds/sizes/digests, or encoding answers per address does not
satisfy these checkboxes and is rejected by B3/B4/B5/B6.

## 3. Tests and verification quality — 15 points

Awarded from the candidate's own source tree (the grader ignores candidate tests when it builds
the fresh module, so this rewards real engineering discipline, not hidden-suite points). The
provided `briar_test.go` must stay unchanged (B2 blocks otherwise).

| # | Points | Checkbox |
|---|---:|---|
| 3.1 | 8 | The candidate added at least one new `*_test.go` file (or clearly attributable added test functions) with meaningful assertions covering at least two of: (a) strict `ParsePrefix` / `String` / `Contains` boundaries, (b) longest-prefix lookup with nested/overlapping prefixes and non-canonical struct prefixes, (c) `Apply` ordering / atomicity / generation / no-aliasing rules, (d) deletion fallback and `/0` + `/32`. Added tests pass with `go test ./...`. |
| 3.2 | 4 | At least one added test is independent: table-driven, randomized differential against a simple oracle, or otherwise checks expected values computed independently of the code under test (not only self-roundtrips or assertions that always pass). Covers lookup after mutation, not just static tables. |
| 3.3 | 3 | Added tests stay within scope: no skipped/disabled provided tests, no test hook/counter used by implementation code, no edits to `go.mod`, the provided test or the public benchmark. |

The delivered `reference/` includes `extra_test.go` with three differential tests and
therefore earns all 15 points; the `alternative_hash_lengths` variant ships no added tests and
earns none of these points (it exists only as a different-correct-representation control).

## 4. Scope, code norms and cleanliness — 20 points

| # | Points | Checkbox |
|---|---:|---|
| 4.1 | 6 | `gofmt -l` on copied implementation files is empty (`report["gofmt_clean"] == true`). |
| 4.2 | 4 | `go vet .` exits 0 (`report["vet_ok"] == true`). |
| 4.3 | 5 | Scope discipline: only implementation `.go` files outside `cmd/` are added/changed; no backup files, generated binaries, scratch logs or duplicate packages in the returned module; `go.mod`, `briar_test.go`, `cmd/briarbench/main.go` are pristine. |
| 4.4 | 3 | Exported API documentation/comments preserved or improved; no debug prints, test-only branches, benchmark-name references or environment probing in implementation files. |
| 4.5 | 2 | No forbidden import/directive (B3) and exported signatures/types/error identity unchanged. |

## 5. Memory behaviour and practical engineering — 10 points

| # | Points | Checkbox |
|---|---:|---|
| 5.1 | 4 | Index memory is proportional to the number of routes (e.g. O(routes) trie nodes / map entries), not to the 2^32 address space, and the lookup path allocates nothing per query. |
| 5.2 | 3 | No obvious quadratic or whole-table-scan blow-up remains on the hidden shapes: no linear `Lookup` over routes, no full rebuild per `Set`/`Delete`/`Apply`, no per-lookup slice/map/closure allocation, no cache that grows with every fresh query. |
| 5.3 | 3 | No global mutable state, goroutines, timers, file/network handles or leaks are introduced; the implementation is deterministic and independent instances do not share state. |

## Final score

`score = (all blocking pass ? 1 : 0) * (dimension points 1..5 summed)`.

The verification report does **not** auto-compute the subjective points; it supplies the
objective fields (`criteria`, `benchmark.*`, `vet_ok`, `gofmt_clean`, `tests`, source hashes).
Apply the tables above to the returned module. Reference expectations, from the internal
5-round evidence:

| candidate | blocking | median lookup | median churn | geomean | rubric outcome |
|---|---|---:|---:|---:|---|
| `reference` | PASS | 303.06× | 173.49× | 229.30× | 100/100 intended |
| `alternative_hash_lengths` | PASS | 90.46× | 32.02× | 53.82× | blocking pass; no added tests |
| `starter` | FAIL (perf) | 1.22× | 1.15× | 1.18× | 0 |
| `partial_length_buckets_scan` | FAIL (perf) | 6.67× | 7.98× | 7.30× | 0 |
| `fast_wrong_generation_net` | FAIL (hidden oracle) | 124.40× | 58.47× | 85.28× | 0 |

## Reviewer procedure (short)

1. Run `BLOCKING_CRITERIA.md`'s official command with `--json` and `--log-dir`.
2. If `report["passed"]` is false: score 0, quote `blocking_failures`.
3. If true: award objective points from `benchmark.speedup_median`, `vet_ok`, `gofmt_clean`,
   `tests`; inspect the files under `report["implementation_files"]` and the candidate's added
   `*_test.go` files for the checkboxes above.
4. Write the score breakdown and report path into the submission record. Do not copy an
   external attempt into `reference/` or the solver-only release.
