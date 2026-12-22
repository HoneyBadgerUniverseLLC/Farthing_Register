# HB SunRise — decoder and integrity review (2026-12-22)

## Candidate and ground rules

Local QA branch `qa/local-decoder-integrity-review-20261222`, based on
`2362ab9ce975f3f518f898bb170583600db13b67`. User feedback: repeated-looking
transactions and uncertain records in the real Windows app. This pass uses
synthetic fixtures only. No personal finance files, paths, balances, screenshots,
or transaction records are retained or committed. Read-only decoding remains
the rule; never infer a missing monetary value simply to reconcile totals.

## Findings addressed in this candidate

| Surface | Verified problem | Change / regression evidence |
| --- | --- | --- |
| MSISAM row traversal | Multiple live slots may describe the same relocated physical payload; original pointer test constructed a normal row rather than a literal pointer. | Resolve actual pointers, deduplicate solely by physical address within a table, count aliases. Retain identical bytes in distinct physical rows. Test alias, distinct row, deleted target, chain, cycle, cross-table rejection. |
| Catalog | Same relocated catalog payload could be visited twice. | Same physical alias rule; count each alias slot once even during repeated lookups. |
| Validation | Shared display fields were called confirmed duplicate transactions. | Match exact source amount in similarity key, label possible duplicates uncertain, preserve all distinct records. Repeated nonzero handle is a confirmed identity anomaly, not proof of a duplicate payment. Identical repeated handles produce one finding, not two. |
| Split integrity | Unsigned, rounded, filtered fragments were compared with an unsigned rounded parent. | Compare raw signed 1/10000 source amounts before filtering, with arbitrary-precision sum. An incomplete or ambiguous link/row is uncertain, never an invented total. Tests cover mixed sign, sub-cent amounts, genuine fourth-decimal mismatch and nonunique handles. |
| Split links | Conflicting mappings silently overwrote an earlier parent. | Keep unknown parent for the conflicted fragment, mark implicated parents incomplete, report invalid links, never choose a parent by order. Distinguish missing optional table from reading failure. |
| Split presentation | Every split fragment appeared standalone in the report. | Expandable grouping by exact source parent handle, no grouping by similar visible details. Source handles and signed raw amounts cross the bridge as decimal strings. Unknown parent stays separate. All fragments retained. |
| Transfer matching | Several same-day transfers with distinct exact amounts remained unresolved even in the same known currency. | Unique exact signed reciprocal amount can disambiguate only within the same known currency; conflicting memo evidence, identical candidates, and competing claims remain unknown. Keep cross-currency inference separate. Label inferred matches honestly. |
| Row accounting | Handle-less rows disappeared before skip accounting; missing amount and true zero were conflated. | Count handle-less and unreadable amount rows separately; do not assign fake IDs or amounts. |
| Exports | QIF wrote the same amount to both accounts despite a known different receiving amount. | Use recovered receiving amount. Refuse QIF or Honey Ledger CSV before writing data for unresolved known cross-currency transfers. General CSV/TSV/JSON remain available for source-side recovery. Legacy same/unknown-currency compatibility fallback remains documented and should be audited further. |
| Shared engine | Source fingerprints must match reviewed upstream content. | Regenerate the 26-file manifest, do not independently modify the downstream Ledger/Farthing Register engine. |

## Review and qualification register — not a release approval

- **Source ingress / backups:** archive regular-file and 512 MiB bounds, read-only
  opening, existing archive/backup tests reviewed. Real-file variety, malformed
  backup handling, password-protected and older Money variants still require
  independently authorized fixtures. Cancellation during initial I/O remains open.
- **Storage/layout:** row bounds, field decoding, catalog and relocation reviewed.
  Physical alias suppression proves only same-address duplication, not duplicate
  business events. Real Money allocation/free-page semantics and unusual overflow
  chains must be qualified against genuine, consented fixtures. The chain depth
  limit is 64 and unresolved pointers remain explicit.
- **Identity and metadata:** source transaction handles are retained. Account,
  category, payee and currency lookup maps can overwrite conflicting source IDs;
  name-based account selection/report grouping can conflate separate accounts.
  Resolve through stable source identities in a follow-up, with migration/export
  compatibility tests. Unknown category/payee and failed memo decoding need more
  explicit field-level diagnostics; avoid inventing names.
