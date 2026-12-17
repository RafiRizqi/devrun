package ui

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/fatih/color"
)

func TestPrefixWriter_MultiLineAndSplitWrites(t *testing.T) {
	var out bytes.Buffer
	pw := NewPrefixWriter(&out, nil, "[build]")

	if _, err := pw.Write([]byte("hel")); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no output before newline, got %q", out.String())
	}

	if _, err := pw.Write([]byte("lo\r\nworld\ntrail")); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	wantBeforeFlush := "[build] hello\n[build] world\n"
	if out.String() != wantBeforeFlush {
		t.Fatalf("got %q, want %q", out.String(), wantBeforeFlush)
	}

	if err := pw.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	wantAfterFlush := "[build] hello\n[build] world\n[build] trail\n"
	if out.String() != wantAfterFlush {
		t.Fatalf("got %q, want %q", out.String(), wantAfterFlush)
	}

	// Second flush should be a no-op.
	if err := pw.Flush(); err != nil {
		t.Fatalf("second Flush failed: %v", err)
	}
	if out.String() != wantAfterFlush {
		t.Fatalf("second Flush changed output: %q", out.String())
	}
}

func TestPrefixWriter_ConcurrentWrites(t *testing.T) {
	var out bytes.Buffer
	var sharedMu sync.Mutex

	pwA := NewPrefixWriter(&out, &sharedMu, "[task-a]")
	pwB := NewPrefixWriter(&out, &sharedMu, "[task-b]")

	var wg sync.WaitGroup
	const linesPerWorker = 50
	for i := 0; i < linesPerWorker; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			_, _ = fmt.Fprintf(pwA, "line-%d\n", n)
		}(i)
		go func(n int) {
			defer wg.Done()
			_, _ = fmt.Fprintf(pwB, "line-%d\n", n)
		}(i)
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != linesPerWorker*2 {
		t.Fatalf("expected %d lines, got %d", linesPerWorker*2, len(lines))
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "[task-a] line-") && !strings.HasPrefix(line, "[task-b] line-") {
			t.Fatalf("corrupted interleaved line: %q", line)
		}
	}
}

func TestConfigure_NoColor(t *testing.T) {
	origNoColor := color.NoColor
	t.Cleanup(func() {
		color.NoColor = origNoColor
	})

	Configure(true)
	if !color.NoColor {
		t.Fatal("expected color.NoColor to be true")
	}

	samples := []string{
		Success("ok"),
		Error("err"),
		Warn("warn"),
		Info("info"),
		Dim("dim"),
		Bold("bold"),
		TaskPrefix("api", 0),
	}
	for _, s := range samples {
		if strings.Contains(s, "\x1b[") {
			t.Fatalf("expected no ANSI escape codes when noColor=true, got %q", s)
		}
	}
}
