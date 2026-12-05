# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.4.2] - 2026-12-05

### Fixed
- Validated pasted/dropped paths with `os.Stat` in TUI before adding them to the scan list, preventing accidental text pastes from breaking subsequent refreshes or profile toggles.
- Preserved the target file extension on temporary output files (`.untag-*<ext>`) for full compatibility with `exiftool`, `pdfcpu`, and Windows handlers.
- Scoped `exiftool` `-ICC_Profile` and `-Orientation` preservation flags strictly to image formats (skipping video/audio files).

## [0.4.1] - 2026-11-30

### Fixed
- Fixed `exiftool` backend failure caused by pre-created empty temporary files (`exiftool -o` refuses to overwrite existing files).
- Hardened Office (`.docx`, `.xlsx`, `.pptx`) ZIP writer by using clean `zip.FileHeader` entries for stripped XML properties and raw lossless `zw.Copy` for untouched document entries.

## [0.4.0] - 2026-11-30

### Added
- **Optional `exiftool` Backend (`internal/formats/exiftool.go`):** Automatically enables risk-classified inspection and cleaning for **HEIC/HEIF/AVIF**, **MP4/MOV/M4V**, **TIFF/RAW** (`DNG`, `CR2`, `NEF`, `ARW`), and **Audio** (`MP3`, `M4A`, `FLAC`) whenever `exiftool` is available on `PATH`, while keeping all core formats 100% pure Go with zero dependencies.
- **macOS Finder Quick Action Installer (`scripts/install-macos-quick-action.sh`):** One-command installer for right-click metadata stripping in Finder (**Quick Actions → Strip Metadata with untag**), supporting `--in-place` and `--uninstall`.
- **Automated Release Pipeline:** Release workflow now auto-extracts release notes from `CHANGELOG.md` and automatically bumps `eemirhanzeyrek/homebrew-tap` on every new `v*` tag.

## [0.3.0] - 2026-11-30

### Added
- **WebP (`.webp`) support:** Pure-Go lossless RIFF chunk inspector & stripper removing `EXIF` and `XMP ` chunks, updating `VP8X` extended header flags, and preserving `ICCP` color profiles under `--profile safe`.
- **Office (`.docx`, `.xlsx`, `.pptx`) support:** Pure-Go OOXML inspector & stripper clearing `docProps/core.xml`, `docProps/app.xml`, and `docProps/custom.xml` (Author, Last Modified By, Company, Manager, Application, Revision, custom properties) while preserving document integrity.
- **CLI Automation (`--json` & `--check`):**
  - `--json` outputs structured JSON for inspect, check, and clean operations.
  - `--check` runs as a non-destructive privacy gate (exits with code `2` if removable metadata is found) for CI pipelines and Git pre-commit hooks.

## [0.2.1] - 2026-11-30

### Added
- Added `CONTRIBUTING.md` with development setup, CI checks, Conventional Commits, and contribution areas.
- Automatic parent directory creation when specifying a custom `--output` path.

### Fixed
- Fixed PDF XMP Metadata stream removal by ensuring `ValidateContext` runs before clearing `RootDict["Metadata"]` during cleaning.
- Fixed multi-byte UTF-8 truncation in EXIF/TUI rendering by switching from byte slicing to rune-safe truncation.
- Hardened EXIF IFD and PNG chunk parsers against integer overflow on malformed input files.
- Updated Windows CI build step to emit a native `.exe` binary cleanly.

## [0.2.0] - 2026-11-30

### Added
- Native **Linux `xattr`** support (`internal/formats/xattr_linux.go`): detects and removes `user.xdg.origin.url`, `user.xdg.referrer.url`, and `user.*` attributes while safely ignoring `security.*` / SELinux namespaces.
- Native **Windows NTFS `Zone.Identifier`** Alternate Data Stream support (`internal/formats/xattr_windows.go`): detects and removes `HostUrl`, `ReferrerUrl`, and `ZoneId` streams from downloaded files.
- Cross-platform TUI drag-and-drop path parsing supporting both Unix shell-escaped paths and Windows paths (`C:\...`).
- Added `windows-latest` to the GitHub Actions CI matrix and `windows/arm64` to the Release workflow.

## [0.1.0] - 2026-11-30

### Added
- Pure-Go metadata inspection, cleaning, and post-clean verification engine (`internal/metadata`).
- Lossless **JPEG** metadata stripper removing EXIF, GPS, XMP, IPTC, and COM segments while preserving ICC color profiles and EXIF Orientation under the `safe` profile.
- Lossless **PNG** metadata stripper removing `eXIf`, `tEXt`, `zTXt`, `iTXt`, and `tIME` chunks.
- **PDF** metadata stripper clearing Info Dictionary fields, custom properties, and Catalog XMP metadata streams without injecting tool Producer tags.
- **macOS `xattr`** detection and removal (`com.apple.metadata:kMDItemWhereFroms`, `com.apple.quarantine`, etc.).
- Risk-classified inspection (`HIGH`, `MEDIUM`, `LOW`, `KEPT`) and `safe` / `strict` cleaning profiles.
- Interactive **Bubble Tea + Lipgloss TUI** with split file browser, live metadata inspector, Before → After verification summary, and macOS Finder drag-and-drop support.
- Scriptable **CLI mode** with `--dry-run`, `--in-place`, `--profile`, `--output`, `--no-xattr`, `--tui`, and concurrent batch processing.
- GitHub Actions CI (`ci.yml`) and multi-platform Release (`release.yml`) workflows.
