package main

import (
	"github.com/charmbracelet/lipgloss"
)

// ── Colour palette ─────────────────────────────────────────────────────────────

const (
	colBg        = lipgloss.Color("235")
	colBgAlt     = lipgloss.Color("237")
	colBorder    = lipgloss.Color("240")
	colActive    = lipgloss.Color("99") // purple
	colMuted     = lipgloss.Color("241")
	colText      = lipgloss.Color("252")
	colTimestamp = lipgloss.Color("244")
	colSource    = lipgloss.Color("109")

	// Log levels
	colDebug = lipgloss.Color("242")
	colInfo  = lipgloss.Color("86")
	colWarn  = lipgloss.Color("214")
	colError = lipgloss.Color("203")
	colFatal = lipgloss.Color("199")

	// Search highlight
	colHighlightBg = lipgloss.Color("226")
	colHighlightFg = lipgloss.Color("0")

	// Current search match
	colCurrentMatchBg = lipgloss.Color("208")
	colCurrentMatchFg = lipgloss.Color("0")
)

// ── Level badge styles ─────────────────────────────────────────────────────────

var levelBadge = map[LogLevel]lipgloss.Style{
	LevelDebug: lipgloss.NewStyle().
		Background(colDebug).Foreground(lipgloss.Color("232")).
		Bold(true).Padding(0, 1),
	LevelInfo: lipgloss.NewStyle().
		Background(colInfo).Foreground(lipgloss.Color("232")).
		Bold(true).Padding(0, 1),
	LevelWarn: lipgloss.NewStyle().
		Background(colWarn).Foreground(lipgloss.Color("232")).
		Bold(true).Padding(0, 1),
	LevelError: lipgloss.NewStyle().
		Background(colError).Foreground(lipgloss.Color("255")).
		Bold(true).Padding(0, 1),
	LevelFatal: lipgloss.NewStyle().
		Background(colFatal).Foreground(lipgloss.Color("255")).
		Bold(true).Padding(0, 1),
}

// ── Message line styles ────────────────────────────────────────────────────────

var levelMsg = map[LogLevel]lipgloss.Style{
	LevelDebug:   lipgloss.NewStyle().Foreground(colDebug),
	LevelInfo:    lipgloss.NewStyle().Foreground(colText),
	LevelWarn:    lipgloss.NewStyle().Foreground(colWarn),
	LevelError:   lipgloss.NewStyle().Foreground(colError),
	LevelFatal:   lipgloss.NewStyle().Foreground(colFatal).Bold(true),
	LevelUnknown: lipgloss.NewStyle().Foreground(colMuted),
}

// ── Layout / chrome styles ─────────────────────────────────────────────────────

var (
	styleTimestamp = lipgloss.NewStyle().Foreground(colTimestamp)
	styleSource    = lipgloss.NewStyle().Foreground(colSource).Italic(true)

	styleBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colBorder)

	styleActiveBorder = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colActive)

	styleFilterBar = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, true, false).
			BorderForeground(colBorder).
			Padding(0, 1)

	styleStatusBar = lipgloss.NewStyle().
			Background(lipgloss.Color("236")).
			Foreground(colText).
			Padding(0, 1)

	styleStatusKey = lipgloss.NewStyle().
			Background(colActive).
			Foreground(lipgloss.Color("255")).
			Bold(true).
			Padding(0, 1)

	styleStatusVal = lipgloss.NewStyle().
			Background(lipgloss.Color("238")).
			Foreground(colText).
			Padding(0, 1)

	styleTailOn = lipgloss.NewStyle().
			Background(lipgloss.Color("28")).
			Foreground(lipgloss.Color("255")).
			Bold(true).
			Padding(0, 1)

	styleTailOff = lipgloss.NewStyle().
			Background(lipgloss.Color("52")).
			Foreground(lipgloss.Color("255")).
			Padding(0, 1)

	styleHighlight = lipgloss.NewStyle().
			Background(colHighlightBg).
			Foreground(colHighlightFg)

	styleCurrentMatch = lipgloss.NewStyle().
				Background(colCurrentMatchBg).
				Foreground(colCurrentMatchFg).
				Bold(true)

	styleLevelToggleOn = lipgloss.NewStyle().
				Bold(true).
				Padding(0, 1)

	styleLevelToggleOff = lipgloss.NewStyle().
				Foreground(colMuted).
				Padding(0, 1)

	// ── CLEF-specific ──────────────────────────────────────────────────────────

	styleCLEFEventID = lipgloss.NewStyle().
				Foreground(lipgloss.Color("99")).
				Italic(true)

	styleCLEFKey = lipgloss.NewStyle().
			Foreground(lipgloss.Color("109"))

	styleCLEFVal = lipgloss.NewStyle().
			Foreground(lipgloss.Color("223"))

	styleCLEFTrace = lipgloss.NewStyle().
			Foreground(lipgloss.Color("238"))

	styleCLEFException = lipgloss.NewStyle().
				Foreground(lipgloss.Color("203")).
				Italic(true)

	// ── Line numbers ───────────────────────────────────────────────────────────

	styleLineNum = lipgloss.NewStyle().
			Foreground(lipgloss.Color("238"))

	styleLineNumSep = lipgloss.NewStyle().
			Foreground(lipgloss.Color("236"))

	styleLineNumCursor = lipgloss.NewStyle().
				Foreground(lipgloss.Color("252")).
				Bold(true)

	styleLineNumSepCursor = lipgloss.NewStyle().
				Foreground(colActive).
				Bold(true)

	// ── Selected / cursor line ─────────────────────────────────────────────────

	styleSelectedLine = lipgloss.NewStyle().
				Background(lipgloss.Color("237"))
)
