# Contributing to untag

Thank you for considering contributing to `untag`! All contributions, from bug reports and documentation improvements to new format handlers and platform enhancements, are welcome.

## Development Setup

Requirements:
- Go toolchain (1.22+)

```bash
git clone https://github.com/eemirhanzeyrek/untag.git
cd untag
go test ./...
go run ./cmd/untag --help
```

## Before Opening a Pull Request

Please run the exact checks that GitHub Actions CI enforces:

```bash
gofmt -l .
go vet ./...
go test -v -race ./...
go build ./cmd/untag
```

## Commit Messages

We follow [Conventional Commits](https://www.conventionalcommits.org/):
- `feat:` for new user-facing features
- `fix:` for bug fixes
- `docs:` for documentation updates
- `refactor:` for internal code improvements
- `test:` for adding or updating tests
- `chore:` for build/CI/maintenance tasks

## Where to Contribute

- **Format Handlers:** Add new lossless metadata inspectors/cleaners (e.g., HEIC, TIFF, MP4, MOV, MP3) implementing `metadata.Handler` in `internal/formats/`.
- **Platform Backends:** Improve macOS (`internal/formats/xattr_darwin.go`), Linux (`internal/formats/xattr_linux.go`), or Windows (`internal/formats/xattr_windows.go`) OS-level attribute handling.
- **TUI & UX:** Enhance layout, accessibility, risk visualization, or keyboard ergonomics in `internal/tui/model.go`.
- **CLI & Automation:** Improve batch workflows, profiles, or output formats in `internal/cli/cli.go`.
