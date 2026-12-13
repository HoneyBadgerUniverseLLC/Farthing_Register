# Repository security instructions

Follow [HBSS.md](HBSS.md) and its linked portfolio standard. Preserve existing project conventions and instructions. Apply security controls proportionately and record verification evidence; do not claim unverified guarantees.

Follow the [HB style standard](https://github.com/HoneyBadgerUniverseLLC/.github/blob/main/STYLE-STANDARD.md): straightforward code, concise READMEs, and complete documentation where needed.

## SunRise upstream ownership

HB_SunRise is the sole authoritative source for the SunRise application and its shared decoder. Do not edit apps/sunrise directly. Submit changes upstream; the scheduled SunRise synchronization imports its exact pinned Git tree and mirrors shared decoder files while retaining Ledger-specific adapters. The pin is apps/sunrise.upstream. CI verifies the snapshot and decoder parity.
