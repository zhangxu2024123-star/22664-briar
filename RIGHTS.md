# RIGHTS, SOURCES AND TRACEABILITY — order 22664 (Briar)

## Summary

All code, tests, benchmark drivers, hidden oracles, documents and logs in this deliverable were
authored from scratch for order **22664** (B6 Performance Optimization · network protocol
stack · expert) on 2026-12-28. No pre-existing repository, article, paid dataset, generated
production data, customer data or third-party asset was copied into the package.

* **Task concept, API and starter** in `starter/` and the frozen baseline in
  `verifier/baseline/`: original for this order. The domain choice (an atomic IPv4
  longest-prefix forwarding information base with transactional batches, a generation counter
  and strict prefix parsing) and every name/semantic detail are new. It is not a renamer of
  RustBucket (order 22925) or ecstore; neither bytes nor algorithms of those deliverables were
  reused as problem content. Earlier team packages were consulted only for packaging layout
  conventions (directory layout, verifier CLI/report shape, documentation structure).
* **Reference solution** in `reference/`: original path-compressed binary radix (Patricia)
  trie written for this task, with incremental insert/delete/re-compression, canonical
  prefixes, exact transaction/generation bookkeeping, allocation-free lookups and original
  differential tests (`extra_test.go`). No external library or copied algorithm source.
* **Hidden verifier/oracle tests and benchmark** in `verifier/`: original, independent
  black-box models of the documented contract (map + linear-scan oracle, own parser checks);
  only the Go standard library.
* **Solver-only release** in `solver_release/` and `../22664_briar_solver_only_v1.zip`:
  derived only from the public parts (`TASK.md`, `PROBLEM.md`, `README_FOR_SOLVER.md`,
  pristine `starter/`), with no verifier, hidden test, reference, expected output, rubric or
  attempt.
* **Evidence**: raw logs/reports produced locally by running the delivered verifier in this
  order directory. They contain machine paths and timing values, not personal data or
  credentials. No token, account, credential or private key was read or included.
* **Variants** under `tests/variants/`: original controls written for this order
  (`alternative_hash_lengths` correct-and-fast different representation;
  `partial_length_buckets_scan` correct but not fast enough;
  `fast_wrong_generation_net` fast but deliberately wrong generation semantics).

## Licences / permission

This is an original work product commissioned for the buyer of order 22664. No third-party
licence is required for any included file. The ordering party and its designees may use, copy,
modify, redistribute, and use the material for AI model training and evaluation, including
offline execution in evaluation harnesses, subject to the platform's own terms. No warranty is
made about fitness for a particular purpose; the measured evidence and its limitations are
recorded in `evidence/` and `README_HANDOFF.md`.

If any future redistribution adds external material, its source and licence must be added to
this file before release. No such material is present as delivered.

## Prohibited / excluded content

* No real production data, packet captures, customer identifiers or personal information.
* No valid credentials, API keys, tokens, cookies, or network endpoints.
* No proprietary third-party source, model weights, fonts, audio or other copyrighted assets.
* No ClawHunt/GitHub/Feishu/network content was used for this order; verification was purely
  local. No platform submission was made by this agent.
* No fabricated external model transcript or grade is included; the real WorkBuddy/GLM trial
  is pending with the user (see `attempts/README.md`).

## Traceability checklist

| Artifact | Origin | How to verify |
|---|---|---|
| `starter/*.go`, `starter/go.mod`, `starter/briar_test.go` | original for order 22664 | `SHA256SUMS.txt`; `verifier/frozen_manifest.json` |
| `starter/cmd/briarbench/main.go` | original public benchmark driver | hash in `SHA256SUMS.txt`; `verifier/public_bench_main.go` must match |
| `verifier/baseline/*.go` | frozen copy of starter implementation | `verifier/frozen_manifest.json` hashes |
| `verifier/tests/hidden_test.go` | original independent oracle tests | hash in manifest; code review |
| `verifier/bench/main.go` | original hidden benchmark driver | hash in manifest; code review |
| `verifier/verify.py` | original verifier (layout conventions from team packages) | hash in manifest; report `verifier_integrity.ok` |
| `reference/*.go`, `reference/extra_test.go` | original optimized reference | `SHA256SUMS.txt`; `evidence/reference_verify.json` |
| `tests/variants/*` | original negative/alternative controls derived from this package | `evidence/*_verify.json` |
| `evidence/*` | raw local outputs of real verifier runs | file timestamps/hashes; report JSON contains durations/timings/rounds |

No external URLs or licence-bearing material are referenced by the deliverable.
