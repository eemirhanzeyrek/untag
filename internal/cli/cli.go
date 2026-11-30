package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

// Config holds parsed CLI options.
type Config struct {
	Paths      []string
	InPlace    bool
	DryRun     bool
	Profile    metadata.Profile
	OutputPath string
	StripXattr bool
	ForceTUI   bool
}

var (
	styleHeader    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	styleFile      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleDim       = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	styleHigh      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	styleMedium    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	styleLow       = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	stylePreserved = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleOK        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	styleErr       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
)

// Run executes the non-interactive CLI mode (dry-run inspect or clean).
func Run(w io.Writer, eng *metadata.Engine, cfg Config) error {
	files, err := eng.ScanPaths(cfg.Paths)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		fmt.Fprintln(w, styleDim.Render("No supported files found (supported: JPEG, PNG, PDF)."))
		return nil
	}

	if cfg.OutputPath != "" && len(files) > 1 {
		return fmt.Errorf("--output can only be used with a single input file (found %d files)", len(files))
	}

	if cfg.DryRun {
		return runDryRun(w, eng, files, cfg.Profile)
	}
	return runClean(w, eng, files, cfg)
}

func runDryRun(w io.Writer, eng *metadata.Engine, files []string, profile metadata.Profile) error {
	fmt.Fprintf(w, "%s %s\n\n",
		styleHeader.Render("untag"),
		styleDim.Render(fmt.Sprintf("inspecting %d file(s) [profile: %s]", len(files), profile)),
	)

	totalRemovable := 0
	for _, f := range files {
		rep, err := eng.Inspect(f, profile)
		if err != nil {
			fmt.Fprintf(w, "%s %s: %v\n", styleErr.Render("✗"), filepath.Base(f), err)
			continue
		}
		totalRemovable += rep.RemovableCount()

		status := styleOK.Render("clean")
		if rep.RemovableCount() > 0 {
			status = fmt.Sprintf("%s removable", styleHigh.Render(fmt.Sprintf("%d", rep.RemovableCount())))
			if rep.PreservedCount() > 0 {
				status += fmt.Sprintf(", %s kept", stylePreserved.Render(fmt.Sprintf("%d", rep.PreservedCount())))
			}
		}

		fmt.Fprintf(w, "%s %s %s\n",
			styleFile.Render(rep.FilePath),
			styleDim.Render("("+rep.Format+", "+formatBytes(rep.FileSize)+")"),
			status,
		)

		for _, t := range rep.Tags {
			fmt.Fprintf(w, "  %s %-10s %-22s %s\n",
				renderRiskBadge(t.Risk),
				styleDim.Render("["+t.Source+"]"),
				t.Key,
				t.Value,
			)
		}
		fmt.Fprintln(w)
	}

	if totalRemovable == 0 {
		fmt.Fprintln(w, styleOK.Render("✓ All files are already clean."))
	} else {
		fmt.Fprintf(w, "%s Run without %s to strip %d metadata tag(s).\n",
			styleMedium.Render("!"),
			styleFile.Render("--dry-run"),
			totalRemovable,
		)
	}
	return nil
}

type cleanJobResult struct {
	path string
	res  *metadata.CleanResult
	err  error
}

func runClean(w io.Writer, eng *metadata.Engine, files []string, cfg Config) error {
	mode := "safe copy"
	if cfg.InPlace {
		mode = "in-place"
	}
	fmt.Fprintf(w, "%s %s\n\n",
		styleHeader.Render("untag"),
		styleDim.Render(fmt.Sprintf("cleaning %d file(s) [profile: %s, mode: %s]", len(files), cfg.Profile, mode)),
	)

	results := make([]cleanJobResult, len(files))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup

	for i, f := range files {
		wg.Add(1)
		go func(idx int, filePath string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			opts := metadata.CleanOptions{
				Profile:    cfg.Profile,
				InPlace:    cfg.InPlace,
				OutputPath: cfg.OutputPath,
				StripXattr: cfg.StripXattr,
			}
			res, err := eng.Clean(filePath, opts)
			results[idx] = cleanJobResult{path: filePath, res: res, err: err}
		}(i, f)
	}
	wg.Wait()

	var cleanedFiles, totalRemoved, failed int
	for _, r := range results {
		if r.err != nil {
			failed++
			fmt.Fprintf(w, "%s %s: %v\n", styleErr.Render("✗"), filepath.Base(r.path), r.err)
			continue
		}
		cleanedFiles++
		totalRemoved += r.res.RemovedCount

		verifyBadge := styleOK.Render("verified clean ✓")
		if !r.res.VerifiedClean {
			verifyBadge = styleMedium.Render(fmt.Sprintf("%d tag(s) remaining", r.res.After.RemovableCount()))
		}

		outLabel := filepath.Base(r.res.OutputPath)
		if cfg.InPlace {
			outLabel = filepath.Base(r.path) + " (in-place)"
		}

		fmt.Fprintf(w, "%s %s → %s  %s  %s\n",
			styleOK.Render("✓"),
			styleFile.Render(filepath.Base(r.path)),
			outLabel,
			styleDim.Render(fmt.Sprintf("-%d tag(s), %s → %s", r.res.RemovedCount, formatBytes(r.res.SizeBefore), formatBytes(r.res.SizeAfter))),
			verifyBadge,
		)
	}

	fmt.Fprintf(w, "\nDone: %d file(s) processed, %d metadata tag(s) removed", cleanedFiles, totalRemoved)
	if failed > 0 {
		fmt.Fprintf(w, ", %s", styleErr.Render(fmt.Sprintf("%d failed", failed)))
	}
	fmt.Fprintln(w, ".")

	if failed > 0 {
		return fmt.Errorf("%d file(s) failed to clean", failed)
	}
	return nil
}

func renderRiskBadge(r metadata.RiskLevel) string {
	switch r {
	case metadata.RiskHigh:
		return styleHigh.Render("[HIGH]")
	case metadata.RiskMedium:
		return styleMedium.Render("[MED ]")
	case metadata.RiskLow:
		return styleLow.Render("[LOW ]")
	case metadata.RiskPreserved:
		return stylePreserved.Render("[KEPT]")
	default:
		return styleDim.Render("[INFO]")
	}
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ParseProfile validates and normalizes a profile string.
func ParseProfile(raw string) (metadata.Profile, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "safe":
		return metadata.ProfileSafe, nil
	case "strict":
		return metadata.ProfileStrict, nil
	default:
		return "", fmt.Errorf("invalid profile %q (expected 'safe' or 'strict')", raw)
	}
}
