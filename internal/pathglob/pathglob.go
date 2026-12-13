// Package pathglob matches slash-separated paths against glob patterns
// whose "**" parts match any number of names and whose {a,b} parts are
// alternatives. Table views of directories and smoke runs' expect_written
// checks share it.
package pathglob

import (
	"fmt"
	"path"
	"strings"
)

// Expand splits a pattern's {a,b} alternatives into patterns, and checks
// each: every part between slashes must be a non-empty path.Match pattern.
func Expand(pattern string) ([]string, error) {
	open := strings.IndexByte(pattern, '{')
	if open < 0 {
		for _, part := range strings.Split(pattern, "/") {
			if _, err := path.Match(part, ""); err != nil || part == "" {
				return nil, fmt.Errorf("invalid pattern %q", pattern)
			}
		}
		return []string{pattern}, nil
	}
	end := strings.IndexByte(pattern[open:], '}')
	if end < 0 {
		return nil, fmt.Errorf("invalid pattern %q: unclosed {", pattern)
	}
	var patterns []string
	for _, choice := range strings.Split(pattern[open+1:open+end], ",") {
		expanded, err := Expand(pattern[:open] + choice + pattern[open+end+1:])
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, expanded...)
	}
	return patterns, nil
}

// Match matches a slash-separated path against one expanded pattern.
func Match(pattern, name string) bool {
	return matchParts(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchParts(pattern, name []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			for skip := 0; skip <= len(name); skip++ {
				if matchParts(pattern[1:], name[skip:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if matched, _ := path.Match(pattern[0], name[0]); !matched {
			return false
		}
		pattern, name = pattern[1:], name[1:]
	}
	return len(name) == 0
}
