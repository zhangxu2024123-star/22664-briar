# CHANGES — order 22664 (Briar), built 2026-12-28

This order directory was created new for order 22664 on 2026-12-28. No earlier `22664`
draft or prior submission for this order was used. The following is the record of what was
built and why; the shipped hashes/evidence correspond to the final state described here.

## 1. Topic selection (original, not a rename)

Chosen: **Briar**, an atomic IPv4 **longest-prefix-match forwarding information base** used by
a userspace network protocol stack. The mechanism and API are specific to this order:

* `Prefix{Addr uint32, Bits uint8}` with strict `ParsePrefix` and host-bit canonicalisation;
* a transactional `Apply(ops []Op)` with all-or-nothing validation, ordered last-write-wins
  semantics, a **generation counter whose increment depends on whether any op changed the
  table at the moment it was applied** (insert-then-delete of a fresh prefix still counts),
  and a no-aliasing rule for the caller's slice;
* `Set`/`Delete` convenience equivalents, `Len`, `Generation`;
* longest-prefix `Lookup(addr) (via, matchedPrefix, ok)` with canonical matched prefix.

Alternatives considered and rejected for this order: CIDR route cache, ACL packet filter,
flow table / connection tracking, token-bucket scheduler, checksum offload. All were either
generic data-structure exercises or too close to existing benchmark material; LPM routing is
the canonical network-stack component and lets correctness be verified black-box against a
simple map + linear-scan oracle while leaving many valid fast designs (trie variants,
per-length hash maps, …). The starter is a flat swap-removed route slice with a full scan in
`Lookup`; it is correct and its public tests pass but is O(routes) per query.

## 2. What exists where

| Path | What it is |
|---|---|
| `starter/` | pristine starter: `prefix.go`, `fib.go` (naive flat scan), `briar_test.go` (11 public tests), `cmd/briarbench/main.go` (public benchmark), `go.mod` |
| `reference/` | path-compressed binary radix trie (`fib.go`), same `prefix.go`/tests/bench, plus `extra_test.go` (3 independent differential tests) |
| `verifier/baseline/` | frozen copy of the starter implementation + `go.mod` (baseline build source) |
| `verifier/public_test.go`, `verifier/public_bench_main.go` | frozen copies hashed against the candidate's provided files |
| `verifier/tests/hidden_test.go` | independent oracle tests: parse oracle, Prefix boundary, Apply/generation semantics, atomicity, differential lookup, churn differential, all 33 lengths, no-aliasing, fuzz seeds; `FuzzHiddenApplyLookup` |
| `verifier/bench/main.go` | hidden A/B driver: `lookup` (8192 prefixes, 49152 queries) and `churn` (2560 initial of a 6144 pool, 160 × 12-op transactions each followed by 512 queries) |
| `verifier/verify.py` | verifier: manifest integrity, scope/frozen files, static imports, tests, digest equality, allocation budget, 5-round paired A/B median + worst-round gates |
| `verifier/frozen_manifest.json` | SHA-256 of the frozen verifier inputs (including `verify.py`) |
| `tests/variants/alternative_hash_lengths/` | correct alternative: 33 per-length hash maps + occupied-length bitmap |
| `tests/variants/partial_length_buckets_scan/` | correct but only partially optimised: scans length buckets (still O(routes)); must FAIL perf |
| `tests/variants/fast_wrong_generation_net/` | reference-speed trie but computes the generation increment from net before/after state; must FAIL hidden oracle |
| `evidence/` | raw 5-round reports, per-variant logs, summary.json, MACHINE.txt, README.md |
| `solver_release/` | public-only tree TASK/PROBLEM/README_FOR_SOLVER + pristine starter |
| `attempts/` | only README.md; no external model trial yet |
| `environment/Dockerfile` | untested convenience recipe (Docker not run here) |
| docs | `TASK.md` = `PROBLEM.md`, `README_FOR_SOLVER.md`, `RUBRIC.md`, `BLOCKING_CRITERIA.md`, `ENVIRONMENT.md`, `RIGHTS.md`, `CHANGES.md`, `HANDOFF.md`, `README_HANDOFF.md`, `SHA256SUMS.txt` |

## 3. Sequence of work

