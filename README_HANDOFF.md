# README_HANDOFF — order 22664 (Briar: B6 Performance Optimization · network protocol stack · expert)

This file is the operator's full map of the delivered package. `HANDOFF.md` is the short card.

## 1. What was commissioned and what was delivered

Order 22664 asks for one complete, high-quality expert-level **Performance Optimization** task
in the **network protocol stack** domain: task statement, environment, reference solution,
complete Rubric and Blocking Criteria (Harbor-style), plus at least one mainstream strong-model
trial result, and source/licence traceability.

Delivered: **Briar**, an original userspace IPv4 forwarding information base (longest-prefix
match) with transactional route batches, a generation counter and strict CIDR parsing.
Go 1.24.2, standard library only.

The task: the starter is functionally correct (11 public smoke tests pass, hidden oracle
passes) but its `Lookup` scans a flat route slice (O(routes) per query). The solver must make
it fast — with a 12× median speedup gate on a static lookup workload and an 8× gate on a
mixed upsert/delete/lookup churn workload (geometric mean ≥10×), worst round ≥0.6× of each
gate, with every result checksum equal to the frozen baseline and ≤16 bytes allocated per
lookup measured inside the timed lookup loops. The reference is a path-compressed binary
radix (Patricia) trie. The API, semantics and workloads are new to this order (not
RustBucket 22925, not ecstore, not a rename of an existing benchmark).

Deliverable is the full internal folder (`b2_20261228_am/22664/`), zipped as
`../22664_briar_v1.zip` (root `22664/` in the zip) plus the hash sidecar
`../22664_briar_v1.zip.sha256.txt`. A separate, clean, early-frozen solver-only zip is
`../22664_briar_solver_only_v1.zip` (22,483 bytes; SHA-256
`9caf3fdaaac289f56fa3702bdc5da321a912f201ea182c7fac5d7d135328dd34`; root
`22664_solver_only/`, only TASK/PROBLEM/README_FOR_SOLVER + pristine starter).

## 2. Package map

```
22664/
  TASK.md = PROBLEM.md         full contract, rules, performance gates, local commands
  README_FOR_SOLVER.md         solver quick guide (also at solver_release root)
  RUBRIC.md                    100-point rubric after blocking (5 dimensions)
  BLOCKING_CRITERIA.md         B1..B7, official command, exact numbers
  ENVIRONMENT.md               requirements, tested machine, exact commands, limits
  RIGHTS.md                    provenance, licence, traceability
  CHANGES.md                   build record and design decisions of 2026-12-28
  HANDOFF.md                   short operator card
  README_HANDOFF.md            this file
  SHA256SUMS.txt               SHA-256 of every delivered file (except itself)
  starter/                     pristine public module: go.mod prefix.go fib.go
                               briar_test.go (11 public tests) cmd/briarbench/main.go
  reference/                   compressed radix-trie solution + extra_test.go + public files
  solver_release/              public-only copy: TASK/PROBLEM/README_FOR_SOLVER + starter
  verifier/
    verify.py                  official verifier (stdlib Python 3.7+; Go 1.24)
    frozen_manifest.json       SHA-256 of all frozen verifier inputs incl. verify.py
    baseline/                  frozen starter implementation (fib.go, prefix.go, go.mod)
    public_test.go             frozen copy of starter/briar_test.go
    public_bench_main.go       frozen copy of starter/cmd/briarbench/main.go
    tests/hidden_test.go       10 hidden top-level tests + FuzzHiddenApplyLookup
    bench/main.go              hidden checksummed benchmark driver (lookup, churn)
  tests/variants/
    alternative_hash_lengths/  correct & fast different representation (push)
    partial_length_buckets_scan/ correct but still O(routes) (must fail perf)
    fast_wrong_generation_net/ fast but wrong generation semantics (must fail oracle)
  evidence/
    README.md                  how the evidence was produced and how to read it
    summary.json               aggregate extract of the five reports
    MACHINE.txt                OS/CPU/RAM/Go/Python snapshot
    reference_verify.json + _logs/ ...
    starter_verify.json + _logs/
    alternative_correct_verify.json + _logs/
    partial_length_buckets_verify.json + _logs/
    fast_wrong_generation_net_verify.json + _logs/
    *_console.txt              printed PASS/FAIL summary of each run
  attempts/README.md           external trial is PENDING; no fabricated result
  environment/Dockerfile       untested convenience (Docker not available/run here)
```

## 3. The task in one page

