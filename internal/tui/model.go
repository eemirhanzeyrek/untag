package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

type fileItem struct {
	path     string
	selected bool
	report   *metadata.Report
	result   *metadata.CleanResult
	err      error
}

type scanCompleteMsg struct {
	items []fileItem
	err   error
}

type cleanCompleteMsg struct {
	results map[string]*metadata.CleanResult
	errs    map[string]error
}

type Model struct {
	engine     *metadata.Engine
	roots      []string
	items      []fileItem
	cursor     int
	profile    metadata.Profile
	inPlace    bool
	stripXattr bool
	busy       bool
	statusMsg  string
	width      int
	height     int
}

// Styles
var (
	colorAccent = lipgloss.Color("212")
	colorHigh   = lipgloss.Color("196")
	colorMedium = lipgloss.Color("214")
	colorLow    = lipgloss.Color("75")
	colorGreen  = lipgloss.Color("42")
	colorMuted  = lipgloss.Color("241")
	colorBorder = lipgloss.Color("238")
	colorSelect = lipgloss.Color("236")
	colorWhite  = lipgloss.Color("255")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(colorAccent).
			Padding(0, 1)

	pillSafeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(lipgloss.Color("28")).
			Padding(0, 1)

	pillWarnStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("232")).
			Background(colorMedium).
			Padding(0, 1)

	paneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	paneTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent).
			MarginBottom(1)

	selectedRowStyle = lipgloss.NewStyle().
				Background(colorSelect).
				Foreground(colorWhite).
				Bold(true)

	highStyle      = lipgloss.NewStyle().Bold(true).Foreground(colorHigh)
	mediumStyle    = lipgloss.NewStyle().Bold(true).Foreground(colorMedium)
	lowStyle       = lipgloss.NewStyle().Foreground(colorLow)
	preservedStyle = lipgloss.NewStyle().Foreground(colorGreen)
	okStyle        = lipgloss.NewStyle().Bold(true).Foreground(colorGreen)
	mutedStyle     = lipgloss.NewStyle().Foreground(colorMuted)
	helpStyle      = lipgloss.NewStyle().Foreground(colorMuted)
)

// Run launches the interactive Bubble Tea TUI.
func Run(eng *metadata.Engine, paths []string, profile metadata.Profile, inPlace bool, stripXattr bool) error {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	if profile == "" {
		profile = metadata.ProfileSafe
	}
	m := Model{
		engine:     eng,
		roots:      paths,
		profile:    profile,
		inPlace:    inPlace,
		stripXattr: stripXattr,
		busy:       true,
		statusMsg:  "Scanning files…",
		width:      100,
		height:     30,
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return m.scanCmd(m.roots)
}

func (m Model) scanCmd(paths []string) tea.Cmd {
	eng := m.engine
	profile := m.profile
	return func() tea.Msg {
		files, err := eng.ScanPaths(paths)
		if err != nil {
			return scanCompleteMsg{err: err}
		}
		items := make([]fileItem, 0, len(files))
		for _, f := range files {
			rep, inspectErr := eng.Inspect(f, profile)
			items = append(items, fileItem{
				path:   f,
				report: rep,
				err:    inspectErr,
			})
		}
		return scanCompleteMsg{items: items}
	}
}

func (m Model) cleanSelectedCmd(targets []string) tea.Cmd {
	eng := m.engine
	opts := metadata.CleanOptions{
		Profile:    m.profile,
		InPlace:    m.inPlace,
		StripXattr: m.stripXattr,
	}
	return func() tea.Msg {
		results := make(map[string]*metadata.CleanResult, len(targets))
		errs := make(map[string]error)
		for _, p := range targets {
			res, err := eng.Clean(p, opts)
			if err != nil {
				errs[p] = err
			} else {
				results[p] = res
			}
		}
		return cleanCompleteMsg{results: results, errs: errs}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case scanCompleteMsg:
		m.busy = false
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("Scan error: %v", msg.err)
			return m, nil
		}
		m.items = msg.items
		if m.cursor >= len(m.items) {
			m.cursor = max(0, len(m.items)-1)
		}
		if len(m.items) == 0 {
			m.statusMsg = "No supported files found. Drag & drop files here or press q to quit."
		} else {
			m.statusMsg = fmt.Sprintf("Loaded %d file(s). Press Space to select, c to clean.", len(m.items))
		}
		return m, nil

	case cleanCompleteMsg:
		m.busy = false
		cleaned := 0
		removed := 0
		failed := 0
		for i := range m.items {
			p := m.items[i].path
			if err, ok := msg.errs[p]; ok {
				m.items[i].err = err
				failed++
			}
			if res, ok := msg.results[p]; ok {
				m.items[i].result = res
				m.items[i].selected = false
				if m.inPlace {
					m.items[i].report = res.After
				}
				cleaned++
				removed += res.RemovedCount
			}
		}
		if failed > 0 {
			m.statusMsg = fmt.Sprintf("Cleaned %d file(s) (-%d tags), %d failed.", cleaned, removed, failed)
		} else {
			m.statusMsg = fmt.Sprintf("✓ Cleaned %d file(s), removed %d tag(s).", cleaned, removed)
		}
		return m, nil

	case tea.KeyMsg:
		// Handle drag-and-drop / bracketed paste of file paths from Finder, Explorer, or Linux file managers.
		if msg.Paste {
			dropped := parseDroppedPaths(string(msg.Runes))
			var valid []string
			for _, p := range dropped {
				if _, err := os.Stat(p); err == nil {
					valid = append(valid, p)
				}
			}
			if len(valid) > 0 {
				m.roots = append(m.roots, valid...)
				m.busy = true
				m.statusMsg = fmt.Sprintf("Scanning %d dropped path(s)…", len(valid))
				return m, m.scanCmd(m.roots)
			}
			if len(dropped) > 0 {
				m.statusMsg = "Ignored paste: no existing file or folder paths found."
			}
			return m, nil
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
		case " ":
			if len(m.items) > 0 && !m.busy {
				m.items[m.cursor].selected = !m.items[m.cursor].selected
			}
		case "a":
			if len(m.items) > 0 && !m.busy {
				allSelected := true
				for _, it := range m.items {
					if !it.selected {
						allSelected = false
						break
					}
				}
				for i := range m.items {
					m.items[i].selected = !allSelected
				}
			}
		case "p":
			if !m.busy {
				if m.profile == metadata.ProfileSafe {
					m.profile = metadata.ProfileStrict
				} else {
					m.profile = metadata.ProfileSafe
				}
				m.busy = true
				m.statusMsg = fmt.Sprintf("Switched profile to %s — re-inspecting…", strings.ToUpper(string(m.profile)))
				return m, m.scanCmd(m.roots)
			}
		case "i":
			if !m.busy {
				m.inPlace = !m.inPlace
				if m.inPlace {
					m.statusMsg = "Mode: IN-PLACE (will overwrite originals atomically)"
				} else {
					m.statusMsg = "Mode: SAFE COPY (writes *_clean files)"
				}
			}
		case "r":
			if !m.busy {
				m.busy = true
				m.statusMsg = "Rescanning…"
				return m, m.scanCmd(m.roots)
			}
		case "c", "enter":
			if len(m.items) > 0 && !m.busy {
				var targets []string
				for _, it := range m.items {
					if it.selected {
						targets = append(targets, it.path)
					}
				}
				if len(targets) == 0 {
					targets = []string{m.items[m.cursor].path}
				}
				m.busy = true
				m.statusMsg = fmt.Sprintf("Cleaning %d file(s)…", len(targets))
				return m, m.cleanSelectedCmd(targets)
			}
		}
	}
	return m, nil
}

