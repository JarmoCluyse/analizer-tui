package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// LogLevel represents the severity of a log entry.
type LogLevel int

const (
	LevelUnknown LogLevel = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

func (l LogLevel) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO "
	case LevelWarn:
		return "WARN "
	case LevelError:
		return "ERROR"
	case LevelFatal:
		return "FATAL"
	default:
		return "     "
	}
}

// LogLine is a parsed log entry.
type LogLine struct {
	Raw       string
	Timestamp time.Time
	Level     LogLevel
	Source    string // logger name / module
	Message   string
	LineNum   int

	// CLEF-specific extras (zero-value = not present)
	Exception  string            // @x — stack trace string
	EventID    string            // @i — event type hash
	TraceID    string            // @tr — OTel trace id
	SpanID     string            // @sp — OTel span id
	Properties map[string]string // user-defined properties (non-@ keys), rendered to string
	IsCLEF     bool
}

// ── Regex patterns ────────────────────────────────────────────────────────────

var (
	// Standard: 2024-01-15 10:23:01.123 INFO  [source] message
	// or:       2024-01-15T10:23:01Z INFO message
	reStandard = regexp.MustCompile(
		`^(\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:[.,]\d+)?(?:Z|[+-]\d{2}:?\d{2})?)\s+` +
			`(TRACE|DEBUG|DEBG|INFO|WARN(?:ING)?|ERROR|ERRO|FATAL|FATL|CRITICAL)\s*` +
			`(?:\[([^\]]*)\]\s*)?(.*)$`,
	)

	// Syslog: Jan 15 10:23:01 hostname process[pid]: message
	reSyslog = regexp.MustCompile(
		`^([A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2})\s+(\S+)\s+(\S+?)(?:\[\d+\])?:\s+(.*)$`,
	)

	// Nginx access: 127.0.0.1 - - [15/Jan/2024:10:23:01 +0000] "GET / HTTP/1.1" 200 612
	reNginxAccess = regexp.MustCompile(
		`^(\S+)\s+-\s+-\s+\[([^\]]+)\]\s+"([^"]+)"\s+(\d{3})\s+(\d+)`,
	)

	// Nginx error: 2024/01/15 10:23:01 [error] 1234#0: message
	reNginxError = regexp.MustCompile(
		`^(\d{4}/\d{2}/\d{2}\s+\d{2}:\d{2}:\d{2})\s+\[(debug|info|notice|warn|error|crit|alert|emerg)\]\s+(.*)$`,
	)

	// Level keyword anywhere in line (fallback)
	reLevelKeyword = regexp.MustCompile(`(?i)\b(TRACE|DEBUG|DEBG|INFO|WARN(?:ING)?|ERROR|ERRO|FATAL|FATL|CRITICAL)\b`)
)

// ParseLogLine detects format and returns a structured LogLine.
func ParseLogLine(raw string, lineNum int) LogLine {
	line := LogLine{Raw: raw, LineNum: lineNum, Level: LevelUnknown}

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return line
	}

	// 1. Try CLEF (Compact Log Event Format — Serilog/Seq)
	//    CLEF is detected by the presence of the @t field.
	if strings.HasPrefix(trimmed, "{") {
		if l, ok := parseCLEF(raw, lineNum); ok {
			return l
		}
		// Fall through to generic JSON
		if l, ok := parseJSON(raw, lineNum); ok {
			return l
		}
	}

	// 2. Standard timestamp+level
	if m := reStandard.FindStringSubmatch(trimmed); m != nil {
		line.Timestamp = parseTime(m[1])
		line.Level = parseLevel(m[2])
		line.Source = m[3]
		line.Message = m[4]
		return line
	}

	// 3. Nginx error log
	if m := reNginxError.FindStringSubmatch(trimmed); m != nil {
		line.Timestamp = parseTime(m[1])
		line.Level = parseLevel(m[2])
		line.Message = m[3]
		return line
	}

	// 4. Nginx access log — color by status code
	if m := reNginxAccess.FindStringSubmatch(trimmed); m != nil {
		status := m[4]
		line.Message = trimmed
		switch {
		case strings.HasPrefix(status, "5"):
			line.Level = LevelError
		case strings.HasPrefix(status, "4"):
			line.Level = LevelWarn
		default:
			line.Level = LevelInfo
		}
		return line
	}

	// 5. Syslog
	if m := reSyslog.FindStringSubmatch(trimmed); m != nil {
		line.Timestamp = parseTime(m[1])
		line.Source = m[3]
		line.Message = m[4]
		// Syslog level is often embedded in message
		if lm := reLevelKeyword.FindStringSubmatch(line.Message); lm != nil {
			line.Level = parseLevel(lm[1])
		}
		return line
	}

	// 6. Fallback: keyword scan
	line.Message = trimmed
	if lm := reLevelKeyword.FindStringSubmatch(trimmed); lm != nil {
		line.Level = parseLevel(lm[1])
	}
	return line
}

