package app

import (
	"regexp"
	"sort"
	"strings"
)

var varPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)

func interpolate(raw string, vars map[string]string) (string, []string) {
	missingSet := map[string]struct{}{}

	out := varPattern.ReplaceAllStringFunc(raw, func(match string) string {
		parts := varPattern.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		name := parts[1]
		if val, ok := vars[name]; ok {
			return val
		}
		missingSet[name] = struct{}{}
		return match
	})

	missing := make([]string, 0, len(missingSet))
	for k := range missingSet {
		missing = append(missing, k)
	}

	return out, missing
}

func parseEnvText(raw string) map[string]string {
	vars := map[string]string{}
	lines := strings.Split(raw, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.IndexRune(line, '=')
		if i <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if key == "" {
			continue
		}
		vars[key] = val
	}
	return vars
}

func envText(vars map[string]string) string {
	if len(vars) == 0 {
		return ""
	}

	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := ""
	for i, k := range keys {
		if i > 0 {
			out += "\n"
		}
		out += k + "=" + vars[k]
	}

	return out
}