1. Wrote `starter/prefix.go` (strict parser) and `starter/fib.go` (flat slice scan + map
   identity, swap-remove, exact generation semantics), 11 public tests and the public
   `cmd/briarbench` driver. `go test ./...` PASS; public bench seed 2026122801: lookup
   `ns=36,891,000 digest=8144b41a3dd8c494`, churn `ns=5,236,400 digest=d172f551f94cd529`,
   `lookup_alloc_bytes=0`.
2. Wrote `reference/fib.go` (path-compressed radix trie, `math/bits`; insert splits edges,
   delete splices and re-compresses, lookup walks ≤33 nodes, no allocation). Public tests PASS
   with the same digests; added `extra_test.go` differential tests (reference test time ~3.7 s
   including extras).
3. Wrote hidden tests (`verifier/tests/hidden_test.go`) and hidden driver
   (`verifier/bench/main.go`); validated both against `starter` and `reference` (both pass all
   21 top-level tests; driver digests equal for both). First hidden measurement (probe):
   baseline lookup ≈1.06–1.21 s, churn ≈0.52–0.71 s; reference ≈7–9 ms and ≈8–10 ms.
4. Wrote `verifier/verify.py` (adapted in CLI/report shape from the team's own 22925 package;
   all briar assertions, workloads, budgets and gates are new). Generated
   `frozen_manifest.json` (includes the verifier's own SHA-256). Verified reference round=1
   PASS; alternative PASS; partial FAIL perf; fast-wrong FAIL hidden oracle.
5. Threshold calibration: chose `lookup ≥ 12×`, `churn ≥ 8×`, aggregate `≥ 10×`,
   worst-round floor `0.6×` gate, allocation ≤16 B/lookup. Round=1 measurements: reference
   101×/83×; alternative (per-length hash maps) 45.8×/25.9×; partial 3.73×/4.43×. Thresholds
   sit comfortably below the alternative and far above the starter/partial.
6. Froze the solver-only package first and sent its path/size/sha256/official command to the
   lead for the user's real WorkBuddy/GLM trial: zip size **22,483 bytes**, SHA-256
   `9caf3fdaaac289f56fa3702bdc5da321a912f201ea182c7fac5d7d135328dd34`, root
   `22664_solver_only/`. (No external trial has been run by this agent.)
7. Ran the five official 5-round verifier invocations producing `evidence/*.json` and raw log
   dirs. Results (see `evidence/summary.json`): reference PASS; alternative PASS; starter FAIL
   (perf only; all 21 correctness tests pass); partial FAIL (perf only; 21/21 pass); fast-wrong
   FAIL (20/21 tests: `TestHiddenApplySemanticsOracle`; perf and digest pass).
   The shared machine was noisy during these runs: reference baseline medians were lookup
   3.63 s / churn 2.00 s with individual rounds 1.28–4.65 s; paired speedups still had large
   margins (reference median 303×/173×, worst round 127×/63×). Raw per-round numbers are in
   each report under `benchmark.rounds`. Partial's churn median landed at 7.98× (just under
   the 8× gate) but it fails lookup (6.67× < 12×) and aggregate (7.30× < 10×) independently.
8. Wrote evidence summary/machine snapshot and the documentation set; built `SHA256SUMS.txt`
   and the final zip sidecar (see `README_HANDOFF.md`, `HANDOFF.md`).

## 4. Deliberate design choices / known limits

* No external model trial result exists; `attempts/` only contains instructions. The lead/user
  runs the real GLM attempt in WorkBuddy from the clean solver-only zip. Internal variants are
  **not** external model evidence.
* Verification is native Windows 10 + Go 1.24.2 only; the Dockerfile is a convenience and was
  not built/run.
* The verifier's correctness tests are black-box and independent (map + linear scan oracle),
  but they cannot prove every conceivable semantic corner; the hidden benchmark digest
  (baseline vs candidate) adds end-to-end coverage. The authoritative contract is the starter
  comments + `TASK.md`.
* Baseline timing on the shared machine is noisy (see above). The verifier pairs baseline and
  candidate runs within each round and gates on median speedup plus a 0.6× worst-round floor;
  raw samples are always reported.
* The 5-round evidence run used `candidate_reps=1` for all variants because the candidate
  probe was already above the 8 ms target; the adaptive logic is in `verify.py` and was
  exercised in the round=1 development probes.
* `SHA256SUMS.txt` and the zip sidecars are generated after all other files; the zip does not
  contain compiled binaries, caches, `_calib`, `__pycache__` or temp logs.
