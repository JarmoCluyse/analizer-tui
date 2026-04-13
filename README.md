# analizer-tui

A terminal UI log file viewer and analyzer, inspired by [Tailviewer](https://github.com/Kittyfisto/Tailviewer). Built in Go with Bubbletea + Lipgloss + fsnotify.

```
┌─────────────────────────────────────────────────────────────┐
│  analizer-tui — /var/log/app.log          [TAIL ON] [INFO]  │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  10:23:01  INFO   [server] Application starting            │
│  10:23:02  ERROR  [db] Connection failed                   │
│  10:23:03  WARN   [auth] Token expiring soon               │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│  filter: auth.*error                                        │
└─────────────────────────────────────────────────────────────┘
```

## Features

- **Live tail** — follows a file as it grows (like `tail -f`), with log rotation detection
- **Regex filter** — live-filters visible lines as you type (`f`)
- **Search with navigation** — `/` to search, `n`/`N` to jump between matches; current match highlighted differently from others
- **Log level filter** — `tab` cycles visibility: ALL → DEBUG → INFO → WARN → ERROR → FATAL → ALL
- **Color-coded log levels** — distinct colored badge and message color per level
- **CLEF support** — full [Compact Log Event Format](https://clef-json.org/) parsing: message templates, structured `key=value` properties, exception stack traces indented below the line, event IDs, trace/span IDs
- **Multi-format auto-detection** — detects format per line automatically (see [Log Formats](#log-formats))

## Usage

```sh
./analizer-tui <logfile>
```

```sh
./analizer-tui /var/log/app.log
./analizer-tui ./service.log
```

**Build:**
```sh
go build -o analizer-tui .
```

**Run directly:**
```sh
go run . /var/log/app.log
```

## Keybindings

| Key | Action |
|-----|--------|
| `f` / `ctrl+f` | Open filter bar (regex, live-filters as you type) |
| `/` | Open search bar (highlights matches, doesn't remove lines) |
| `n` / `N` | Next / previous search match |
| `enter` | Open detail modal for the line at the top of the viewport |
| `tab` | Cycle log-level visibility |
| `t` | Toggle live tail on/off |
| `g` / `G` | Jump to top / bottom |
| `esc` | Close modal / exit bar / clear filter |
| `q` / `ctrl+c` | Quit |

## Log Formats

Format is detected automatically, per line, in this order:

1. **CLEF** (Serilog / Seq) — detected by `@t` field
2. **Generic JSON** — logrus, zap, zerolog
3. **Standard** — `YYYY-MM-DD HH:MM:SS LEVEL message`
4. **Nginx error logs**
5. **Nginx access logs** — colored by HTTP status code
6. **Syslog**
7. **Plain text** — keyword scan for level

### Standard
```
2024-01-15 10:23:01.123 INFO  [server] Application starting
2024-01-15 10:23:02.001 ERROR [db] Connection failed
```

### CLEF (Serilog / Seq)
```json
{"@t":"2024-01-15T10:23:01.123Z","@mt":"Hello, {User}","@l":"Information","User":"alice","SourceContext":"MyApp.Service"}
{"@t":"2024-01-15T10:23:02Z","@mt":"Order {OrderId} failed","@l":"Error","@x":"System.TimeoutException: ...\r\n   at MyApp...","OrderId":"ord-99","@i":"a1b2c3d4"}
```

### JSON (logrus / zap / zerolog)
```json
{"time":"2024-01-15T10:23:01Z","level":"info","msg":"server started","port":8080}
{"ts":1705312981,"level":"error","msg":"db error","caller":"db/conn.go:42"}
```

### Nginx access
```
127.0.0.1 - - [15/Jan/2024:10:23:01 +0000] "GET /api/health HTTP/1.1" 200 42
```

### Syslog
```
Jan 15 10:23:01 myhost myapp[1234]: connection established
```

## Source Layout

| File | Purpose |
|------|---------|
| `main.go` | Entry point, usage help |
| `model.go` | Bubbletea model struct and `Init()` |
| `update.go` | Keyboard, mouse, and message handling |
| `view.go` | TUI layout composition with Lipgloss |
| `logparser.go` | Multi-format log parser (CLEF, JSON, standard, nginx, syslog) |
| `renderer.go` | Line rendering, regex highlighting, filter/search logic |
| `styles.go` | Lipgloss colour palette and reusable styles |
| `watcher.go` | fsnotify file watcher with log-rotation detection |

## Dependencies

| Package | Role |
|---------|------|
| `github.com/charmbracelet/bubbletea` | MVU event loop |
| `github.com/charmbracelet/bubbles` | Viewport, textinput components |
| `github.com/charmbracelet/lipgloss` | Styles, colors, layout |
| `github.com/fsnotify/fsnotify` | Cross-platform file watching |

## Requirements

- Go 1.21+
