package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/eemirhanzeyrek/untag/internal/cli"
	"github.com/eemirhanzeyrek/untag/internal/formats"
	"github.com/eemirhanzeyrek/untag/internal/tui"
)

var version = "0.4.0"

func main() {
	var (
		inPlace    bool
		dryRun     bool
		checkMode  bool
		jsonOut    bool
		profileRaw string
		outputPath string
		noXattr    bool
		forceTUI   bool
		showVer    bool
	)

	flag.BoolVar(&inPlace, "in-place", false, "Overwrite original files in place (atomic replace)")
	flag.BoolVar(&inPlace, "i", false, "Shorthand for --in-place")
	flag.BoolVar(&dryRun, "dry-run", false, "Inspect metadata without modifying any files")
	flag.BoolVar(&dryRun, "n", false, "Shorthand for --dry-run")
	flag.BoolVar(&checkMode, "check", false, "Inspect files and exit with code 2 if removable metadata is found (CI / pre-commit)")
	flag.BoolVar(&jsonOut, "json", false, "Output structured JSON (works with inspect, --check, and clean)")
	flag.StringVar(&profileRaw, "profile", "safe", "Cleaning profile: 'safe' (keeps ICC & Orientation) or 'strict'")
	flag.StringVar(&profileRaw, "p", "safe", "Shorthand for --profile")
	flag.StringVar(&outputPath, "output", "", "Custom output file path (single file only)")
	flag.StringVar(&outputPath, "o", "", "Shorthand for --output")
	flag.BoolVar(&noXattr, "no-xattr", false, "Skip stripping OS extended attributes (macOS/Linux xattr, Windows Zone.Identifier)")
	flag.BoolVar(&forceTUI, "tui", false, "Launch interactive TUI mode")
	flag.BoolVar(&showVer, "version", false, "Print untag version")
	flag.BoolVar(&showVer, "v", false, "Shorthand for --version")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `untag v%s — Fast, privacy-first metadata stripper (TUI + CLI)

Usage:
  untag                         Launch interactive TUI in current directory
  untag [flags] <files/dirs>    Clean or inspect files from the command line
  untag --tui <files/dirs>      Launch interactive TUI for specific files/dirs

Supported formats:
  Pure Go (zero dependencies): JPEG, PNG, WebP, PDF, DOCX, XLSX, PPTX + OS xattr / Zone.Identifier
  Optional (when exiftool is on PATH): HEIC, HEIF, AVIF, MP4, MOV, M4V, TIFF, RAW, MP3, M4A, FLAC

Flags:
`, version)
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
Examples:
  untag                                # Open interactive TUI
  untag --dry-run photo.jpg            # Inspect sensitive metadata without modifying
  untag --check --json ./assets        # CI / pre-commit gate (exits 2 if metadata found)
  untag photo.jpg                      # Create photo_clean.jpg (safe copy)
  untag -i *.jpg *.webp *.docx         # Strip metadata in-place
  untag --profile strict document.pdf
`)
	}

	flag.Parse()

	if showVer {
		fmt.Printf("untag v%s\n", version)
		return
	}

	profile, err := cli.ParseProfile(profileRaw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	eng := formats.DefaultEngine()
	args := flag.Args()

	// Launch TUI when no arguments are given or --tui is explicitly requested.
	if forceTUI || len(args) == 0 {
		if err := tui.Run(eng, args, profile, inPlace, !noXattr); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	cfg := cli.Config{
		Paths:      args,
		InPlace:    inPlace,
		DryRun:     dryRun,
		Check:      checkMode,
		JSON:       jsonOut,
		Profile:    profile,
		OutputPath: outputPath,
		StripXattr: !noXattr,
	}

	if err := cli.Run(os.Stdout, eng, cfg); err != nil {
		if errors.Is(err, cli.ErrMetadataFound) {
			os.Exit(2)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