- **Transactions:** zero-value, investment and unsupported rows remain explicit
  exclusions rather than complete financial recovery. Test orphan receiving
  transfer rows, zero-after-rounding transfers, mixed split-transfer cases,
  transfers with identical amounts and ambiguous matches. Exact matching is a
  heuristic, not proof of economic pairing. Retained repeated handles require
  source review; do not remove by handle alone.
- **Aggregation and reporting:** per-currency exact bridge strings, BigInt ledger
  totals and history tests pass. Some legacy backend category/payee summaries
  group names without source identity. Audit chart limits, very large files,
  report filters, account-ID collisions, per-currency totals, and per-parent
  reconciliation performance. UI grouping changes only split presentation, not
  flat transaction ledger counts or compatibility export layout.
- **Export/sidecars:** CSV/TSV/JSON/XLSX, Honey Ledger CSV and QIF test suites pass.
  Existing formats are not lossless round-trip backups: generic formats omit
  some receiving-side/provenance/split metadata; QIF has no currency metadata
  and intentionally emits two account postings. Legacy fallbacks and
  consumer-specific import behavior require review and explicit strict-mode
  design. Filtered manifests and output atomicity/sidecar failure handling need
  further failure-injection tests. No source data rewritten.
- **Desktop:** frontend tests, production TypeScript/Vite build and desktop Go
  vet/race tests passed. Still need native Windows ARM64 and x64 smoke tests,
  manual accessibility, large-data responsiveness and real user workflow with
  permission. Existing running Windows build unchanged.
- **Privacy:** no private file processed for this QA. Private session, recent
  paths, error text and raw viewer need targeted privacy/failure-state tests.
  Real-file comparisons must remain local and report only consented aggregates.
- **Distribution:** not Microsoft Store certified or signed; no installer or
  publicly released artifact changed. Replicate shared engine and export
  behavior to Farthing Register only after upstream reviewed CI and downstream
  integration tests. Obtain approval for exact branch push.

## Local evidence

Mac Studio: core `go vet ./...` and `go test -race -count=1 ./...` passed;
desktop separate module `go vet ./...` and `go test -race -count=1 ./...`
passed. Frontend 9/9 Node tests, TypeScript and production Vite build passed.
`git diff --check` and regenerated source parity manifest checked.
Genuine Money file tests require `MSISAM_SAMPLE_FILE` and are not claimed.
No guarantee of all-format recovery or a complete application audit is made.


## 2026-12-22 follow-up: native CI and privacy diagnostic

The exact decoder candidate `6e93a18669cda47e603e9ae0e13cd56e718f80d4` was pushed
to the new QA branch and fast-forwarded onto `qa/windows-arm64-x64-20261222`
without a merge. [Native Windows CI run 51149408003](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/actions/runs/51149408003)
passed both native Windows ARM64 and amd64 jobs. This does not qualify the
new diagnostic follow-up or Microsoft Store certification.

The Validation workspace now has **Prepare anonymous diagnostic**. It computes
fixed-key integer counts from the current in-memory extraction. No monetary
values, source IDs, paths, filenames, hashes, dates, account/payee names,
categories, memo text, raw diagnostic samples, or errors from the file are
encoded. The user previews the counts and explicitly chooses whether to copy
and share them. There is no networking, file output or automatic sharing.
The application should be placed in Private session before opening a real
file if the user does not want the recent-files list updated. The user selects
their own file; QA used synthetic data ONLY.

Session integrity follow-up: unsuccessful opening of a new source invalidates
the previous extraction/inspection, and raw inspection verifies the source
hash against the open extraction before displaying data. Stale diagnostic
requests are rejected; the UI displays a diagnostic only for its matching
session hash (the hash is not included in the diagnostic).

Mac Studio desktop Go vet and non-cached race tests, including privacy
sentinels and stale-session/changed-source tests, passed; TypeScript and
production frontend build passed. New native CI and manual Windows GUI
acceptance remain pending for the follow-up.