func (m Model) View() string {
	// Header bar
	profilePill := pillSafeStyle.Render("PROFILE: SAFE")
	if m.profile == metadata.ProfileStrict {
		profilePill = pillWarnStyle.Render("PROFILE: STRICT")
	}
	modePill := pillSafeStyle.Render("MODE: SAFE COPY")
	if m.inPlace {
		modePill = pillWarnStyle.Render("MODE: IN-PLACE")
	}

	header := lipgloss.JoinHorizontal(
		lipgloss.Center,
		titleStyle.Render(" untag "),
		"  ",
		profilePill,
		" ",
		modePill,
		"  ",
		mutedStyle.Render(m.statusMsg),
	)

	// Calculate pane sizes
	bodyHeight := max(10, m.height-5)
	leftWidth := max(28, min(42, m.width/3))
	rightWidth := max(36, m.width-leftWidth-4)

	leftContent := m.renderFileList(leftWidth-4, bodyHeight-2)
	rightContent := m.renderInspector(rightWidth-4, bodyHeight-2)

	leftPane := paneStyle.Width(leftWidth).Height(bodyHeight).Render(leftContent)
	rightPane := paneStyle.Width(rightWidth).Height(bodyHeight).Render(rightContent)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)

	help := helpStyle.Render("↑/↓ navigate • space select • a all • c/enter clean • p profile • i in-place • r refresh • q quit")

	return lipgloss.JoinVertical(lipgloss.Left, header, "", body, help)
}

