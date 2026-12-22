# SunRise synchronization

HB SunRise is the authoritative application source. Farthing Register includes its exact tracked Git tree at apps/sunrise; the upstream commit is recorded in apps/sunrise.upstream. The shared Go decoder and reviewed manifest are mirrored into Ledger, excluding Ledger-specific adapters.

The scheduled workflow runs twice an hour and can also be run manually. It imports only a successful upstream main CI commit. Both Ledger CI and SunRise CI must pass on the exact candidate before a normal fast-forward push to main. Concurrent changes, failed tests or a branch protection rule prevent promotion. Failed candidates remain available under automation/sunrise-sync-* for investigation. No personal access token or cross-repository write credential is required.

Development starts in HB_SunRise. Update its decoder manifest when shared source changes. Do not edit the vendored application independently. Verify locally with scripts/sync-sunrise.sh verify. To prepare a manual update on a clean branch, use scripts/sync-sunrise.sh update UPSTREAM_SHA, commit, and run both CI workflows before merging.

Release versions remain independently packaged but should identify the pinned upstream SHA. A successful source synchronization is not a substitute for native installer, genuine Money database or interactive desktop qualification.