// parseCLEF handles Compact Log Event Format (CLEF / Serilog) lines.
// CLEF uses @t (required), @m/@mt, @l, @x, @i, @r, @tr, @sp.
// Returns (line, true) only when @t is present — the definitive CLEF marker.
func parseCLEF(raw string, lineNum int) (LogLine, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &obj); err != nil {
		return LogLine{}, false
	}

	// @t is the only required CLEF field — if absent this isn't CLEF.
	tRaw, hasCLEFTimestamp := obj["@t"]
	if !hasCLEFTimestamp {
		return LogLine{}, false
	}

	line := LogLine{Raw: raw, LineNum: lineNum, Level: LevelInfo, IsCLEF: true}

	// ── @t — timestamp ──────────────────────────────────────────────────────
	var tsStr string
	if err := json.Unmarshal(tRaw, &tsStr); err == nil {
		line.Timestamp = parseTime(tsStr)
	}

	// ── @l — level (absent = Information) ──────────────────────────────────
	if lRaw, ok := obj["@l"]; ok {
		var lvl string
		if err := json.Unmarshal(lRaw, &lvl); err == nil {
			line.Level = parseCLEFLevel(lvl)
		}
	}

	// ── @m / @mt — message ──────────────────────────────────────────────────
	// Prefer @m (pre-rendered) when present; fall back to @mt (template).
	if mRaw, ok := obj["@m"]; ok {
		json.Unmarshal(mRaw, &line.Message) //nolint
	} else if mtRaw, ok := obj["@mt"]; ok {
		var tmpl string
		if err := json.Unmarshal(mtRaw, &tmpl); err == nil {
			line.Message = renderTemplate(tmpl, obj, obj["@r"])
		}
	}
	if line.Message == "" {
		line.Message = raw
	}

	// ── @x — exception / stack trace ───────────────────────────────────────
	if xRaw, ok := obj["@x"]; ok {
		json.Unmarshal(xRaw, &line.Exception) //nolint
	}

	// ── @i — event id ───────────────────────────────────────────────────────
	if iRaw, ok := obj["@i"]; ok {
		json.Unmarshal(iRaw, &line.EventID) //nolint
	}

	// ── @tr / @sp — OTel trace / span ───────────────────────────────────────
	if trRaw, ok := obj["@tr"]; ok {
		json.Unmarshal(trRaw, &line.TraceID) //nolint
	}
	if spRaw, ok := obj["@sp"]; ok {
		json.Unmarshal(spRaw, &line.SpanID) //nolint
	}

	// ── SourceContext → Source ───────────────────────────────────────────────
	for _, key := range []string{"SourceContext", "logger", "Application"} {
		if v, ok := obj[key]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err == nil {
				line.Source = s
				break
			}
		}
	}

	// ── User properties (non-@ keys) ────────────────────────────────────────
	reserved := map[string]bool{
		"@t": true, "@m": true, "@mt": true, "@l": true,
		"@x": true, "@i": true, "@r": true, "@tr": true, "@sp": true,
		"SourceContext": true, "logger": true, "Application": true,
	}
	props := make(map[string]string)
	for k, v := range obj {
		if reserved[k] {
			continue
		}
		// Unescape @@ → @ user properties per spec
		displayKey := strings.TrimPrefix(k, "@")
		if strings.HasPrefix(k, "@@") {
			displayKey = k[1:] // @@name → @name
		}
		// Render the value as compact JSON (objects stay as JSON, strings unquoted)
		var rendered string
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			rendered = s // plain string: show without quotes
		} else {
			rendered = string(v) // object/array/number: show as JSON
		}
		props[displayKey] = rendered
	}
	if len(props) > 0 {
		line.Properties = props
	}

	return line, true
}

// parseCLEFLevel maps CLEF level strings (case-insensitive, multiple spellings).
func parseCLEFLevel(s string) LogLevel {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "verbose", "trace":
		return LevelDebug
	case "debug":
		return LevelDebug
	case "information", "info":
		return LevelInfo
	case "warning", "warn":
		return LevelWarn
	case "error", "err":
		return LevelError
	case "fatal", "critical", "panic":
		return LevelFatal
	default:
		return LevelInfo // CLEF default when @l is present but unrecognised
	}
}

