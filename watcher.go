package main

import (
	"bufio"
	"io"
	"os"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	tea "github.com/charmbracelet/bubbletea"
)

// ── Messages ──────────────────────────────────────────────────────────────────

type newLinesMsg struct {
	lines []LogLine
}

type watchErrMsg struct{ err error }

// ── Watcher ───────────────────────────────────────────────────────────────────

// fileReader tracks our read position within a file across incremental reads.
type fileReader struct {
	mu     sync.Mutex
	path   string
	offset int64
	lineNo int
}

var reader = &fileReader{}

// reset clears state when switching to a new file.
func (r *fileReader) reset(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.path = path
	r.offset = 0
	r.lineNo = 0
}

// readNew reads lines added since the last read.
func (r *fileReader) readNew() ([]LogLine, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	f, err := os.Open(r.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Detect truncation (log rotation)
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < r.offset {
		// File was truncated — restart from top
		r.offset = 0
		r.lineNo = 0
	}

	if _, err := f.Seek(r.offset, io.SeekStart); err != nil {
		return nil, err
	}

	var lines []LogLine
	scanner := bufio.NewScanner(f)
	// Increase token size for very long lines
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	for scanner.Scan() {
		r.lineNo++
		lines = append(lines, ParseLogLine(scanner.Text(), r.lineNo))
	}

	pos, _ := f.Seek(0, io.SeekCurrent)
	r.offset = pos

	return lines, scanner.Err()
}

// InitialRead reads the whole file for the first time.
func InitialRead(path string) tea.Cmd {
	return func() tea.Msg {
		reader.reset(path)
		lines, err := reader.readNew()
		if err != nil {
			return watchErrMsg{err}
		}
		return newLinesMsg{lines}
	}
}

// WatchFile starts watching a file for changes and sends newLinesMsg on each write.
// It re-queues itself so updates keep flowing while tailing is active.
func WatchFile(path string, tailing bool) tea.Cmd {
	if !tailing || path == "" {
		return nil
	}
	return func() tea.Msg {
		watcher, err := fsnotify.NewWatcher()
		if err != nil {
			return watchErrMsg{err}
		}
		defer watcher.Close()

		if err := watcher.Add(path); err != nil {
			// File might not exist yet — poll instead
			time.Sleep(500 * time.Millisecond)
			return newLinesMsg{}
		}

		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) {
				lines, err := reader.readNew()
				if err != nil {
					return watchErrMsg{err}
				}
				return newLinesMsg{lines}
			}
			return newLinesMsg{}
		case err := <-watcher.Errors:
			return watchErrMsg{err}
		case <-time.After(3 * time.Second):
			// Periodic re-queue even without events (handles some edge cases)
			return newLinesMsg{}
		}
	}
}
