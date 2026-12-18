package watcher

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/*.go", "main.go", true},
		{"**/*.go", "internal/runner/runner.go", true},
		{"**/*.go", "README.md", false},
		{"src/**/*.ts", "src/index.ts", true},
		{"src/**/*.ts", "src/components/Button.ts", true},
		{"src/**/*.ts", "other/index.ts", false},
		{"*.yaml", "devrun.yaml", true},
		{"*.yaml", "sub/devrun.yaml", false},
		{"package.json", "package.json", true},
		{"package.json", "frontend/package.json", false},
		{"**/*", "a/b/c.txt", true},
	}

	for _, tc := range cases {
		got := Match(tc.pattern, tc.path)
		if got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestWatch_CreateModifyDeleteIgnoreAndDebounce(t *testing.T) {
	dir := t.TempDir()
	mainGo := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainGo, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ignoredDir := filepath.Join(dir, "dist")
	if err := os.MkdirAll(ignoredDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var events [][]string
	notifyCh := make(chan []string, 10)

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, Options{
			Root:     dir,
			Patterns: []string{"**/*.go", "**/*.txt"},
			Ignore:   []string{"dist/**"},
			Interval: 25 * time.Millisecond,
			Debounce: 80 * time.Millisecond,
		}, func(changed []string) {
			mu.Lock()
			events = append(events, changed)
			mu.Unlock()
			notifyCh <- changed
		})
	}()

	// Give Watch a moment to take its initial snapshot.
	time.Sleep(60 * time.Millisecond)

	// Ignored file should NOT trigger a callback.
	if err := os.WriteFile(filepath.Join(ignoredDir, "out.txt"), []byte("ignore"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-notifyCh:
		t.Fatalf("did not expect event for ignored file, got %v", got)
	case <-time.After(150 * time.Millisecond):
	}

	// Rapid consecutive writes + file creation should debounce into a single callback.
	if err := os.WriteFile(mainGo, []byte("package main // v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(mainGo, []byte("package main // v2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	noteTxt := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(noteTxt, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-notifyCh:
		want := []string{"main.go", "note.txt"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got debounced changes %v, want %v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for debounced file change event")
	}

	// Deletion should also be detected.
	if err := os.Remove(noteTxt); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-notifyCh:
		if !reflect.DeepEqual(got, []string{"note.txt"}) {
			t.Fatalf("got deletion event %v, want [note.txt]", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for deletion event")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned unexpected error: %v", err)
	}

	mu.Lock()
	eventCount := len(events)
	mu.Unlock()
	if eventCount != 2 {
		t.Fatalf("expected 2 debounced callbacks, got %d (%v)", eventCount, events)
	}
}
