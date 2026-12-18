package watcher

import (
	"path"
	"path/filepath"
	"strings"
)

// Match reports whether relPath matches the glob pattern.
// Both pattern and relPath are normalized to forward slashes, and "**" matches
// zero or more path segments.
func Match(pattern, relPath string) bool {
	pat := normalizePath(pattern)
	rel := normalizePath(relPath)
	if pat == "" || rel == "" {
		return false
	}

	patSegs := strings.Split(pat, "/")
	relSegs := strings.Split(rel, "/")
	return matchSegments(patSegs, relSegs)
}

func normalizePath(p string) string {
	p = filepath.ToSlash(strings.TrimSpace(p))
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	return path.Clean(p)
}

func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			// Collapse consecutive "**" segments.
			for len(pat) > 1 && pat[1] == "**" {
				pat = pat[1:]
			}
			if len(pat) == 1 {
				return true
			}
			for i := 0; i <= len(segs); i++ {
				if matchSegments(pat[1:], segs[i:]) {
					return true
				}
			}
			return false
		}

		if len(segs) == 0 {
			return false
		}

		ok, err := path.Match(pat[0], segs[0])
		if err != nil || !ok {
			return false
		}
		pat = pat[1:]
		segs = segs[1:]
	}
	return len(segs) == 0
}
