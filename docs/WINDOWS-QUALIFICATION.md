# Windows ARM64 and x64 qualification

Candidate-only workflow for Farthing Register. This is not a release pipeline.

- Native hosted Windows ARM64 and Windows x64 jobs verify OS, Go and Node architecture.
- Tests run with fresh execution; any skipped real-file or optional checks remain unqualified.
- PE payload checks distinguish ARM64 (0xaa64) and x64 (0x8664).
- The compiler ZIP is SHA-256 pinned; the packaged Electron and backend PE files must match the target architecture. The packaged backend must equal the tested binary.
- No release, signing, deployment, artifact upload, or real financial data.
- A green hosted job proves its recorded compile, test and packaging checks only.
  Interactive launch, install/uninstall where applicable, WebView rendering,
  synthetic end-to-end workflows, storage recovery and Windows ARM x64 emulation
  remain separate acceptance gates on the HBU Windows lab.
- Do not call this milestone qualified until actual exact-commit Windows results
  and the interactive acceptance evidence have been recorded.
