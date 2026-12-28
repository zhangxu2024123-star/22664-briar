# Attempts and external model trials — order 22664 (Briar)

**No external model trial has been completed for this order yet.** This folder intentionally
contains only this note; do not fabricate transcripts, grades or model outputs.

What is ready for an external trial:

* `../solver_release/` and `../22664_briar_solver_only_v1.zip` — clean solver-only package
  (TASK, PROBLEM, README_FOR_SOLVER, pristine starter with public tests and public benchmark;
  no verifier/reference/hidden tests/rubric/expected outputs).
  Zip size 22,483 bytes, SHA-256
  `9caf3fdaaac289f56fa3702bdc5da321a912f201ea182c7fac5d7d135328dd34`.
* `../verifier/verify.py` — official grading command:
  `py -3 verifier\verify.py --submission <returned-module-root> --rounds 5 --json <report> --log-dir <logs>`
  (exit 0 = PASS; report has `passed`, `criteria`, per-workload speedups, allocation and raw
  timings).

The user/lead runs the real strong-model attempt in WorkBuddy with GLM from the solver-only zip.
This agent did not run any external model and did not claim an external result.

How to file a real external attempt once the user runs one:

1. Store the untouched returned workspace or zip under `attempts/<model-id>/` together with the
   model/tool identity, prompt/solver-only zip SHA-256, start/end times and transcript.
2. Run the verifier against the returned module root; archive the raw report and logs there.
3. Record the result in an `attempt_grade.json`/README: `passed`, `criteria`, speedups,
   blocking failures, score from `RUBRIC.md`.
4. Do not claim the internal variants (`reference`, `alternative_hash_lengths`, etc.) as
   external attempts. They were authored inside this package and are not independent model
   results.

Pending: a real WorkBuddy / GLM (or other mainstream strong model) attempt and its verifier
report. The solver-only zip was handed to the lead for that purpose on 2026-12-28
(Asia/Shanghai).