func (m Model) renderFileList(width, height int) string {
	var b strings.Builder
	b.WriteString(paneTitleStyle.Render(fmt.Sprintf("Files (%d)", len(m.items))))
	b.WriteString("\n")

	if len(m.items) == 0 {
		b.WriteString(mutedStyle.Render("No supported files found.\nSupported: JPEG, PNG, WebP, PDF, DOCX, XLSX, PPTX"))
		return b.String()
	}

	visibleRows := max(1, height-2)
	start := 0
	if m.cursor >= visibleRows {
		start = m.cursor - visibleRows + 1
	}
	end := min(len(m.items), start+visibleRows)

	for i := start; i < end; i++ {
		it := m.items[i]
		check := "[ ]"
		if it.selected {
			check = "[x]"
		}

		dot := okStyle.Render("✓")
		countStr := "0"
		if it.err != nil {
			dot = highStyle.Render("✗")
			countStr = "!"
		} else if it.result != nil && it.result.VerifiedClean {
			dot = okStyle.Render("✓")
			countStr = "0"
		} else if it.report != nil {
			if it.report.HighRiskCount() > 0 {
				dot = highStyle.Render("●")
			} else if it.report.RemovableCount() > 0 {
				dot = mediumStyle.Render("●")
			}
			countStr = fmt.Sprintf("%d", it.report.RemovableCount())
		}

		name := filepath.Base(it.path)
		maxName := max(8, width-12)
		name = truncateRunes(name, maxName)

		row := fmt.Sprintf("%s %s %-*s %3s", check, dot, maxName, name, countStr)
		if i == m.cursor {
			row = selectedRowStyle.Width(width).Render(row)
		}
		b.WriteString(row)
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (m Model) renderInspector(width, height int) string {
	var b strings.Builder
	b.WriteString(paneTitleStyle.Render("Metadata Inspector"))
	b.WriteString("\n")

	if len(m.items) == 0 {
		b.WriteString(mutedStyle.Render("Select a file to inspect its hidden metadata."))
		return b.String()
	}

	it := m.items[m.cursor]
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Render(filepath.Base(it.path)))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render(it.path))
	b.WriteString("\n\n")

	if it.err != nil {
		b.WriteString(highStyle.Render(fmt.Sprintf("Error: %v", it.err)))
		return b.String()
	}

	// If cleaned, show Before → After summary box first.
	if it.result != nil {
		res := it.result
		verify := okStyle.Render("✓ VERIFIED CLEAN (0 sensitive tags remaining)")
		if !res.VerifiedClean {
			verify = mediumStyle.Render(fmt.Sprintf("! %d removable tag(s) remaining", res.After.RemovableCount()))
		}
		b.WriteString(verify + "\n")
		b.WriteString(mutedStyle.Render(fmt.Sprintf(
			"Output: %s  •  Removed: %d tag(s)  •  Size: %s → %s",
			filepath.Base(res.OutputPath),
			res.RemovedCount,
			humanSize(res.SizeBefore),
			humanSize(res.SizeAfter),
		)))
		b.WriteString("\n\n")
	}

	if it.report == nil {
		return b.String()
	}

	rep := it.report
	summary := fmt.Sprintf("Format: %s  •  Size: %s  •  High: %s  •  Med: %s  •  Kept: %s",
		rep.Format,
		humanSize(rep.FileSize),
		highStyle.Render(fmt.Sprintf("%d", rep.HighRiskCount())),
		mediumStyle.Render(fmt.Sprintf("%d", rep.MediumRiskCount())),
		preservedStyle.Render(fmt.Sprintf("%d", rep.PreservedCount())),
	)
	b.WriteString(summary + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", min(width, 72))) + "\n")

	if len(rep.Tags) == 0 {
		b.WriteString("\n" + okStyle.Render("✓ No metadata tags found in this file."))
		return b.String()
	}

	maxTags := max(3, height-10)
	for i, t := range rep.Tags {
		if i >= maxTags {
			b.WriteString(mutedStyle.Render(fmt.Sprintf("… and %d more tag(s)", len(rep.Tags)-maxTags)))
			break
		}
		badge := renderTUIRiskBadge(t.Risk)
		valMax := max(12, width-38)
		val := truncateRunes(t.Value, valMax)
		fmt.Fprintf(&b, "%s %-7s %-20s %s\n",
			badge,
			mutedStyle.Render("["+t.Source+"]"),
			truncateRunes(t.Key, 20),
			val,
		)
	}

	return b.String()
}

func renderTUIRiskBadge(r metadata.RiskLevel) string {
	switch r {
	case metadata.RiskHigh:
		return highStyle.Render("[HIGH]")
	case metadata.RiskMedium:
		return mediumStyle.Render("[MED ]")
	case metadata.RiskLow:
		return lowStyle.Render("[LOW ]")
	case metadata.RiskPreserved:
		return preservedStyle.Render("[KEPT]")
	default:
		return mutedStyle.Render("[INFO]")
	}
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return string(runes[:maxLen-1]) + "…"
}

func humanSize(n int64) string {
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

// parseDroppedPaths splits file paths pasted when dragging files from Finder, Explorer, or Linux file managers.
func parseDroppedPaths(raw string) []string {
	return parseDroppedPathsForOS(raw, runtime.GOOS == "windows")
}

func parseDroppedPathsForOS(raw string, isWindows bool) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var paths []string
	var cur strings.Builder
	escaped := false
	inQuote := byte(0)

	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !isWindows && escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if !isWindows && c == '\\' && inQuote != '\'' {
			escaped = true
			continue
		}
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if c == '\'' || c == '"' {
			inQuote = c
			continue
		}
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			if cur.Len() > 0 {
				paths = append(paths, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		paths = append(paths, cur.String())
	}
	return paths
}
