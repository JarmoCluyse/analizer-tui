package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// View renders the entire TUI.
func (m model) View() string {
	if m.width == 0 {
		return "Initialising…"
	}

	// Heights
	filterH := 3
	levelBarH := 1
	statusH := 1
	vpH := m.height - filterH - levelBarH - statusH

	// ── Filter / search bar ────────────────────────────────────────────────
	modeLabel := "  FILTER"
	if m.inputMode == "search" && m.focus == focusFilter {
		modeLabel = "  SEARCH"
	} else if m.searchTerm != "" {
		modeLabel = "  SEARCH"
	}

	modeLabelStyled := styleStatusKey.Render(modeLabel)
	filterContent := lipgloss.JoinHorizontal(
		lipgloss.Center,
		modeLabelStyled,
		"  ",
		m.filterInput.View(),
	)
	filterBar := styleFilterBar.Width(m.width - 2).Render(filterContent)

	// ── Level toggles bar ──────────────────────────────────────────────────
	levelBar := m.renderLevelBar()

	// ── Log viewport ──────────────────────────────────────────────────────
	if !m.loaded {
		m.logView.SetContent(styleTimestamp.Render("  Loading " + m.filePath + "…"))
	}

	vpBorderStyle := styleBorder
	if m.focus == focusLog {
		vpBorderStyle = styleActiveBorder
	}

	// Inject cursor marker on the cursor line within the viewport
	cursorRow := m.cursor - m.logView.YOffset
	vpContent := injectCursorMarker(m.logView.View(), cursorRow)

	vpRendered := vpBorderStyle.
		Width(m.width - 2).
		Height(vpH - 2).
		Render(vpContent)

	// ── Status bar ─────────────────────────────────────────────────────────
	statusBar := m.renderStatusBar()

	base := lipgloss.JoinVertical(lipgloss.Left,
		filterBar,
		levelBar,
		vpRendered,
		statusBar,
	)

	// Overlay detail modal if open
	if m.focus == focusDetail && m.detailLine != nil {
		return m.renderDetailModal(base)
	}
	return base
}

// renderLevelBar renders the row of level toggle buttons.
func (m model) renderLevelBar() string {
	type badge struct {
		level LogLevel
		label string
		col   lipgloss.Color
	}
	badges := []badge{
		{LevelDebug, "DEBUG", colDebug},
		{LevelInfo, "INFO ", colInfo},
		{LevelWarn, "WARN ", colWarn},
		{LevelError, "ERROR", colError},
		{LevelFatal, "FATAL", colFatal},
	}

	var parts []string
	parts = append(parts, styleStatusVal.Render(" LEVELS "))
	for _, b := range badges {
		if m.levels[b.level] {
			style := styleLevelToggleOn.
				Background(b.col).
				Foreground(lipgloss.Color("232"))
			parts = append(parts, style.Render(" "+b.label+" "))
		} else {
			parts = append(parts, styleLevelToggleOff.Render(" "+b.label+" "))
		}
	}

	bar := lipgloss.JoinHorizontal(lipgloss.Center, parts...)
	// Pad to full width
	barWidth := lipgloss.Width(bar)
	if barWidth < m.width {
		bar += strings.Repeat(" ", m.width-barWidth)
	}

	return styleStatusBar.Width(m.width).Render(bar)
}

