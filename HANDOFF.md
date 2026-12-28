# HANDOFF quick card — order 22664 (Briar IPv4 FIB performance optimization)

**Read `README_HANDOFF.md` first for the full package map and limitations.**
This card is only the operator's shortest path.

## Deliverables

* Full internal deliverable: this folder (`b2_20261228_am/22664/`), zipped as
  `../22664_briar_v1.zip`; the sibling `../22664_briar_v1.zip.sha256.txt` holds its size and
  SHA-256 (the docs inside the zip refer to that sidecar so the zip hash stays stable).
* Clean solver-only package for an external model run:
  `../22664_briar_solver_only_v1.zip` — **22,483 bytes**, SHA-256
  `9caf3fdaaac289f56fa3702bdc5da321a912f201ea182c7fac5d7d135328dd34`.
  Root `22664_solver_only/` contains only `TASK.md`, `PROBLEM.md`, `README_FOR_SOLVER.md`
  and pristine `starter/` (public tests + public benchmark). No verifier, hidden tests,
  reference, expected outputs, rubric, attempts or caches.
* Reference: `reference/` (path-compressed binary radix trie plus `extra_test.go`).
* Verifier: `verifier/verify.py` + hidden tests/bench/baseline/manifest.
* Evidence: `evidence/*.json` and `evidence/*_verify_logs/` from real local 5-round runs;
  summary in `evidence/summary.json`; machine snapshot in `evidence/MACHINE.txt`.

## Run the official checks (Windows, from this folder)

```powershell
py -3 verifier\verify.py --submission reference --rounds 5 `
    --json evidence\reference_verify.json --log-dir evidence\reference_verify_logs
# exit 0, passed=true, all criteria true

py -3 verifier\verify.py --submission starter --rounds 5 `
    --json evidence\starter_verify.json --log-dir evidence\starter_verify_logs
# exit 1: 21 tests pass, digest match, performance gates fail (~1.2x lookup, ~1.15x churn)

py -3 verifier\verify.py --submission tests\variants\alternative_hash_lengths --rounds 5 `
    --json evidence\alternative_correct_verify.json --log-dir evidence\alternative_correct_verify_logs
# exit 0 (per-length hash maps + bitmap; different correct representation, expected)

py -3 verifier\verify.py --submission tests\variants\partial_length_buckets_scan --rounds 5 `
    --json evidence\partial_length_buckets_verify.json --log-dir evidence\partial_length_buckets_verify_logs
# exit 1: all 21 tests pass, digest/alloc pass, performance gates fail (lookup 6.67x, geomean 7.30x)

py -3 verifier\verify.py --submission tests\variants\fast_wrong_generation_net --rounds 5 `
    --json evidence\fast_wrong_generation_net_verify.json --log-dir evidence\fast_wrong_generation_net_verify_logs
# exit 1: perf/digest/alloc pass, 20/21 tests, hidden TestHiddenApplySemanticsOracle fails
```

On Linux/macOS use `python3` and `/` separators. Python 3.7+ is enough; Go 1.24.x required.
`--rounds 1` is a quick smoke; official evidence uses 5. Add `--seed <n>` to reproduce a
different hidden seed (default 2026122803); the report records the seed, thresholds, every raw
round and all medians. The shared test machine is noisy: read paired per-round ratios, not
absolute medians (see `evidence/README.md`).

## Grade the external solver result

1. Extract/receive the external workspace. Locate its module root: the directory with `go.mod`
   and the solver's `.go` files (or pass the parent if it contains `starter/`).
2. Run:
   ```powershell
   py -3 verifier\verify.py --submission <returned-module-root> --rounds 5 `
       --json evidence\external_<model>_verify.json --log-dir evidence\external_<model>_verify_logs
   ```
3. Read `report["passed"]` and `report["criteria"]`; any blocking failure ⇒ **0/100**. If it
   passes, apply `RUBRIC.md` to `report["implementation_files"]` and the candidate's tests.
   Do not alter the solver result or copy it into `reference/` or `solver_release/`.
4. Archive the untouched returned workspace/zip, the report and raw logs under
   `attempts/<model-id>/`.

**No external model trial has been performed for this order yet.** The real WorkBuddy/GLM
attempt is to be run by the user from the solver-only zip; `attempts/` currently contains only
`README.md`. Internal variants are not external model results and must not be reported as such.

## Current evidence in one line

`evidence/summary.json`: 5 internal verifier runs, **2 pass, 3 fail as designed**;
**0 external model trials**. Reference medians ~303.06× lookup, ~173.49× churn, geomean
~229.30× (worst round 127.25× / 63.14×) against the frozen starter on this machine; starter
~1.22× / ~1.15× (21/21 correctness tests pass); alternative correct (hash-by-length) passes
~90.46× / ~32.02×; partial (correct, length-bucket scan) fails perf at ~6.67× / ~7.98×;
fast-wrong passes perf ~124.40× / ~58.47× and 20/21 tests but fails the hidden generation
oracle. All numbers are internal local evidence, not an external model result.

## Caveats

* Verification was run only natively on Windows 10 with Go 1.24.2 and Python 3.7.7/3.12.5;
  no VM/Linux/Docker run was performed (`environment/Dockerfile` is untested convenience).
* **No ClawHunt/GitHub/Feishu call and no platform submission was made by this agent.** The
  solver-only zip was messaged to the lead for a real WorkBuddy/GLM trial; that external
  result is still pending. Do not claim an external model trial from the internal variants.
* Speedups are machine/load dependent; gates always A/B the frozen baseline in the same
  invocation (5 alternating rounds, median plus worst-round floor), raw samples in the reports.
  The 5-round evidence run was taken on a noisy shared machine (baseline per-round ns varied
  ~4×); paired speedups still pass with large margins.