* `Prefix{Addr uint32, Bits uint8}`; `ErrInvalidPrefix`; `Op{Prefix, Via, Delete}`.
* `ParsePrefix`: strict `a.b.c.d/n`; octets 1–3 ASCII digits 0..255 with no leading zero unless
  `"0"`; prefix length `"0"` or 1..32 no leading zero; mandatory slash; no whitespace/sign/
  IPv6/zone/extra chars; host bits allowed and cleared; every malformed input returns
  `ErrInvalidPrefix`.
* `Prefix.Valid/Contains/String`: Bits>32 invalid; `/0` contains everything; `String` canonical
  and `"invalid"` for Bits>32.
* `NewFIB()`, `Set(p, via) error`, `Delete(p) (bool, error)`, `Apply(ops []Op) error`,
  `Lookup(addr) (via uint32, matched Prefix, ok bool)`, `Len() int`, `Generation() uint64`.
* Key semantics: host-bit canonicalisation; longest-prefix match independent of insertion
  order; `Apply` validates all ops first (atomic, `ErrInvalidPrefix`, no state/gen change),
  applies in slice order (later win), never aliases or mutates the caller's slice; generation
  advances exactly 1 per effective `Set`/`Delete` and exactly 1 for a whole `Apply` batch iff
  at least one op changed the table **at the moment it was applied** (so insert a fresh
  prefix then delete it still counts, even though net state is unchanged); no-op upsert,
  absent delete and empty batch do not advance.
* Starter: flat route slice + `map[Prefix]int` identity; swap-remove on delete; `Lookup` scans
  every route and calls `Contains` — correct, O(routes) per query.
* Reference: path-compressed binary radix trie with `depth`, `hasRoute`, `via`, `child[2]`;
  insert splits edges / splices ancestors; delete clears route and re-compresses bottom-up;
  lookup walks ≤33 nodes and allocates nothing; `math/bits` only besides common files.

## 4. Verification protocol (implemented in verifier/verify.py)

1. Verify `frozen_manifest.json` hashes (includes verify.py itself).
2. Scope: `go.mod`, `briar_test.go`, `cmd/briarbench/main.go` byte-identical to frozen copies;
   no symlinks; at least one implementation `.go` file.
3. Copy candidate implementation `.go` files (not `_test.go`, not `cmd/`, not `vendor/`) into a
   fresh temp module; add frozen `go.mod`, public test and hidden test; `go list` import scan
   + directive markers (`go:linkname`, `go:embed`, `go:noescape`).
4. `go test -count=1 -timeout=240s -json .`: must exit 0 and no failed top-level tests. 21
   top-level tests (11 public + 9 hidden Test* + `FuzzHiddenApplyLookup` seed corpus).
5. `go vet .` and `gofmt -l` on copied implementation files — report-only quality signals.
6. Build hidden benchmark driver against candidate and frozen baseline; run baseline warm-up
   (seed 2026122803 by default), candidate probe, then 5 alternating rounds. Candidate inner
   repetition count is chosen from its probe (≥8 ms target, cap 20); baseline always 1.
7. Digest equality on both workloads in the probe and every candidate round; allocation ratio
   (`lookup_alloc_bytes`/`queries`, measured with `runtime.MemStats.TotalAlloc` around timed
   lookup loops only) ≤16 bytes/lookup in probe and every candidate round.
8. Gates: median speedup lookup ≥12×, churn ≥8×, geomean ≥10×, every worst single round
   ≥0.6× its gate. All raw per-round ns are retained in the report.

Exit 0 iff all blocking criteria pass. Report fields: `passed`, `criteria`,
`blocking_failures`, `tests`, `static`, `scope`, `implementation_files`,
`verifier_integrity`, `vet_ok`, `gofmt_clean`, `benchmark` (with `rounds`,
`speedup_median`, `speedup_min_round`, `allocation`, etc.).

Hidden workloads (see `verifier/bench/main.go`, consts at top): lookup = 8,192 prefixes
(`/0` + lengths 8..32) in one Apply, 49,152 random queries; churn = 2,560 initial prefixes of
a 6,144 pool in one Apply, 160 transactions × 12 ops (random upsert/replace/delete), each
followed by 512 random queries. Seeds/sizes/mix differ from the public driver.

## 5. Evidence (internal local runs; 5 rounds each; seed 2026122803)

