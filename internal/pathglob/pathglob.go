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
// A backslash escapes the next character, as in path.Match, so an escaped
// brace is not an alternative.
func Expand(pattern string) ([]string, error) {
	open := unescapedIndex(pattern, 0, '{')
	if open < 0 {
		for _, part := range strings.Split(pattern, "/") {
			if _, err := path.Match(part, ""); err != nil || part == "" {
				return nil, fmt.Errorf("invalid pattern %q", pattern)
			}
		}
		return []string{pattern}, nil
	}
	end := unescapedIndex(pattern, open, '}')
	if end < 0 {
		return nil, fmt.Errorf("invalid pattern %q: unclosed {", pattern)
	}
	var patterns []string
	for _, choice := range strings.Split(pattern[open+1:end], ",") {
		expanded, err := Expand(pattern[:open] + choice + pattern[end+1:])
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, expanded...)
	}
	return patterns, nil
}

// unescapedIndex is the index of the first c in pattern at or after from
// that no backslash escapes, or -1.
func unescapedIndex(pattern string, from int, c byte) int {
	for index := 0; index < len(pattern); index++ {
		switch {
		case pattern[index] == '\\':
			index++
		case pattern[index] == c && index >= from:
			return index
		}
	}
	return -1
}

// meta are the characters a pattern gives a meaning: path.Match's, the
// braces and comma of alternatives, and the escaping backslash.
const meta = `\*?[]{},`

// QuoteMeta escapes every character of text that a pattern would read as a
// glob, so that text, such as a working directory, matches only itself.
func QuoteMeta(text string) string {
	var builder strings.Builder
	for index := 0; index < len(text); index++ {
		if strings.IndexByte(meta, text[index]) >= 0 {
			builder.WriteByte('\\')
		}
		builder.WriteByte(text[index])
	}
	return builder.String()
}

// LiteralPrefix is the part of pattern before its first unescaped glob
// character, with its escapes removed: the literal text every match starts
// with.
func LiteralPrefix(pattern string) string {
	var builder strings.Builder
	for index := 0; index < len(pattern); index++ {
		switch c := pattern[index]; {
		case c == '\\' && index+1 < len(pattern):
			index++
			builder.WriteByte(pattern[index])
		case c == '*' || c == '?' || c == '[' || c == '{':
			return builder.String()
		default:
			builder.WriteByte(c)
		}
	}
	return builder.String()
}

// HasMeta reports whether pattern has an unescaped glob character.
func HasMeta(pattern string) bool {
	return LiteralPrefix(pattern) != Unescape(pattern)
}

// Unescape removes pattern's escapes.
func Unescape(pattern string) string {
	var builder strings.Builder
	for index := 0; index < len(pattern); index++ {
		if pattern[index] == '\\' && index+1 < len(pattern) {
			index++
		}
		builder.WriteByte(pattern[index])
	}
	return builder.String()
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
