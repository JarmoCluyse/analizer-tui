package main

import (
	"regexp"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// debounceMsg is fired by a tea.Tick after the debounce delay.
// If seq matches model.debounceSeq the expensive render is triggered.
type debounceMsg struct{ seq uint }

// focusArea identifies which panel currently has keyboard focus.
type focusArea int

const (
	focusLog    focusArea = iota // main log viewport
	focusFilter                  // filter / search input
	focusDetail                  // detail modal overlay
)

// model is the root application state.
type model struct {
	// Dimensions (updated on tea.WindowSizeMsg)
	width, height int

	// File being viewed
	filePath string

	// Raw lines loaded from file (never filtered)
	allLines []LogLine

	// Lines after level + text filter applied
	filtered []LogLine

	// Current compiled filter regex (may be nil)
	matchRe *regexp.Regexp

	// Level visibility: indexed by LogLevel (0=Unknown..5=Fatal)
	levels [6]bool

	// UI components
	logView     viewport.Model
	filterInput textinput.Model

	// Which panel is focused
	focus focusArea

	// Mode: "filter" types into filter bar, "search" highlights matches
	inputMode string // "filter" | "search"

	// Search state
	searchTerm    string
	searchMatches []int // indices into filtered[]
	searchCursor  int   // current match index in searchMatches

	// Tail mode: auto-scroll when new lines arrive
	tailing bool

	// Cursor: index into filtered[] of the currently selected line
	cursor int

	// Status message (transient)
	statusMsg string

	// Whether the initial file load finished
	loaded bool

	// Debounce counter for filter/search input
	debounceSeq uint

	// Detail modal: show full parsed line when Enter pressed on a line
	detailLine   *LogLine       // nil = modal closed
	detailScroll viewport.Model // scrollable content inside modal
}

// defaultLevels returns all levels enabled.
func defaultLevels() [6]bool {
	return [6]bool{true, true, true, true, true, true}
}

func initialModel(filePath string) model {
	fi := textinput.New()
	fi.Placeholder = "filter…  (regex supported)"
	fi.Prompt = "› "
	fi.PromptStyle = lipgloss.NewStyle().Foreground(colActive)
	fi.TextStyle = lipgloss.NewStyle().Foreground(colText)
	fi.PlaceholderStyle = lipgloss.NewStyle().Foreground(colMuted)
	fi.Cursor.Style = lipgloss.NewStyle().Foreground(colActive)
	fi.CharLimit = 300

	vp := viewport.New(0, 0)
	vp.MouseWheelEnabled = true

	dv := viewport.New(0, 0)
	dv.MouseWheelEnabled = true

	return model{
		filePath:     filePath,
		levels:       defaultLevels(),
		filterInput:  fi,
		logView:      vp,
		detailScroll: dv,
		focus:        focusLog,
		inputMode:    "filter",
		tailing:      true,
	}
}

func (m model) Init() tea.Cmd {
	if m.filePath != "" {
		return InitialRead(m.filePath)
	}
	return nil
}
