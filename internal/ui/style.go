package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/fatih/color"
)

var prefixColors = []color.Attribute{
	color.FgCyan,
	color.FgMagenta,
	color.FgYellow,
	color.FgGreen,
	color.FgBlue,
	color.FgHiCyan,
}

// Configure sets global color output behavior based on the --no-color flag and NO_COLOR env var.
func Configure(noColor bool) {
	if noColor || os.Getenv("NO_COLOR") != "" {
		color.NoColor = true
	}
}

// Success formats text in green for successful states.
func Success(s string) string {
	return color.New(color.FgGreen).Sprint(s)
}

// Error formats text in red for error states.
func Error(s string) string {
	return color.New(color.FgRed).Sprint(s)
}

// Warn formats text in yellow for warning states.
func Warn(s string) string {
	return color.New(color.FgYellow).Sprint(s)
}

// Info formats text in cyan for informational highlights.
func Info(s string) string {
	return color.New(color.FgCyan).Sprint(s)
}

// Dim formats text in faint/hi-black style for secondary metadata.
func Dim(s string) string {
	return color.New(color.FgHiBlack).Sprint(s)
}

// Bold formats text in bold.
func Bold(s string) string {
	return color.New(color.Bold).Sprint(s)
}

// TaskPrefix formats a colored "[task-name]" prefix using a rotating color palette.
func TaskPrefix(name string, idx int) string {
	n := len(prefixColors)
	attr := prefixColors[((idx%n)+n)%n]
	return color.New(attr, color.Bold).Sprintf("[%s]", name)
}

// PrefixWriter is a thread-safe io.Writer that prefixes each complete line with a label.
type PrefixWriter struct {
	w        io.Writer
	sharedMu *sync.Mutex
	prefix   string

	mu  sync.Mutex
	buf bytes.Buffer
}

// NewPrefixWriter creates a PrefixWriter writing prefixed lines to w.
// If multiple PrefixWriters share the same underlying w, pass a shared mutex.
func NewPrefixWriter(w io.Writer, sharedMu *sync.Mutex, prefix string) *PrefixWriter {
	return &PrefixWriter{
		w:        w,
		sharedMu: sharedMu,
		prefix:   prefix,
	}
}

// Write buffers incoming bytes and emits each complete line with the configured prefix.
func (pw *PrefixWriter) Write(p []byte) (int, error) {
	pw.mu.Lock()
	defer pw.mu.Unlock()

	pw.buf.Write(p)
	for {
		data := pw.buf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimSuffix(string(data[:idx]), "\r")
		pw.buf.Next(idx + 1)

		if err := pw.emitLine(line); err != nil {
			return len(p), err
		}
	}
	return len(p), nil
}

// Flush emits any remaining buffered partial line that did not end with a newline.
func (pw *PrefixWriter) Flush() error {
	pw.mu.Lock()
	defer pw.mu.Unlock()

	if pw.buf.Len() == 0 {
		return nil
	}
	line := strings.TrimSuffix(pw.buf.String(), "\r")
	pw.buf.Reset()
	return pw.emitLine(line)
}

func (pw *PrefixWriter) emitLine(line string) error {
	if pw.sharedMu != nil {
		pw.sharedMu.Lock()
		defer pw.sharedMu.Unlock()
	}
	_, err := fmt.Fprintf(pw.w, "%s %s\n", pw.prefix, line)
	return err
}
