# Evidence — order 22664 (Briar)

All files here are **internal local verifier outputs**. They are not external model trials.
No external model (WorkBuddy/GLM or otherwise) was run by this agent; that trial is pending
with the user and is tracked in `../attempts/README.md`.

## Official command used

```powershell
py -3 verifier\verify.py --submission <module-root> --rounds 5 `
    --json evidence\<name>.json --log-dir evidence\<name>_logs
```

Each report has `passed`, `criteria`, `blocking_failures`, `tests`, `static`, `scope`,
`implementation_files`, `verifier_integrity`, `vet_ok`, `gofmt_clean` and a detailed
`benchmark` section (per-round raw `ns`, medians, speedups, allocation, seed, thresholds).
Each `*_verify_logs/` directory retains the raw child-process output: warm-up, candidate
probe, 5 alternating baseline/candidate rounds, build logs, `go test -json` output, `go vet`,
`gofmt`, `go list` imports and `go version`.

Machine snapshot: `MACHINE.txt`. Aggregate extract: `summary.json`.
Seed: 2026122803 (hidden default). Thresholds: lookup ≥12.0×, churn ≥8.0×, geometric mean
≥10.0×, worst round ≥0.6× its gate, allocation ≤16 bytes/lookup.

## The five 5-round runs

| Internal candidate | Exit / passed | Correctness | Lookup median (min round) | Churn median (min round) | Geomean | Allocation | Blocking failure |
|---|---|---:|---:|---:|---:|---:|---|
| `reference` | 0 / PASS | 21/21 | 303.06× (127.25×) | 173.49× (63.14×) | 229.30× | 0 B/lookup | — |
| `starter` | 1 / FAIL | 21/21 | 1.22× (0.83×) | 1.15× (0.51×) | 1.18× | 0 B/lookup | performance gates |
| `tests/variants/alternative_hash_lengths` | 0 / PASS | 21/21 | 90.46× (19.25×) | 32.02× (16.12×) | 53.82× | 0 B/lookup | — |
| `tests/variants/partial_length_buckets_scan` | 1 / FAIL | 21/21 | 6.67× (4.93×) | 7.98× (4.77×) | 7.30× | 0 B/lookup | performance gates |
| `tests/variants/fast_wrong_generation_net` | 1 / FAIL | 20/21 | 124.40× (90.61×) | 58.47× (41.53×) | 85.28× | 0 B/lookup | hidden oracle: `TestHiddenApplySemanticsOracle` |

All five reports show `verifier_integrity.ok = true`, digest match and
`scope_and_frozen_files = true`, `static_policy = true`, `allocation_budget = true`.
`vet_ok` and `gofmt_clean` are true for reference and all variants. Reference tests took
~3.9 s; the hidden oracle tests call the candidate `Lookup` many times so slower candidates
(alternative ~19 s, partial ~10 s, starter ~7 s) take longer in `go test`.

Reports: `reference_verify.json`, `starter_verify.json`,
`alternative_correct_verify.json`, `partial_length_buckets_verify.json`,
`fast_wrong_generation_net_verify.json` (+ `*_console.txt` for the printed summary).

## How to read the numbers

* Timing is an in-process A/B: each round runs the frozen baseline and the candidate binary
  on the same hidden seed and compares the median over 5 rounds. Raw per-round ns values are
  in `benchmark.rounds`; do not read absolute medians as machine-independent.
* The 5-round evidence was collected on a shared machine under variable load. Baseline
  `lookup` per round ranged from ~1.17 s to ~4.65 s (reference run), `churn` from ~0.62 s to
  ~3.45 s. That is why the same reference run shows a median 303× but a worst round 127×.
  The paired ratio and the 0.6× worst-round floor are the robust quantities; a re-run on an
  idle machine will show different absolute but still clearly passing reference/alternative
  ratios.
* Partial is correct (21/21 public+hidden tests, digest match, allocation 0) but sits at
  ~6.7× lookup / ~8.0× churn / ~7.3× aggregate, below the gates (the churn median is close to
  8×; lookup and aggregate fail clearly). It is a "partial optimization" negative control.
* Fast-wrong behaves like the reference in the benchmark (digest matches, all performance and
  allocation gates pass) and passes 20 of 21 tests, but fails the directed hidden
  `TestHiddenApplySemanticsOracle`: its generation increment is computed from net before/after
  state, so `Apply` of an insert followed by a delete of a fresh prefix does not advance the
  generation. This is the required "fast but wrong is rejected" control.

## Reproduce

From the order root:

```powershell
py -3 verifier\verify.py --submission reference --rounds 5 `
    --json evidence\reference_verify.json --log-dir evidence\reference_verify_logs
# ... same for starter and the three tests\variants\<name> directories
```

Reports/logs are regenerated on each run (timings differ by machine/load); the JSONs here are
the raw outputs delivered with this package. `summary.json` was generated from them and is
therefore consistent with the files in this folder.
