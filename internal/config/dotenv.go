package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
)

// ParseDotEnv reads and parses a .env file into a key-value map.
func ParseDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open env file %q: %w", path, err)
	}
	defer f.Close()

	env, err := ParseDotEnvReader(f)
	if err != nil {
		return nil, fmt.Errorf("parse env file %q: %w", path, err)
	}
	return env, nil
}

// ParseDotEnvReader parses dotenv-formatted lines from r.
func ParseDotEnvReader(r io.Reader) (map[string]string, error) {
	result := make(map[string]string)
	scanner := bufio.NewScanner(r)
	lineNo := 0

	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		// Strip UTF-8 BOM on the first line if present.
		if lineNo == 1 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "export ") || strings.HasPrefix(line, "export\t") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export"))
		}

		eqIdx := strings.IndexByte(line, '=')
		if eqIdx < 0 {
			return nil, fmt.Errorf("line %d: missing '='", lineNo)
		}

		key := strings.TrimSpace(line[:eqIdx])
		if key == "" {
			return nil, fmt.Errorf("line %d: empty key", lineNo)
		}

		rawVal := strings.TrimLeft(line[eqIdx+1:], " \t")
		val, err := parseDotEnvValue(rawVal)
		if err != nil {
			return nil, fmt.Errorf("line %d (%s): %w", lineNo, key, err)
		}
		result[key] = val
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func parseDotEnvValue(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}

	switch raw[0] {
	case '\'':
		end := strings.IndexByte(raw[1:], '\'')
		if end < 0 {
			return "", fmt.Errorf("unterminated single-quoted value")
		}
		return raw[1 : 1+end], nil

	case '"':
		var sb strings.Builder
		escaped := false
		for i := 1; i < len(raw); i++ {
			ch := raw[i]
			if escaped {
				switch ch {
				case 'n':
					sb.WriteByte('\n')
				case 'r':
					sb.WriteByte('\r')
				case 't':
					sb.WriteByte('\t')
				case '"':
					sb.WriteByte('"')
				case '\\':
					sb.WriteByte('\\')
				default:
					sb.WriteByte('\\')
					sb.WriteByte(ch)
				}
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				return sb.String(), nil
			}
			sb.WriteByte(ch)
		}
		return "", fmt.Errorf("unterminated double-quoted value")

	default:
		// Strip inline comments only when '#' begins the value or follows whitespace.
		for i := 0; i < len(raw); i++ {
			if raw[i] == '#' && (i == 0 || raw[i-1] == ' ' || raw[i-1] == '\t') {
				raw = raw[:i]
				break
			}
		}
		return strings.TrimRight(raw, " \t"), nil
	}
}

func normalizeEnvKey(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(k)
	}
	return k
}

// MergeEnv merges base OS environment entries with ordered map layers.
// Later layers override earlier ones; keys are deduplicated case-insensitively on Windows.
func MergeEnv(base []string, layers ...map[string]string) []string {
	type entry struct {
		key string
		val string
	}

	var entries []entry
	indexByNorm := make(map[string]int, len(base))

	setKey := func(k, v string) {
		norm := normalizeEnvKey(k)
		if idx, exists := indexByNorm[norm]; exists {
			entries[idx] = entry{key: k, val: v}
			return
		}
		indexByNorm[norm] = len(entries)
		entries = append(entries, entry{key: k, val: v})
	}

	for _, item := range base {
		k, v, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		setKey(k, v)
	}

	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		keys := make([]string, 0, len(layer))
		for k := range layer {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			setKey(k, layer[k])
		}
	}

	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.key + "=" + e.val
	}
	return out
}

// EnvSliceToMap converts KEY=VALUE environment entries into a map.
func EnvSliceToMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, item := range env {
		k, v, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		m[k] = v
	}
	return m
}
