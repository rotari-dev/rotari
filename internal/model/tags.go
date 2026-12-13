package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxTagKeyLength = 64

// ParseTag parses a KEY=VALUE tag, trimming the value.
func ParseTag(value string) (string, string, error) {
	key, text, ok := strings.Cut(value, "=")
	if !ok || !ValidTagKey(key) {
		return "", "", fmt.Errorf("invalid tag %q: want KEY=VALUE, KEY of at most %d letters, digits, '_', '-', or '.'", value, maxTagKeyLength)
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

// ParseTags parses repeated KEY=VALUE tags, refusing a key given twice. It
// returns nil for no tags.
func ParseTags(values []string) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	tags := make(map[string]string, len(values))
	for _, value := range values {
		key, text, err := ParseTag(value)
		if err != nil {
			return nil, err
		}
		if _, ok := tags[key]; ok {
			return nil, fmt.Errorf("tag %q is given more than once", key)
		}
		tags[key] = text
	}
	return tags, nil
}

// ValidateTags checks stored tags as ParseTag would accept them, values
// already trimmed.
func ValidateTags(tags map[string]string) error {
	for key, value := range tags {
		parsedKey, parsedValue, err := ParseTag(key + "=" + value)
		if err != nil {
			return err
		}
		if parsedKey != key || parsedValue != value {
			return fmt.Errorf("invalid tag %q: value has leading or trailing spaces", key)
		}
	}
	return nil
}

// FormatTags returns tags as sorted KEY=VALUE strings.
func FormatTags(tags map[string]string) []string {
	formatted := make([]string, 0, len(tags))
	for _, key := range slices.Sorted(maps.Keys(tags)) {
		formatted = append(formatted, key+"="+tags[key])
	}
	return formatted
}

// CloneTags returns a copy of tags, or nil when there are none.
func CloneTags(tags map[string]string) map[string]string {
	if len(tags) == 0 {
		return nil
	}
	return maps.Clone(tags)
}

// ValidTagKey reports whether a tag key uses the permitted ASCII characters
// and is at most maxTagKeyLength long.
func ValidTagKey(key string) bool {
	if key == "" || len(key) > maxTagKeyLength {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}
