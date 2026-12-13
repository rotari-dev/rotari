package model

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ParseTag parses a KEY=VALUE tag, trimming the value.
func ParseTag(value string) (string, string, error) {
	key, text, ok := strings.Cut(value, "=")
	if !ok || !ValidTagKey(key) {
		return "", "", fmt.Errorf("invalid tag %q: want KEY=VALUE with a valid key", value)
	}
	if !utf8.ValidString(text) {
		return "", "", fmt.Errorf("invalid tag %q: value is not valid UTF-8", key)
	}
	if strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return "", "", fmt.Errorf("invalid tag %q: value contains control characters", key)
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 200 {
		return "", "", fmt.Errorf("invalid tag %q: value must be non-empty and at most 200 characters", key)
	}
	return key, text, nil
}

// ValidTagKey reports whether a tag key uses the permitted ASCII characters.
func ValidTagKey(key string) bool {
	if key == "" {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}
