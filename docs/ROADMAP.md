# Farthing Register roadmap

Product focus: independent everyday personal finance; import is optional and never a guarantee of migration fidelity. This source review is dated December 22, 2026; it is not new runtime qualification.

## Current source
- Account, income, expense, transfer and adjustment management: [transaction model](../pkg/models/transaction.go).
- Supported import formats: [converter registry](../pkg/converters/transaction_data_converters.go). Preview and batch save are available; no ledger-wide import deduplication.
- Duplicate submission protection and heuristic review: [import handler](../pkg/api/transactions.go), [Transaction Review](../pkg/services/transaction_review.go).
- Microsoft Money extraction has limitations; investment activity is not reconstructed. [User guide](USER_GUIDE.md).
- Local storage, backups, reports and reconciliation statements: [user guide](USER_GUIDE.md), [security policy](../SECURITY.md).

## Planned priorities
1. Import duplicate review with explicit keep/skip choices; never silently remove transactions.
2. Surface skipped-record reasons, strengthen transfer and import review, and add a durable import-batch undo workflow.
3. Clean-start reconciliation and optional statement matching.
4. Independently verified ongoing investment accounting, including securities, holdings, lots, corporate actions and precision. Do not claim this functionality before qualification.
5. Preserve daily ledger reliability and shared decoder parity with HB SunRise.

Existing candidate branches have additional fixes under separate qualification. No release or investment-accounting completion is implied by this roadmap.
