# HB SunRise roadmap

Independent offline financial data recovery, conversion, export and imported-data analysis. Source inspection December 22, 2026; no new runtime qualification is implied.

## Current implementation
- Supported Money file and backup decoding: [decoder](../pkg/converters/msmoney/).
- Six fixed export formats: [format registry](../pkg/converters/export/registry.go).
- Desktop reports, search, validation, raw inspection, filtered exports and transaction views: [desktop UI](../desktop/frontend/src/App.tsx).
- Scripted extraction: [CLI](../cmd/hb-sunrise/main.go).

## Planned priorities
1. Recovery accuracy, structured skipped-record diagnostics, and bounded parsing of malformed data.
2. Export fidelity, precision and compatibility across existing formats; retain existing format identifiers and behavior.
3. Clearer distinction between recovered records, inferred matches and calculated reports; improve provenance and validation usability.
4. Evaluate additional input formats (QIF, OFX/QFX and CSV) as independently verified enhancements. No claim of current support or universal conversion.
5. Extend real-file and synthetic regression coverage without using private financial records without separate permission.

The app must remain offline, read-only with respect to source files, and GPL-licensed. No promise of password bypass, source-file repair, full investment reconstruction or cross-currency aggregation. Candidate improvements are qualified separately; no release is authorized by this roadmap.