// renderStatusBar renders the bottom info strip.
func (m model) renderStatusBar() string {
	// File name
	fname := m.filePath
	if fname == "" {
		fname = "(no file)"
	} else {
		fname = filepath.Base(fname)
	}

	// Line count
	lineInfo := fmt.Sprintf("%s / %s",
		formatInt(len(m.filtered)),
		formatInt(len(m.allLines)),
	)

	// Search position
	searchInfo := ""
	if len(m.searchMatches) > 0 {
		searchInfo = fmt.Sprintf("  match %d/%d",
			m.searchCursor+1, len(m.searchMatches))
	} else if m.searchTerm != "" {
		searchInfo = "  no matches"
	}

	// Tail indicator
	tailStr := styleTailOn.Render(" TAIL ")
	if !m.tailing {
		tailStr = styleTailOff.Render(" TAIL ")
	}

	// Status / error message
	extra := ""
	if m.statusMsg != "" {
		extra = "  " + m.statusMsg
	}

	left := styleStatusVal.Render(" "+fname+" ") +
		styleStatusBar.Render("  "+lineInfo+searchInfo+extra)

	right := styleStatusBar.Render(keyHints()) +
		"  " + tailStr

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 0 {
		gap = 0
	}

	return styleStatusBar.Width(m.width).Render(
		left + strings.Repeat(" ", gap) + right,
	)
}

// keyHints returns the compact keybinding legend.
func keyHints() string {
	hints := []string{
		"f filter",
		"/ search",
		"n/N next/prev",
		"enter detail",
		"tab level",
		"t tail",
		"g/G top/bot",
		"q quit",
	}
	return strings.Join(hints, "  │  ")
}

func formatInt(n int) string {
	return fmt.Sprintf("%d", n)
}

// ── Detail modal ──────────────────────────────────────────────────────────────

// detailModalSize returns width × height for the modal box.
func (m model) detailModalSize() (int, int) {
	w := m.width * 3 / 4
	if w < 60 {
		w = 60
	}
	if w > m.width-4 {
		w = m.width - 4
	}
	h := m.height * 3 / 4
	if h < 20 {
		h = 20
	}
	if h > m.height-4 {
		h = m.height - 4
	}
	return w, h
}

// renderDetailModal overlays the detail modal on top of the base view.
func (m model) renderDetailModal(base string) string {
	if m.detailLine == nil {
		return base
	}

	line := m.detailLine
	modalW, modalH := m.detailModalSize()

	// ── Title bar ─────────────────────────────────────────────────────────
	levelStyle, ok := levelBadge[line.Level]
	if !ok {
		levelStyle = styleLevelToggleOff
	}
	badge := levelStyle.Render(line.Level.String())

	ts := ""
	if !line.Timestamp.IsZero() {
		ts = styleTimestamp.Render(line.Timestamp.Format("2006-01-02 15:04:05.000"))
	}

	titleLeft := lipgloss.JoinHorizontal(lipgloss.Center, badge, "  ", ts)
	titleRight := styleLevelToggleOff.Render("esc / q to close")
	titleGap := modalW - 4 - lipgloss.Width(titleLeft) - lipgloss.Width(titleRight)
	if titleGap < 0 {
		titleGap = 0
	}
	title := titleLeft + strings.Repeat(" ", titleGap) + titleRight

	// ── Scrollable content ────────────────────────────────────────────────
	inner := m.detailScroll.View()

	// ── Assemble box ──────────────────────────────────────────────────────
	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colActive).
		Padding(1, 2).
		Width(modalW - 2).
		Height(modalH - 2)

	titleDivider := styleLevelToggleOff.Render(strings.Repeat("─", modalW-4))

	box := modalStyle.Render(
		lipgloss.JoinVertical(lipgloss.Left,
			title,
			titleDivider,
			inner,
		),
	)

	// ── Centre overlay over base ─────────────────────────────────────────
	return overlayCenter(base, box, m.width, m.height, modalW, modalH)
}