| candidate | passed | tests | lookup median (min round) | churn median (min round) | geomean | alloc | blocking failure |
|---|---:|---:|---:|---:|---:|---:|---|
| reference | true | 21/21 | 303.06× (127.25×) | 173.49× (63.14×) | 229.30× | 0 | — |
| starter | false | 21/21 | 1.22× (0.83×) | 1.15× (0.51×) | 1.18× | 0 | performance gates |
| alternative_hash_lengths | true | 21/21 | 90.46× (19.25×) | 32.02× (16.12×) | 53.82× | 0 | — |
| partial_length_buckets_scan | false | 21/21 | 6.67× (4.93×) | 7.98× (4.77×) | 7.30× | 0 | performance gates |
| fast_wrong_generation_net | false | 20/21 | 124.40× (90.61×) | 58.47× (41.53×) | 85.28× | 0 | `TestHiddenApplySemanticsOracle` |

* Starter correctness is 21/21 and digest equal; it fails only the performance gates (as
  designed: it is functionally correct but slow).
* Reference / alternative pass all criteria. `vet_ok` and `gofmt_clean` are true for all
  variants; `verifier_integrity.ok` true in all reports.
* Fast-wrong passes digest, allocation and both performance gates; it fails only the directed
  hidden generation test (net before/after instead of per-op moment). This is the
  "fast but wrong is rejected" control.
* Partial is correct and passes all tests/digest/allocation but misses the performance gates:
  lookup 6.67× < 12×, churn 7.98× < 8× (borderline), aggregate 7.30× < 10×.
* **No external model trial exists.** Internal variants are not independent model results.
  The real GLM/WorkBuddy attempt is pending with the user; `attempts/` holds only instructions.

Limitations: the five 5-round runs were on a noisy shared Windows machine (baseline per-round
ns varied up to ~4×). The verifier is built around same-session paired rounds and the
worst-round floor precisely for that reason; raw samples are in `benchmark.rounds`. A re-run
on a quieter machine will show different absolute numbers but the reference/alternative
margins are large. Verification was native Windows only; no VM/Linux/Docker run was done. The
evidence `go test` time reflects the hidden oracle tests calling the candidate thousands of
times (reference ~3.9 s, alternative ~19 s, partial ~10 s, starter ~7.2 s).

## 6. How to grade a real external attempt

1. Get the returned workspace, locate the module root (`go.mod` + solver `.go` files, or the
   parent containing `starter/`).
2. Run:
   `py -3 verifier/verify.py --submission <root> --rounds 5 --json evidence/external_<model>_verify.json --log-dir evidence/external_<model>_verify_logs`
3. `passed=false` ⇒ 0/100; quote `blocking_failures`. If true, apply `RUBRIC.md`: objective
   facts from `benchmark.speedup_median`, `vet_ok`, `gofmt_clean`, `tests`; check the
   implementation files listed in `report["implementation_files"]` and the candidate's added
   tests for the checkboxes.
4. Archive the untouched returned workspace/zip, report, logs and a grade note under
   `attempts/<model-id>/`. Do not copy an external attempt into `reference/` or
   `solver_release/`.

The solver-only zip was handed to the lead at 2026-12-28 ~18:30 Asia/Shanghai: path
`b2_20261228_am/22664_briar_solver_only_v1.zip`, size 22,483 bytes, SHA-256
`9caf3fdaaac289f56fa3702bdc5da321a912f201ea182c7fac5d7d135328dd34`.

## 7. Rebuild / hash notes

* `verifier/frozen_manifest.json` includes the hash of `verify.py` itself. If you edit any
  frozen verifier input, regenerate the manifest (it is a JSON map of relative path → SHA-256);
  otherwise B1 fails for every candidate.
* `SHA256SUMS.txt` lists every file in this order folder except itself (relative POSIX paths).
  The final-zip hash and size are in the sibling `../22664_briar_v1.zip.sha256.txt`; docs
  inside the zip deliberately refer to that sidecar instead of embedding a self-referential
  hash, so the zip hash stays stable.
* The final zip (`../22664_briar_v1.zip`) has a single root directory `22664/`, excludes
  caches/binaries/temp dirs (`_calib`, `_solver_stage`), and contains the evidence logs.
  `../22664_briar_solver_only_v1.zip` has root `22664_solver_only/` and only public material.
* To reproduce the evidence: run the five official commands in `ENVIRONMENT.md` from the
  order root (5 rounds each). Timings differ per run; JSON fields and thresholds are stable.

## 8. Known gaps / do-not-claim list

* External strong-model attempt (WorkBuddy/GLM): pending; no result exists here.
* Linux/macOS/Docker execution: not done; Dockerfile is untested convenience.
* No platform submission, no ClawHunt/GitHub/Feishu calls, no token reads, no changes to other
  orders or memory by this agent.
* The absolute speedup numbers are from one noisy Windows machine; never present them as
  machine-independent constants. The paired per-round evidence is the defensible record.
