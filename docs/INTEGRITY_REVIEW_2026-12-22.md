# Farthing Register — integrity review 2026-12-22

## Scope and status

Independent QA worktree based on `66b88ed976bd7df1c2b5e7611543d8d76bf5dce2`.
Synthetic datasets and temporary SQLite databases only. Existing Windows
installation, private data and production databases are not touched. Do not
claim comprehensive certification: this is the first defect-focused pass.

## Corrected issues

| Area | Defect and resolution |
| --- | --- |
| Shared expense input | Unchecked signed sum and float64 magnitude could admit wrapped totals or round exact values. Validate each positive share against the remaining integer magnitude, including MinInt64. Bad requests leave the existing split unchanged. |
| Shared expense reporting | Aggregate sums/net could overflow; JSON numbers beyond JS safe range would display inaccurately. Use exact big.Int sums; refuse unrepresentable component or net totals, rather than fabricate a balance. |
| Referential integrity | Missing parent transactions were treated as live; summary now explicitly rejects orphaned split references and still excludes soft-deleted parents. Settlement-only summaries avoid empty IN queries. |
| Duplicate submissions | Separate cache lookup and financial write allowed simultaneous same-session requests to race. The in-process reservation spans the financial operation, scoped to UID, operation and client session. Existing completed receipt semantics are preserved. 100 concurrent replay attempts tested. This is not durable cross-process or restart-proof idempotency. |
| Review dismissals | Same-account/type/amount findings in distinct windows shared a dismissal key, hiding unrelated groups. Versioned key hashes exact sorted transaction IDs plus bucket fields. Existing broad v1 dismissals remain stored but will not match v2 results; previously dismissed groups may reappear once. No transaction is removed. |
| Batch import | Reject negative internal tag indices before indexing. SQLite regression verifies all rows and account balances roll back when a later row is invalid. |

## Evidence

- Mac Studio code vet and full repo short Go race suite passed during this pass.
- Non-short service/storage/core/datastore/API/cmd tests passed.
- Synthetic SQLite tests prove invalid split updates preserve prior split and
  account balance, missing parent is reported, and invalid later batch row
  leaves zero transactions and unchanged balances.
- Frontend lint passed, 4 Jest suites / 384 tests passed, production Vite build
  passed (chunk-size warning remains).
- Exact candidate retest and Windows ARM64/x64 workflow required before promotion.
- No signing, Store certification, merge or release in this pass.

## Remaining deep review gates

- **Money engine**: SunRise upstream is authoritative; do not independently edit
  apps/sunrise or shared decoder files. Import the exact approved upstream
  snapshot and shared export/decoder fixes via documented synchronization,
  retain adapter behavior, qualify parity and real-world import separately.
- **Financial correctness**: check every modify/delete/move, scheduled entry,
  initial balance, refund, transfer pair, account currency change, report
  aggregation and currency conversion. Extend fuzz/property tests and
  reconciliation against independently calculated balances. API/UI exactness
  beyond safe JS integers and money rounding require whole-application review,
  not just shared expense summary. Audit stale splits following expense edits
  and concurrent split update vs transaction modification/deletion.
- **Import/export**: per-format audit (CSV/TSV/OFX/QIF/Money/Quicken and others),
  locale/decimal/timezone, duplicate heuristics vs submission idempotency,
  malformed archives, quoted formula-like data, atomic rollback, durable
  idempotency across restart and multi-instance, lossless backup and
  export/import parity. Existing session-cache expiration semantics remain.
- **Storage and backups**: recovery journal, failure injection, transaction
  snapshots, restore ownership/permissions, attachment path safety, corrupted
  backup, migration and actual restore on separately authorized copies only.
  Current tests are synthetic; no claim a personal backup was restored.
- **Security and privacy**: auth/session/access control including multi-user
  isolation and CSRF, local-only Electron routing, filesystem isolation,
  secrets and PII in logs, encryption scope, dependency/license provenance,
  offline behavior, vulnerability review with approved tools.
- **Frontend UX**: all desktop pages, keyboard/accessibility, localization,
  input validation, filters and financial report consistency, large datasets,
  error states and import review. Versioned dismissal keys can cause old
  findings to reappear intentionally; document in release notes.
- **Windows**: exact native ARM64 and x64 CI, manual installer lifecycle,
  launch/exit/uninstall/data preservation, WACK and official Store signing
  after authorization. Existing installed test builds are unchanged.

