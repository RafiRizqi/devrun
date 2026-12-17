package doctor

import (
	"fmt"
	"regexp"
	"strconv"
)

var semverRe = regexp.MustCompile(`v?(\d+)\.(\d+)(?:\.(\d+))?`)

// Semver represents a major.minor.patch version tuple.
type Semver struct {
	Major int
	Minor int
	Patch int
}

// String formats Semver as major.minor.patch.
func (s Semver) String() string {
	return fmt.Sprintf("%d.%d.%d", s.Major, s.Minor, s.Patch)
}

// ExtractSemver finds the first major.minor[.patch] version in s.
func ExtractSemver(s string) (Semver, bool) {
	m := semverRe.FindStringSubmatch(s)
	if m == nil {
		return Semver{}, false
	}
	major, err1 := strconv.Atoi(m[1])
	minor, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return Semver{}, false
	}
	patch := 0
	if m[3] != "" {
		p, err := strconv.Atoi(m[3])
		if err != nil {
			return Semver{}, false
		}
		patch = p
	}
	return Semver{Major: major, Minor: minor, Patch: patch}, true
}

// Compare returns -1 if a < b, 0 if a == b, and +1 if a > b.
func Compare(a, b Semver) int {
	if a.Major != b.Major {
		if a.Major < b.Major {
			return -1
		}
		return 1
	}
	if a.Minor != b.Minor {
		if a.Minor < b.Minor {
			return -1
		}
		return 1
	}
	if a.Patch != b.Patch {
		if a.Patch < b.Patch {
			return -1
		}
		return 1
	}
	return 0
}