// injectCursorMarker replaces the │ gutter separator on the given row (0-indexed
// within the viewport output) with a highlighted ▶ cursor indicator.
func injectCursorMarker(vpView string, cursorRow int) string {
	if vpView == "" || cursorRow < 0 {
		return vpView
	}
	lines := strings.Split(vpView, "\n")
	if cursorRow >= len(lines) {
		return vpView
	}
	marker := styleLineNumSepCursor.Render(" ▶ ")
	lines[cursorRow] = strings.Replace(lines[cursorRow], " │ ", marker, 1)
	return strings.Join(lines, "\n")
}
func overlayCenter(base, overlay string, baseW, baseH, overlayW, overlayH int) string {
	startRow := (baseH - overlayH) / 2
	startCol := (baseW - overlayW) / 2
	if startRow < 0 {
		startRow = 0
	}
	if startCol < 0 {
		startCol = 0
	}

	baseLines := strings.Split(base, "\n")
	overlayLines := strings.Split(overlay, "\n")

	for i, ol := range overlayLines {
		row := startRow + i
		if row >= len(baseLines) {
			break
		}
		// Pad base line to at least startCol
		bl := baseLines[row]
		blRunes := []rune(stripANSI(bl))
		for len(blRunes) < startCol {
			blRunes = append(blRunes, ' ')
		}
		// Rebuild: chars before overlay, then overlay line, then chars after
		before := string(blRunes[:startCol])
		olWidth := lipgloss.Width(ol)
		afterStart := startCol + olWidth
		after := ""
		if afterStart < len(blRunes) {
			after = string(blRunes[afterStart:])
		}
		baseLines[row] = before + ol + after
	}

	return strings.Join(baseLines, "\n")
}

// stripANSI removes ANSI escape codes for width calculation on raw rune slices.
func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// renderDetailContent builds the full text shown inside the detail modal.
func renderDetailContent(line LogLine) string {
	var sb strings.Builder

	sectionHeader := func(s string) string {
		return styleStatusKey.Render(" "+s+" ") + "\n"
	}
	kv := func(k, v string) string {
		return styleCLEFKey.Render(fmt.Sprintf("  %-18s", k)) +
			styleCLEFVal.Render(v) + "\n"
	}

	// ── Parsed fields ─────────────────────────────────────────────────────
	sb.WriteString(sectionHeader("PARSED"))
	if !line.Timestamp.IsZero() {
		sb.WriteString(kv("timestamp", line.Timestamp.Format(time.RFC3339Nano)))
	}
	sb.WriteString(kv("level", line.Level.String()))
	if line.Source != "" {
		sb.WriteString(kv("source", line.Source))
	}
	if line.Message != "" {
		sb.WriteString(kv("message", line.Message))
	}
	if line.EventID != "" {
		sb.WriteString(kv("event_id", line.EventID))
	}
	if line.TraceID != "" {
		sb.WriteString(kv("trace_id", line.TraceID))
	}
	if line.SpanID != "" {
		sb.WriteString(kv("span_id", line.SpanID))
	}

	// ── CLEF properties ───────────────────────────────────────────────────
	if len(line.Properties) > 0 {
		sb.WriteByte('\n')
		sb.WriteString(sectionHeader("PROPERTIES"))
		keys := make([]string, 0, len(line.Properties))
		for k := range line.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sb.WriteString(kv(k, line.Properties[k]))
		}
	}

	// ── Exception ─────────────────────────────────────────────────────────
	if line.Exception != "" {
		sb.WriteByte('\n')
		sb.WriteString(sectionHeader("EXCEPTION"))
		exLines := strings.Split(strings.ReplaceAll(line.Exception, "\r\n", "\n"), "\n")
		for _, el := range exLines {
			if el == "" {
				continue
			}
			sb.WriteString(styleCLEFException.Render("  "+el) + "\n")
		}
	}

	// ── Raw ───────────────────────────────────────────────────────────────
	sb.WriteByte('\n')
	sb.WriteString(sectionHeader("RAW"))
	// Pretty-print if JSON, else plain
	raw := line.Raw
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		var obj interface{}
		if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &obj); err == nil {
			if pretty, err := json.MarshalIndent(obj, "  ", "  "); err == nil {
				raw = "  " + string(pretty)
			}
		}
	}
	sb.WriteString(styleTimestamp.Render(raw) + "\n")

	return sb.String()
}
