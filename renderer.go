package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// RenderLine produces a coloured, formatted string for one log line.
// lineNumWidth is the width of the line-number gutter (0 = omit).
// matchRe is the current search regex (may be nil).
// currentMatch is true when this line index == the highlighted search result.
func RenderLine(line LogLine, lineNumWidth int, matchRe *regexp.Regexp, currentMatch bool) string {
	var sb strings.Builder

	// ── Line number gutter ────────────────────────────────────────────────────
	if lineNumWidth > 0 {
		num := fmt.Sprintf("%*d", lineNumWidth, line.LineNum)
		sb.WriteString(styleLineNum.Render(num))
		sb.WriteString(styleLineNumSep.Render(" │ "))
	}

	// ── Timestamp ─────────────────────────────────────────────────────────────
	if !line.Timestamp.IsZero() {
		ts := line.Timestamp.Format("2006-01-02 15:04:05")
		sb.WriteString(styleTimestamp.Render(ts))
		sb.WriteByte(' ')
	}

	// ── Level badge ───────────────────────────────────────────────────────────
	if style, ok := levelBadge[line.Level]; ok {
		sb.WriteString(style.Render(line.Level.String()))
	} else {
		sb.WriteString(styleLevelToggleOff.Render("    "))
	}
	sb.WriteByte(' ')

	// ── Source / logger name ──────────────────────────────────────────────────
	if line.Source != "" {
		src := line.Source
		if len(src) > 20 {
			src = src[:19] + "…"
		}
		sb.WriteString(styleSource.Render(fmt.Sprintf("%-20s", src)))
		sb.WriteByte(' ')
	}

	// ── Message ───────────────────────────────────────────────────────────────
	msg := line.Message
	if msg == "" {
		msg = line.Raw
	}

	msgStyle := levelMsg[line.Level]

	if matchRe != nil {
		msg = highlightMatches(msg, matchRe, currentMatch)
		sb.WriteString(msg)
	} else {
		sb.WriteString(msgStyle.Render(msg))
	}

	// ── CLEF extras ───────────────────────────────────────────────────────────
	if line.IsCLEF {
		// Event ID badge
		if line.EventID != "" {
			sb.WriteString("  ")
			sb.WriteString(styleCLEFEventID.Render("#" + line.EventID))
		}

		// Structured properties (key=value pairs, dimmed)
		if len(line.Properties) > 0 {
			sb.WriteString("  ")
			parts := make([]string, 0, len(line.Properties))
			for k, v := range line.Properties {
				parts = append(parts, styleCLEFKey.Render(k)+"="+styleCLEFVal.Render(v))
			}
			sb.WriteString(strings.Join(parts, " "))
		}

		// Trace/span IDs (very dim, only shown if present)
		if line.TraceID != "" {
			sb.WriteString("  ")
			sb.WriteString(styleCLEFTrace.Render("trace:" + line.TraceID[:8] + "…"))
		}

		// Exception — rendered on a separate indented line
		if line.Exception != "" {
			sb.WriteByte('\n')
			// Normalise \r\n and indent each line of the stack trace
			exLines := strings.Split(strings.ReplaceAll(line.Exception, "\r\n", "\n"), "\n")
			for _, el := range exLines {
				if el == "" {
					continue
				}
				sb.WriteString(styleCLEFException.Render("  ↳ " + el))
				sb.WriteByte('\n')
			}
		}
	}

	return sb.String()
}

// highlightMatches wraps every regex match in a highlight style.
// If currentMatch, uses the brighter "current" colour.
func highlightMatches(s string, re *regexp.Regexp, current bool) string {
	hl := styleHighlight
	if current {
		hl = styleCurrentMatch
	}
	return re.ReplaceAllStringFunc(s, func(match string) string {
		return hl.Render(match)
	})
}

// RenderAllLines renders the entire filtered line slice into a single string
// suitable for viewport.SetContent. The cursor line marker is injected
// separately in View() to avoid re-rendering on every scroll.
func RenderAllLines(
	lines []LogLine,
	matchRe *regexp.Regexp,
	currentMatchLine int, // index of the current search hit (-1 = none)
) string {
	if len(lines) == 0 {
		return lipglossGray("  (no lines to display)")
	}

	maxLineNum := 0
	for _, l := range lines {
		if l.LineNum > maxLineNum {
			maxLineNum = l.LineNum
		}
	}
	gutterW := len(fmt.Sprintf("%d", maxLineNum))

	var sb strings.Builder
	for i, l := range lines {
		sb.WriteString(RenderLine(l, gutterW, matchRe, i == currentMatchLine))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func lipglossGray(s string) string {
	return styleTimestamp.Render(s)
}

// ── Filtering ─────────────────────────────────────────────────────────────────

// FilterLines returns lines matching the filter text and all enabled levels.
func FilterLines(lines []LogLine, filterText string, levels [6]bool) ([]LogLine, *regexp.Regexp) {
	var matchRe *regexp.Regexp
	if filterText != "" {
		re, err := regexp.Compile("(?i)" + filterText)
		if err == nil {
			matchRe = re
		}
	}

	allLevelsOn := levels == [6]bool{true, true, true, true, true, true}

	var out []LogLine
	for _, l := range lines {
		// Level filter
		if !allLevelsOn && !levels[l.Level] {
			continue
		}
		// Text filter — search Raw + CLEF exception + properties
		if matchRe != nil && !matchesLine(l, matchRe) {
			continue
		}
		out = append(out, l)
	}
	return out, matchRe
}

// matchesLine returns true if re matches any searchable text in the line.
func matchesLine(l LogLine, re *regexp.Regexp) bool {
	if re.MatchString(l.Raw) {
		return true
	}
	if l.Exception != "" && re.MatchString(l.Exception) {
		return true
	}
	for k, v := range l.Properties {
		if re.MatchString(k) || re.MatchString(v) {
			return true
		}
	}
	return false
}

// ── Search navigation ──────────────────────────────────────────────────────────

// SearchMatches returns the indices within `lines` that match re.
func SearchMatches(lines []LogLine, re *regexp.Regexp) []int {
	if re == nil {
		return nil
	}
	var out []int
	for i, l := range lines {
		if re.MatchString(l.Raw) {
			out = append(out, i)
		}
	}
	return out
}

// FormatTimestamp formats a time.Time for display.
func FormatTimestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("15:04:05")
}
