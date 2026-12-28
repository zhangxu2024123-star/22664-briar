# ENVIRONMENT — order 22664 (Briar)

## What is required

* **Go 1.24.x** (`go.mod` says `go 1.24`). Tested locally with `go1.24.2 windows/amd64`
  (`C:\ServBay\packages\go\current\bin\go.exe`).
* **Python 3.7+** for `verifier/verify.py` (stdlib only). Tested with Python 3.7.7 (bare
  `python`) and Python 3.12.5 (`py -3`) on Windows.
* No network access, third-party Go modules, database, container or special hardware.
  The module is pure Go standard library (`module briar`).

The verifier sets `GOTOOLCHAIN=local`, `GOWORK=off`, `GO111MODULE=on`, `CGO_ENABLED=0` and
clears `GOFLAGS` for its subprocesses, so a local toolchain is used and no downloads occur.
It also sets `GOMAXPROCS=1` and `GOGC=100` for the benchmark child processes only.

## What was actually exercised for this order

| Item | Result |
|---|---|
| OS | Microsoft Windows 10 Pro 10.0.19045, Intel Core i5-10400F, 6 cores / 12 logical CPUs, 32 GB RAM |
| Go | `go version go1.24.2 windows/amd64` |
| Python | `Python 3.7.7` (bare `python`) and `Python 3.12.5` (`py -3`), same verifier script |
| Compiler mode | `CGO_ENABLED=0`, pure Go |
| Verification | native Windows; final 5-round reports for 5 variants, see `evidence/` |
| Linux VM / Docker | **not run** for this order (no Docker or Linux run claim is made) |

`evidence/MACHINE.txt` is the machine snapshot. All verification was local; no platform
submission, external network call, external model trial or purchase was made by this agent.
The real strong-model attempt is being run separately by the user in WorkBuddy with GLM
(pending; see `attempts/README.md`).

## Exact commands

From this order directory (`b2_20261228_am/22664`):

```powershell
# required public checks in a solver workspace (or in starter/)
cd starter
go test -count=1 ./...
go run ./cmd/briarbench -workload all -seed 2026122801

# full official verifier
cd ..
py -3 verifier\verify.py --submission reference --rounds 5 `
    --json evidence\reference_verify.json --log-dir evidence\reference_verify_logs
# exit 0 = PASS; starter/reference/alternative_correct should be 0/1 as in evidence/summary.json

# negative controls
py -3 verifier\verify.py --submission starter --rounds 5 `
    --json evidence\starter_verify.json --log-dir evidence\starter_verify_logs
py -3 verifier\verify.py --submission tests\variants\partial_length_buckets_scan --rounds 5 `
    --json evidence\partial_length_buckets_verify.json --log-dir evidence\partial_length_buckets_verify_logs
py -3 verifier\verify.py --submission tests\variants\fast_wrong_generation_net --rounds 5 `
    --json evidence\fast_wrong_generation_net_verify.json --log-dir evidence\fast_wrong_generation_net_verify_logs

# different-correct-representation control
py -3 verifier\verify.py --submission tests\variants\alternative_hash_lengths --rounds 5 `
    --json evidence\alternative_correct_verify.json --log-dir evidence\alternative_correct_verify_logs
```

On Linux/macOS replace `py -3` with `python3` and backslashes with `/`. `--rounds 1` works for
a quick smoke but official evidence uses 5. A full 5-round run took roughly 1–3 minutes per
variant on the shared test machine; the slow starter baseline dominates.

## Resource/time expectations

On an idle machine a single hidden benchmark run (`-workload all`) of the frozen baseline is
about 1.2 s for `lookup` and 0.7 s for `churn`; the evidence 5-round runs were taken on a
shared machine with varying load, so baseline rounds ranged from ~0.6 s to ~4.6 s per workload.
The verifier always re-times the frozen baseline in the same invocation and compares paired
rounds. Candidate runs are ~8–12 ms per workload (reference) or ~20–45 ms (alternative
hash-by-length); the adaptive repetition count keeps their averages above the timer noise
floor (in the delivered evidence the candidate probe was already above 8 ms, so
`candidate_reps = 1`).

`go test` on the fresh module (11 public + 10 hidden top-level tests, including fuzz-seed
subtests) took ~4–7 s for the reference/starter and ~10–20 s for the slower alternative and
partial variants; the hidden oracle tests call the candidate's `Lookup` many thousands of
times, so a slower correct candidate is expected to spend more test time. The test timeout is
240 s. There is no sleep or wall-clock dependence in the library code; all inputs are logical
integers and data slices.

## Optional Dockerfile

`environment/Dockerfile` is a convenience recipe (`golang:1.24-bookworm` + `python3`). It was
**not built or run** here because Docker was not available on the finishing machine; native
Windows is the evidence-producing environment. A host with Docker can use:

```sh
docker build -t briar22664 -f environment/Dockerfile .
docker run --rm -v "$PWD":/work -w /work briar22664 \
  python3 verifier/verify.py --submission reference --rounds 5 --json /tmp/ref.json
```

The verifier itself never needs Docker or the internet.

## File hygiene

The final zip must contain no Go build cache, `__pycache__`, temporary reports, compiled
`.exe` or logs outside `evidence/`. `SHA256SUMS.txt` lists all delivered files with relative
paths. Raw verifier logs retain absolute temp module paths from the run; those are ephemeral
and not needed to reproduce, because the report includes the seed, thresholds and every
sampled timing. `evidence/summary.json` is generated from the five report JSONs.
