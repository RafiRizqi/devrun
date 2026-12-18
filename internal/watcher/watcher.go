package watcher

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var defaultIgnoredDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	".venv":        true,
	"__pycache__":  true,
	".idea":        true,
	".vscode":      true,
}

type fileSig struct {
	ModTime int64
	Size    int64
}

// Options configures file watching behavior.
type Options struct {
	Root     string
	Patterns []string
	Ignore   []string
	Interval time.Duration
	Debounce time.Duration
}

// Snapshot walks root and captures file timestamps and sizes for files matching patterns
// and not excluded by ignore patterns or default ignored directories.
func Snapshot(root string, patterns, ignore []string) (map[string]fileSig, error) {
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("get working directory: %w", err)
		}
		root = wd
	}
	if len(patterns) == 0 {
		patterns = []string{"**/*"}
	}

	files := make(map[string]fileSig)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == root {
			return nil
		}

		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)

		if d.IsDir() {
			if defaultIgnoredDirs[d.Name()] || isDirIgnored(relSlash, d.Name(), ignore) {
				return filepath.SkipDir
			}
			return nil
		}

		if isFileIgnored(relSlash, ignore) {
			return nil
		}
		if !matchesAny(patterns, relSlash) {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			// File may have been removed mid-walk; skip cleanly.
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}

		files[relSlash] = fileSig{
			ModTime: info.ModTime().UnixNano(),
			Size:    info.Size(),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// Watch polls opts.Root until ctx is canceled and invokes onChange with sorted changed
// relative paths after debouncing consecutive edits.
func Watch(ctx context.Context, opts Options, onChange func(changed []string)) error {
	if opts.Interval <= 0 {
		opts.Interval = 200 * time.Millisecond
	}
	if opts.Debounce <= 0 {
		opts.Debounce = 300 * time.Millisecond
	}
	if len(opts.Patterns) == 0 {
		opts.Patterns = []string{"**/*"}
	}

	prev, err := Snapshot(opts.Root, opts.Patterns, opts.Ignore)
	if err != nil {
		return err
	}

	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()

	pending := make(map[string]bool)
	var debounceTimer *time.Timer
	var debounceC <-chan time.Time

	stopTimer := func() {
		if debounceTimer != nil {
			if !debounceTimer.Stop() {
				select {
				case <-debounceTimer.C:
				default:
				}
			}
			debounceTimer = nil
			debounceC = nil
		}
	}
	defer stopTimer()

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-debounceC:
			if len(pending) > 0 {
				changed := make([]string, 0, len(pending))
				for k := range pending {
					changed = append(changed, k)
				}
				sort.Strings(changed)
				pending = make(map[string]bool)
				if onChange != nil {
					onChange(changed)
				}
			}
			debounceTimer = nil
			debounceC = nil

		case <-ticker.C:
			curr, err := Snapshot(opts.Root, opts.Patterns, opts.Ignore)
			if err != nil {
				continue
			}

			detected := false
			for path, sig := range curr {
				if oldSig, ok := prev[path]; !ok || oldSig != sig {
					pending[path] = true
					detected = true
				}
			}
			for path := range prev {
				if _, ok := curr[path]; !ok {
					pending[path] = true
					detected = true
				}
			}
			prev = curr

			if detected {
				if debounceTimer == nil {
					debounceTimer = time.NewTimer(opts.Debounce)
					debounceC = debounceTimer.C
				} else {
					if !debounceTimer.Stop() {
						select {
						case <-debounceTimer.C:
						default:
						}
					}
					debounceTimer.Reset(opts.Debounce)
				}
			}
		}
	}
}

func matchesAny(patterns []string, relSlash string) bool {
	for _, pat := range patterns {
		if Match(pat, relSlash) {
			return true
		}
	}
	return false
}

func isFileIgnored(relSlash string, ignore []string) bool {
	for _, pat := range ignore {
		if Match(pat, relSlash) {
			return true
		}
	}
	return false
}

func isDirIgnored(relSlash, baseName string, ignore []string) bool {
	for _, pat := range ignore {
		norm := normalizePath(pat)
		if norm == "" {
			continue
		}
		if norm == relSlash || norm == baseName {
			return true
		}
		if strings.HasSuffix(norm, "/**") {
			prefix := strings.TrimSuffix(norm, "/**")
			if relSlash == prefix {
				return true
			}
		}
	}
	return false
}
