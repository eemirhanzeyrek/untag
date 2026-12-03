![untag](assets/cover.jpg)

# untag

[![CI](https://github.com/eemirhanzeyrek/untag/actions/workflows/ci.yml/badge.svg)](https://github.com/eemirhanzeyrek/untag/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/eemirhanzeyrek/untag)](https://github.com/eemirhanzeyrek/untag/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**Strip Hidden Metadata. Share Files Safely.**

`untag` is a fast, zero-dependency metadata stripper with an interactive **Terminal UI (TUI)** and scriptable **CLI** written in pure Go for **macOS, Linux, and Windows**. It inspects hidden privacy leaks—such as GPS coordinates, phone models, author names, serial numbers, PDF metadata, and OS-level download URLs (`xattr` / `Zone.Identifier`)—strips them losslessly, and verifies every output file before you share it.

---

## What It Does

`untag` combines a pure-Go lossless metadata engine, risk-classified inspection, and both interactive and automated workflows into a single portable binary:

1. **Risk-Classified Metadata Inspector**
   - Automatically scans files and classifies every discovered tag into clear privacy tiers:
     - `[HIGH]` GPS coordinates & altitude, Author, Artist, Camera Owner, Body/Lens Serial Numbers, User Comments, and OS download URLs (`kMDItemWhereFroms`, `user.xdg.origin.url`, `HostUrl`).
     - `[MED ]` Camera Make & Model, Lens Model, Software/Producer/Creator, Timestamps, and `com.apple.quarantine` flags.
     - `[LOW ]` Miscellaneous comments, titles, subjects, and keywords.
     - `[KEPT]` Structural metadata intentionally preserved under the default `safe` profile (ICC color profiles and EXIF Orientation).
2. **Pure-Go Lossless Format Engine (Zero External Dependencies)**
   - **JPEG (`.jpg`, `.jpeg`):** Strips EXIF, GPS, XMP, IPTC, and COM segments without re-encoding image pixels. Under `--profile safe`, preserves ICC color profiles and re-emits a minimal Orientation-only tag so rotated phone photos stay upright.
   - **PNG (`.png`):** Removes `eXIf`, `tEXt`, `zTXt`, `iTXt`, and `tIME` chunks losslessly while keeping color profiles intact under `--profile safe`.
   - **WebP (`.webp`):** Strips RIFF `EXIF` and `XMP ` chunks losslessly, updates `VP8X` header flags, and preserves `ICCP` color profiles under `--profile safe`.
   - **PDF (`.pdf`):** Strips Info Dictionary fields (Author, Creator, Producer, Dates, Title, Subject, Keywords), custom properties, and Catalog XMP metadata streams—without stamping tool-generated Producer tags.
   - **Office Documents (`.docx`, `.xlsx`, `.pptx`):** Strips `docProps/core.xml`, `docProps/app.xml`, and `docProps/custom.xml` (Author, Last Modified By, Company, Manager, Application, Revision, Custom properties) while keeping valid OOXML structure and document content untouched.
   - **Extended Media via Optional `exiftool` Fallback:** When `exiftool` is installed on your `PATH`, `untag` automatically unlocks **HEIC/HEIF/AVIF**, **MP4/MOV/M4V**, **TIFF/RAW (DNG, CR2, NEF, ARW)**, and **Audio (MP3, M4A, FLAC)** — while keeping core formats 100% pure Go.
   - **OS-Level Metadata (Cross-Platform):**
     - **macOS `xattr`:** Detects and removes `com.apple.metadata:kMDItemWhereFroms` and `com.apple.quarantine`.
     - **Linux `xattr`:** Detects and removes `user.xdg.origin.url`, `user.xdg.referrer.url`, and `user.*` extended attributes (leaving `security.*` / SELinux untouched).
     - **Windows NTFS `Zone.Identifier`:** Detects and removes hidden Alternate Data Streams (`HostUrl`, `ReferrerUrl`, `ZoneId`).
3. **Interactive TUI with Drag & Drop**
   - Built with **Bubble Tea** and **Lipgloss**, offering a two-pane file browser and live metadata inspector.
   - Supports dragging files or folders straight from macOS Finder, Windows Explorer, or Linux file managers into the terminal, live profile toggling (`safe` ↔ `strict`), batch selection, and Before → After verification summaries.
4. **Scriptable CLI, Atomic Safety & Verify Pass**
   - Non-destructive by default (`photo.jpg` → `photo_clean.jpg`), with opt-in `--in-place` backed by atomic temp-file replacement.
   - Processes folders concurrently with goroutines and re-inspects every cleaned file to confirm `verified clean ✓`.

---

## Installation

### Homebrew (macOS & Linux)

```bash
brew install eemirhanzeyrek/tap/untag
```

### Quick Install (`go install`)

```bash
go install github.com/eemirhanzeyrek/untag/cmd/untag@latest
```

### Pre-Built Binaries (GitHub Releases)

Download the pre-compiled single binary for your OS and architecture from the [Releases](https://github.com/eemirhanzeyrek/untag/releases) page:

| Platform | Architecture | Binary Archive |
| :--- | :--- | :--- |
| **macOS** | Apple Silicon (`arm64`) | `untag_<version>_darwin_arm64.tar.gz` |
| **macOS** | Intel (`amd64`) | `untag_<version>_darwin_amd64.tar.gz` |
| **Linux** | `amd64` / `arm64` | `untag_<version>_linux_<arch>.tar.gz` |
| **Windows** | `amd64` / `arm64` | `untag_<version>_windows_<arch>.zip` |

### Build from Source

Requires **Go 1.22+**:

```bash
git clone https://github.com/eemirhanzeyrek/untag.git
cd untag
go build -o untag ./cmd/untag
```

### macOS Finder Quick Action (Right-Click Menu)

Strip metadata from any file or folder directly in Finder (**Right-Click → Quick Actions → Strip Metadata with untag**):

```bash
chmod +x scripts/install-macos-quick-action.sh
./scripts/install-macos-quick-action.sh

# Or configure in-place mode / uninstall:
./scripts/install-macos-quick-action.sh --in-place
./scripts/install-macos-quick-action.sh --uninstall
```

---

## Usage Examples

### Interactive TUI Mode

![untag demo](demo.gif)

Run `untag` with no arguments (or pass `--tui` with specific files/directories):

```bash
# Open interactive TUI in the current directory
untag

# Open interactive TUI for a specific folder
untag --tui ~/Desktop
```

| Key | Action |
| :--- | :--- |
| `↑` / `↓` or `j` / `k` | Navigate files |
| `Space` | Toggle file selection |
| `a` | Select / deselect all files |
| `c` or `Enter` | Clean selected file(s) (or highlighted file) |
| `p` | Toggle profile (`safe` ↔ `strict`) and re-inspect |
| `i` | Toggle output mode (`safe copy` ↔ `in-place`) |
| `r` | Refresh / rescan files |
| `q` or `Ctrl+C` | Quit |

> **Tip:** While the TUI is open, drag and drop files or folders from Finder, Explorer, or your file manager directly onto your terminal window to scan them immediately.

### Command-Line (CLI) Mode

```bash
# Inspect sensitive metadata without modifying any files
untag --dry-run photo.jpg

# CI / pre-commit privacy gate (exits with code 2 if removable metadata is found)
untag --check ./assets
untag --check --json ./assets

# Create a cleaned copy (photo_clean.jpg) using the default safe profile
untag photo.jpg

# Clean multiple files or an entire folder in-place (atomic replace)
untag --in-place *.jpg *.png *.webp *.pdf *.docx
untag -i ./exports/

# Strip everything including ICC color profile and Orientation
untag --profile strict photo.jpg

# Write cleaned output to a specific path (single file)
untag -o clean_resume.pdf resume.pdf
```

#### Example `--dry-run` Output

```text
untag inspecting 1 file(s) [profile: safe]

/Users/you/Desktop/iphone_photo.jpg (JPEG, 3.4 MB) 4 removable, 2 kept
  [HIGH] [GPS]      GPS Coordinates        41.00833° N, 28.97833° E
  [HIGH] [EXIF]     Artist                 Jane Doe
  [MED ] [EXIF]     Camera Make            Apple
  [MED ] [EXIF]     Camera Model           iPhone 15 Pro
  [KEPT] [EXIF]     Orientation            6 (Rotate 90° CW)
  [KEPT] [ICC]      ICC Color Profile      548 bytes

! Run without --dry-run to strip 4 metadata tag(s).
```

#### Cleaning Profiles

| Profile | Strips Privacy Metadata (GPS, Author, Camera, Dates, XMP, PDF Info, `xattr`) | Preserves ICC Color Profile & EXIF Orientation |
| :--- | :---: | :---: |
| `safe` *(default)* | Yes | Yes |
| `strict` | Yes | No |

---

## Repository Structure

```text
untag/
├── cmd/
│   └── untag/
│       └── main.go                 # CLI flags & TUI/CLI entrypoint
├── internal/
│   ├── metadata/
│   │   ├── types.go                # Risk levels, profiles, Report & Handler interfaces
│   │   └── engine.go               # Format detection, atomic clean, verify pass & scanner
│   ├── formats/
│   │   ├── exif.go                 # Pure-Go TIFF/EXIF/GPS parser & minimal Orientation writer
│   │   ├── jpeg.go                 # Lossless JPEG segment inspector & cleaner
│   │   ├── png.go                  # Lossless PNG chunk inspector & cleaner
│   │   ├── webp.go                 # Lossless WebP RIFF chunk inspector & cleaner
│   │   ├── pdf.go                  # PDF Info Dictionary & XMP stream cleaner (pdfcpu)
│   │   ├── office.go               # OOXML (.docx, .xlsx, .pptx) metadata inspector & cleaner
│   │   ├── exiftool.go             # Optional exiftool backend (HEIC, MOV, MP4, RAW, Audio)
│   │   ├── xattr_common.go         # Shared xattr & Windows Zone.Identifier parsers
│   │   ├── xattr_darwin.go         # macOS extended attributes inspector & cleaner
│   │   ├── xattr_linux.go          # Linux user.* extended attributes inspector & cleaner
│   │   ├── xattr_windows.go        # Windows NTFS Zone.Identifier ADS inspector & cleaner
│   │   ├── xattr_other.go          # Fallback no-op handler for other platforms
│   │   ├── registry.go             # Default engine builder
│   │   └── formats_test.go         # Unit tests for JPEG, PNG, WebP, PDF, Office & ADS
│   ├── cli/
│   │   ├── cli.go                  # Non-interactive dry-run, --check, --json & batch cleaner
│   │   └── cli_test.go             # CLI --check & --json unit tests
│   └── tui/
│       ├── model.go                # Bubble Tea + Lipgloss interactive TUI & drag-and-drop
│       └── model_test.go           # Dropped-path & UTF-8 truncation unit tests
├── .github/
│   └── workflows/
│       ├── ci.yml                  # Automated Go vet & race-enabled test CI (Linux, macOS, Windows)
│       └── release.yml             # Multi-platform release, changelog notes & Homebrew tap sync
├── assets/
│   └── cover.jpg                   # Project cover banner
├── scripts/
│   └── install-macos-quick-action.sh # macOS Finder Quick Action installer & uninstaller
├── CHANGELOG.md                    # Release history (Keep a Changelog)
├── CONTRIBUTING.md                 # Contribution & PR guidelines
├── LICENSE                         # MIT License
├── README.md                       # Documentation
├── demo.gif                        # Interactive TUI demo recording
├── go.mod                          # Go module definition
└── .gitignore                      # Binary, secret, OS & IDE exclusions
```

---

## License

untag is available under the MIT license. See the [LICENSE](LICENSE) file for more info.

## Authors

[@eemirhanzeyrek](https://github.com/eemirhanzeyrek)
