# HB SunRise — Windows distribution acceptance

The goal is ordinary Windows 11 desktop installation for ARM64 and x64 under
Honey Badger Universe LLC, without a command prompt or toolchain. This register
defines outstanding release gates; it is not certification evidence.

## Distribution

- Candidate NSIS setup installs per user with the exact product name, desktop
  shortcut, Start menu entry and Apps > Installed apps uninstall entry. Verify
  actual links, icons, executable publisher/version metadata and payload hashes;
  unsigned QA setup is not a production download.
- Preferred consumer distribution: Microsoft Store MSIX for ARM64 and x64.
  Obtain reserved product identities and the exact Partner Center publisher
  subject before generating the manifest. Confirm desktop full-trust capability,
  target OS, visual assets and architecture; package the app payload rather
  than embedding the setup EXE. Store deployment provides the Start menu entry;
  a desktop shortcut is user-created where applicable.
- Run Windows App Certification Kit (WACK) on a supported native x64 Windows
  host against the exact applicable candidate package. SDK 10.1.26100.9457's
  signed setup manifest gates the WACK engines/native components to x86 or
  amd64; on Windows ARM64 the API-list component alone installs. Record this
  ARM64 host limitation as an unresolved qualification gate, not a pass.
  Preserve native ARM64 runtime QA and seek supported ARM64 certification
  evidence, including Store validation. Record package SHA-256, manifest
  identity, certification output and all unresolved findings. Do not substitute
  x64 emulation on ARM64 for native x64 testing.
- Microsoft Store signs MSIX on publication following certification. Do not
  claim certification, trusted signing or universal warning-free installation
  before the approved Store package is actually available and verified.
  Standalone EXE distribution requires independent trusted code signing and
  reputation qualification; never bypass SmartScreen or weaken security.

## Acceptance evidence required before release

1. Fresh exact-candidate native ARM64 and x64 CI; no failing checks and all
   skips recorded (not treated as passes). Confirm binary identity and hashes.
2. Test first launch and actual GUI actions with synthetic data on a clean
   supported Windows installation: import, edit where applicable, save,
   export, restart, keyboard/accessibility, display scaling, errors and
   recovery. Include x64 compatibility on Windows ARM64 separately.
3. Standard-user install, launch by icon and Start menu, repair/reinstall,
   upgrade, uninstall and reinstall. Confirm user data remains intact, verify
   a backup restores, and verify no orphan process or shortcut.
4. Keep the reviewed Wails financial bindings; preserve exact decimal strings through JSON, UI, exports and extraction. Verify WebView2 availability on a clean Windows 11 installation and verify the original Money file is never modified. Base Windows QA metadata on the documented 1.4.0 product version, not the internal frontend 1.0.0 version; confirm the actual release version before Store submission.
5. Check security findings, dependency licenses, offline/local-first operation,
   actual publisher identity, privacy disclosures and Store certification.
   Keep exact candidate artifacts/evidence separate from release assets.
   Publishing, enrollment, signing and upload require explicit authorization.

References: https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/msix/app-package-requirements
and https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/app-certification-process

## MSIX staging (developer-only, not customer installation)

The repository provides branded base-resolution Store logo assets and
`packaging/windows/msix/stage.py`. Pass the actual tested application payload
(the Farthing Register unpacked Electron directory or the SunRise desktop EXE),
architecture, exact assigned Partner Center name and publisher subject/display
name, actual Store version and tested Windows OS version. The stage tool refuses
existing output, architecture mismatches, and unexpected update feeds. Run
Microsoft MakeAppx against the resulting staging directory; never package the
NSIS setup EXE. A synthetic stage test only exercises manifest generation and
validation; it does not certify a package. Do not assume that MSIX uninstall
retains redirected AppData; verify real upgrade, export/restore and uninstall
behavior with synthetic data. Add any needed durable-data migration before release.

SunRise uses the existing project-owned Snap icon rendered as the Wails app icon.
Use a clean build tree to prevent reuse of a stale generated ICO. Windows version
resources use en-US (0409) so Windows Explorer and FileVersionInfo expose the
publisher and product fields; retain the CI metadata assertions.

## Automated unsigned package validation

Native Windows QA runs the staging unit tests, stages the built application with
an explicitly synthetic identity and manifest version, uses native signed SDK
MakeAppx with validation enabled, and verifies every staged file after unpacking.
The synthetic identity/version is not a Partner Center reservation or actual
release version. This tests package integrity only; no signing, installation,
artifact publication, or certification is performed by this step.
