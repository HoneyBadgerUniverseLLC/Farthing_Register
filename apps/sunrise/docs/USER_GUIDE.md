# HB SunRise user guide

HB SunRise independently recovers, converts, exports and analyses financial data from supported Microsoft Money .mny files and .mbf backups.

1. Preserve the original file and an independent backup. Open a copy when practical.
2. Open the file in the desktop workspace. Review overview counts, skipped rows, validation findings and recovered accounts.
3. Browse or search transactions, inspect transfers and splits, and explore categories, payees and reports. Reports summarize recovered data per currency; they are not independently confirmed balances or complete investment records.
4. Export the full extraction as CSV, TSV, Honey Ledger-compatible CSV, XLSX, JSON or QIF. The desktop transaction filter supports CSV, TSV and JSON exports.
5. Compare recovered information with the source where possible. Preserve the original and document any incomplete or uncertain recovery.

The CLI supports interactive or scripted extraction; run the installed hb-sunrise binary with its help option. HB SunRise does not universally recover corrupt, encrypted or unsupported files, reconstruct investments, or infer exchange rates. See [FAQ](FAQ.md), [file format notes](MONEY_FILE_FORMAT.md) and [roadmap](ROADMAP.md).
