# Shared Money engine compatibility

The shared Go decoder and its tests are mirrored between HB SunRise and Honey Ledger.
The checked-in manifest fingerprints every Go file in the shared decoder tree,
normalizing only line endings and the two module import prefixes. Five Ledger-specific
adapter files are explicitly excluded. New shared files are detected automatically.

## Coordinated changes

1. Make and test changes in HB SunRise, the authoritative upstream.
2. Run `go test -race ./pkg/converters/msmoney/...` and regenerate the reviewed manifest with `python3 scripts/check-money-engine.py --update`.
3. Merge only after upstream CI passes. Honey Ledger imports the pinned application tree and shared engine, retaining its own importer adapters; downstream CI must pass before promotion.
4. Investigate persistent parity failures; never update just the fingerprint to conceal divergence.


The fingerprint is a source parity check, not a proof of financial correctness.
Synthetic fixtures, genuine Money files, and balance reconciliation are still
required. Never commit private financial fixtures or use them in public CI.
Set MSISAM_SAMPLE_FILE locally for real-file tests. Unsupported historical formats,
investment data and protected files remain subject to documented limitations.
