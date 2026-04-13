package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	// ── Window resize ──────────────────────────────────────────────────────
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeViewport()

	// ── New lines from watcher ─────────────────────────────────────────────
	case newLinesMsg:
		if len(msg.lines) > 0 {
			m.allLines = append(m.allLines, msg.lines...)
			m.refilter()
		}
		m.loaded = true
		// Re-queue watcher for continued tailing
		cmds = append(cmds, WatchFile(m.filePath, m.tailing))

	// ── Watcher error ──────────────────────────────────────────────────────
	case watchErrMsg:
		m.statusMsg = "⚠ " + msg.err.Error()
		// Retry after a moment
		cmds = append(cmds, WatchFile(m.filePath, m.tailing))

	// ── Debounce tick ─────────────────────────────────────────────────────
	case debounceMsg:
		if msg.seq == m.debounceSeq {
			if m.inputMode == "filter" {
				m.refilter()
			} else {
				m.searchTerm = m.filterInput.Value()
				m.updateSearch()
				m.refreshContent()
			}
		}

	// ── Keyboard ───────────────────────────────────────────────────────────
	case tea.KeyMsg:
		// Detail modal absorbs all keys while open
		if m.focus == focusDetail {
			switch msg.String() {
			case "esc", "q", "enter":
				m.focus = focusLog
				m.detailLine = nil
			default:
				var cmd tea.Cmd
				m.detailScroll, cmd = m.detailScroll.Update(msg)
				cmds = append(cmds, cmd)
			}
			return m, tea.Batch(cmds...)
		}

		// Global shortcuts (always active)
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit

		case "q":
			// Only quit if not typing in input
			if m.focus != focusFilter {
				return m, tea.Quit
			}

		case "tab", "shift+tab":
			m = m.cycleLevel(msg.String() == "shift+tab")
			return m, nil

		case "t":
			if m.focus != focusFilter {
				m.tailing = !m.tailing
				if m.tailing {
					m.logView.GotoBottom()
					cmds = append(cmds, WatchFile(m.filePath, true))
				}
				return m, tea.Batch(cmds...)
			}

		case "/":
			if m.focus != focusFilter {
				// Enter search mode
				m.focus = focusFilter
				m.inputMode = "search"
				m.filterInput.Placeholder = "search…"
				m.filterInput.SetValue(m.searchTerm)
				m.filterInput.CursorEnd()
				cmds = append(cmds, m.filterInput.Focus())
				return m, tea.Batch(cmds...)
			}

		case "f", "ctrl+f":
			if m.focus != focusFilter {
				// Enter filter mode
				m.focus = focusFilter
				m.inputMode = "filter"
				m.filterInput.Placeholder = "filter…  (regex supported)"
				m.filterInput.SetValue(getFilterText(&m))
				m.filterInput.CursorEnd()
				cmds = append(cmds, m.filterInput.Focus())
				return m, tea.Batch(cmds...)
			}

		case "esc":
			if m.focus == focusFilter {
				m.focus = focusLog
				m.filterInput.Blur()
				// On esc: clear search highlights but keep filter
				if m.inputMode == "search" {
					m.searchTerm = ""
					m.searchMatches = nil
					m.searchCursor = 0
					m.matchRe = buildMatchRe(getFilterText(&m))
					m.refreshContent()
				}
			} else {
				// Clear filter
				m.matchRe = nil
				m.searchTerm = ""
				m.searchMatches = nil
				m.filterInput.SetValue("")
				m.refilter()
			}
			return m, nil

		case "enter":
			if m.focus == focusFilter {
				if m.inputMode == "search" {
					m.searchTerm = m.filterInput.Value()
					m.updateSearch()
					m.navigateSearch(+1)
				}
				m.focus = focusLog
				m.filterInput.Blur()
			} else {
				// Open detail modal for the line currently at top of viewport
				m.openDetail()
			}
			return m, nil

		case "n":
			if m.focus != focusFilter && len(m.searchMatches) > 0 {
				m.navigateSearch(+1)
				m.refreshContent()
			}
		case "N":
			if m.focus != focusFilter && len(m.searchMatches) > 0 {
				m.navigateSearch(-1)
				m.refreshContent()
			}

		case "j", "down":
			if m.focus != focusFilter {
				m.tailing = false
				m.moveCursor(+1)
			}
		case "k", "up":
			if m.focus != focusFilter {
				m.tailing = false
				m.moveCursor(-1)
			}

		case "G":
			if m.focus != focusFilter {
				m.tailing = true
				m.cursor = max(0, len(m.filtered)-1)
				m.scrollToCursor()
			}
		case "g":
			if m.focus != focusFilter {
				m.tailing = false
				m.cursor = 0
				m.scrollToCursor()
			}
		}

	// ── Mouse ──────────────────────────────────────────────────────────────
	case tea.MouseMsg:
		if m.focus == focusDetail {
			var cmd tea.Cmd
			m.detailScroll, cmd = m.detailScroll.Update(msg)
			cmds = append(cmds, cmd)
			return m, tea.Batch(cmds...)
		}
		if msg.Action == tea.MouseActionPress && m.focus != focusFilter {
			var cmd tea.Cmd
			m.logView, cmd = m.logView.Update(msg)
			cmds = append(cmds, cmd)
			return m, tea.Batch(cmds...)
		}
	}

	// ── Delegate to focused component ──────────────────────────────────────
	if m.focus == focusFilter {
		prev := m.filterInput.Value()
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		cmds = append(cmds, cmd)

		cur := m.filterInput.Value()
		if cur != prev {
			// Debounce: increment sequence and schedule a tick; the expensive
			// render only fires when the tick arrives and seq still matches.
			m.debounceSeq++
			seq := m.debounceSeq
			cmds = append(cmds, tea.Tick(150*time.Millisecond, func(_ time.Time) tea.Msg {
				return debounceMsg{seq: seq}
			}))
		}
	} else {
		var cmd tea.Cmd
		m.logView, cmd = m.logView.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func getFilterText(m *model) string {
	if m.inputMode == "filter" {
		return m.filterInput.Value()
	}
	// In search mode the filter text is whatever was last committed
	return ""
}

// refilter re-applies text + level filters and refreshes the viewport.
func (m *model) refilter() {
	filterText := m.filterInput.Value()
	if m.inputMode != "filter" {
		filterText = ""
	}
	m.filtered, m.matchRe = FilterLines(m.allLines, filterText, m.levels)

	// Rebuild search matches against new filtered set
	if m.searchTerm != "" {
		re := buildMatchRe(m.searchTerm)
		m.searchMatches = SearchMatches(m.filtered, re)
		// clamp cursor
		if m.searchCursor >= len(m.searchMatches) {
			m.searchCursor = 0
		}
	} else {
		m.searchMatches = nil
	}

	m.refreshContent()
}

// refreshContent re-renders all lines into the viewport.
func (m *model) refreshContent() {
	currentLine := -1
	if len(m.searchMatches) > 0 && m.searchCursor < len(m.searchMatches) {
		currentLine = m.searchMatches[m.searchCursor]
	}

	searchRe := buildMatchRe(m.searchTerm)
	displayRe := searchRe
	if displayRe == nil {
		displayRe = m.matchRe
	}

	content := RenderAllLines(m.filtered, displayRe, currentLine)
	m.logView.SetContent(content)

	m.clampCursor()
	if m.tailing {
		m.cursor = max(0, len(m.filtered)-1)
		m.logView.GotoBottom()
	} else {
		m.scrollToCursor()
	}
}

// resizeViewport recalculates the viewport's dimensions.
func (m *model) resizeViewport() {
	filterH := 3 // border + 1 line + padding
	statusH := 1
	levelBarH := 1
	available := m.height - filterH - statusH - levelBarH

	m.logView.Width = m.width - 2    // -2 for border chars
	m.logView.Height = available - 2 // -2 for border
	if m.logView.Height < 1 {
		m.logView.Height = 1
	}

	m.filterInput.Width = m.width - 6
}

// updateSearch compiles the search term and finds all matches.
func (m *model) updateSearch() {
	if m.searchTerm == "" {
		m.searchMatches = nil
		m.searchCursor = 0
		return
	}
	re := buildMatchRe(m.searchTerm)
	m.searchMatches = SearchMatches(m.filtered, re)
	m.searchCursor = 0
}

// navigateSearch moves the search cursor by delta (+1 forward, -1 back).
func (m *model) navigateSearch(delta int) {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchCursor = (m.searchCursor + delta + len(m.searchMatches)) % len(m.searchMatches)
	m.cursor = m.searchMatches[m.searchCursor]
	m.scrollToCursor()
}

// cycleLevel toggles level visibility. Tab cycles forward, shift+tab backward.
func (m model) cycleLevel(reverse bool) model {
	levels := []LogLevel{LevelDebug, LevelInfo, LevelWarn, LevelError, LevelFatal}

	allOn := true
	for _, lv := range levels {
		if !m.levels[lv] {
			allOn = false
			break
		}
	}

	if allOn {
		// Turn everything off except the first (or last) level
		for _, lv := range levels {
			m.levels[lv] = false
		}
		if reverse {
			m.levels[LevelFatal] = true
		} else {
			m.levels[LevelDebug] = true
		}
		m.refilter()
		return m
	}

	// Find which is currently the sole-on level and cycle
	cur := -1
	for i, lv := range levels {
		if m.levels[lv] {
			cur = i
			break
		}
	}

	if cur == -1 {
		// None on: turn all on
		m.levels = defaultLevels()
		m.refilter()
		return m
	}

	// Turn off current, turn on next
	m.levels[levels[cur]] = false
	next := (cur + 1 + len(levels)) % len(levels)
	if reverse {
		next = (cur - 1 + len(levels)) % len(levels)
	}
	m.levels[levels[next]] = true

	// If we've cycled all the way through, turn all back on
	allOff := true
	for _, lv := range levels {
		if m.levels[lv] {
			allOff = false
			break
		}
	}
	if allOff {
		m.levels = defaultLevels()
	}

	m.refilter()
	return m
}

func buildMatchRe(term string) *regexp.Regexp {

	if strings.TrimSpace(term) == "" {
		return nil
	}
	re, err := regexp.Compile("(?i)" + term)
	if err != nil {
		// Fall back to literal
		re, _ = regexp.Compile("(?i)" + regexp.QuoteMeta(term))
	}
	return re
}

// pluralise is a small helper for status bar text.
func pluralise(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Ensure viewport/textinput update funcs are available
var _ = textinput.Blink
var _ = viewport.New

// openDetail opens the detail modal for the currently selected cursor line.
func (m *model) openDetail() {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return
	}
	line := m.filtered[m.cursor]
	m.detailLine = &line
	content := renderDetailContent(line)
	modalW, modalH := m.detailModalSize()
	m.detailScroll.Width = modalW - 4
	m.detailScroll.Height = modalH - 6
	m.detailScroll.SetContent(content)
	m.detailScroll.GotoTop()
	m.focus = focusDetail
}

// moveCursor moves the cursor by delta within filtered[], then scrolls viewport.
func (m *model) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	m.scrollToCursor()
}

// scrollToCursor implements nvim-style scrolloff=8:
// the cursor moves freely within the viewport; once it gets within 8 lines of
// an edge AND the viewport can still scroll that direction, the viewport scrolls
// one line to maintain the gap. At the absolute start/end of the file the
// cursor continues to the first/last line without further scrolling.
func (m *model) scrollToCursor() {
	const scrolloff = 8

	h := m.logView.Height
	if h <= 0 {
		h = 1
	}

	offset := m.logView.YOffset

	// ── Scroll up if cursor is within scrolloff of the top AND viewport can scroll up
	if offset > 0 && m.cursor-offset < scrolloff {
		newOffset := m.cursor - scrolloff
		if newOffset < 0 {
			newOffset = 0
		}
		m.logView.SetYOffset(newOffset)
		return
	}

	// ── Scroll down if cursor is within scrolloff of the bottom AND viewport can scroll down
	if m.cursor-offset > h-1-scrolloff {
		newOffset := m.cursor - h + 1 + scrolloff
		if newOffset < 0 {
			newOffset = 0
		}
		m.logView.SetYOffset(newOffset)
	}
}

// clampCursor ensures cursor stays within filtered bounds.
func (m *model) clampCursor() {
	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}