// renderTemplate substitutes named holes in a CLEF message template with
// values from the event properties. Format specifiers ({N:x8}) are replaced
// using the pre-rendered @r array when available.
func renderTemplate(tmpl string, obj map[string]json.RawMessage, rRaw json.RawMessage) string {
	// Parse @r renderings array
	var renderings []string
	if rRaw != nil {
		json.Unmarshal(rRaw, &renderings) //nolint
	}
	renderIdx := 0

	// Replace {PropertyName} and {PropertyName:format} holes
	var sb strings.Builder
	i := 0
	for i < len(tmpl) {
		if tmpl[i] == '{' {
			// Find closing brace
			j := strings.IndexByte(tmpl[i+1:], '}')
			if j < 0 {
				sb.WriteByte(tmpl[i])
				i++
				continue
			}
			j += i + 1
			hole := tmpl[i+1 : j]

			// Strip @ / $ operators
			holeName := strings.TrimLeft(hole, "@$")
			// Strip :format specifier
			colonIdx := strings.IndexByte(holeName, ':')
			hasFormat := colonIdx >= 0
			if hasFormat {
				holeName = holeName[:colonIdx]
			}
			// Strip alignment ,N
			if commaIdx := strings.IndexByte(holeName, ','); commaIdx >= 0 {
				holeName = holeName[:commaIdx]
			}

			// If hole has a format specifier, use pre-rendered value
			if hasFormat && renderIdx < len(renderings) {
				sb.WriteString(renderings[renderIdx])
				renderIdx++
			} else if v, ok := obj[holeName]; ok {
				// Render the property value
				var s string
				if err := json.Unmarshal(v, &s); err == nil {
					sb.WriteString(s)
				} else {
					sb.Write(v)
				}
			} else {
				// Property not found — keep original hole
				sb.WriteByte('{')
				sb.WriteString(hole)
				sb.WriteByte('}')
			}
			i = j + 1
		} else {
			sb.WriteByte(tmpl[i])
			i++
		}
	}
	return sb.String()
}

// parseJSON handles structured JSON log lines (logrus, zap, zerolog).
// Only called when CLEF detection has already failed (no @t field).
func parseJSON(raw string, lineNum int) (LogLine, bool) {
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &obj); err != nil {
		return LogLine{}, false
	}

	line := LogLine{Raw: raw, LineNum: lineNum, Level: LevelUnknown}

	// Timestamp: "time", "ts", "timestamp", "@timestamp"
	for _, key := range []string{"time", "ts", "timestamp", "@timestamp"} {
		if v, ok := obj[key]; ok {
			switch vt := v.(type) {
			case string:
				line.Timestamp = parseTime(vt)
			case float64:
				line.Timestamp = time.Unix(int64(vt), 0)
			}
			break
		}
	}

	// Level: "level", "lvl", "severity", "loglevel"
	for _, key := range []string{"level", "lvl", "severity", "loglevel", "log.level"} {
		if v, ok := obj[key]; ok {
			if s, ok := v.(string); ok {
				line.Level = parseLevel(s)
				break
			}
		}
	}

	// Message: "msg", "message", "M", "text"
	for _, key := range []string{"msg", "message", "M", "text", "body"} {
		if v, ok := obj[key]; ok {
			if s, ok := v.(string); ok {
				line.Message = s
				break
			}
		}
	}
	if line.Message == "" {
		line.Message = raw
	}

	// Logger/source: "logger", "caller", "name"
	for _, key := range []string{"logger", "caller", "name", "module"} {
		if v, ok := obj[key]; ok {
			if s, ok := v.(string); ok {
				line.Source = s
				break
			}
		}
	}

	return line, true
}

// parseLevel maps a string to a LogLevel.
func parseLevel(s string) LogLevel {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "TRACE", "DEBUG", "DEBG":
		return LevelDebug
	case "INFO", "NOTICE", "INFORMATION":
		return LevelInfo
	case "WARN", "WARNING":
		return LevelWarn
	case "ERROR", "ERRO", "ERR":
		return LevelError
	case "FATAL", "FATL", "CRITICAL", "CRIT", "PANIC", "EMERG", "ALERT":
		return LevelFatal
	default:
		return LevelUnknown
	}
}

// timeLayouts ordered from most to least specific.
var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.000",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05.000000",
	"2006-01-02 15:04:05.000",
	"2006-01-02 15:04:05",
	"2006/01/02 15:04:05",
	"Jan  2 15:04:05",
	"Jan 02 15:04:05",
	"02/Jan/2006:15:04:05 -0700",
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
