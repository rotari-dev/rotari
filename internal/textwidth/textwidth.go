// Package textwidth measures and cuts text by the columns a terminal draws
// it in.
package textwidth

import (
	"strings"
	"unicode"
)

// Width returns how many terminal columns text takes: East Asian wide
// and fullwidth characters take two, combining marks and other zero-width
// characters none, and the rest one.
func Width(text string) int {
	width := 0
	for _, character := range text {
		width += RuneWidth(character)
	}
	return width
}

// RuneWidth returns the columns one character takes.
func RuneWidth(character rune) int {
	switch {
	case character == 0x200b || character == 0x200d || character == 0xfeff,
		unicode.In(character, unicode.Mn, unicode.Me, unicode.Cf, unicode.Cc):
		return 0
	case isWideRune(character):
		return 2
	default:
		return 1
	}
}

// wideRanges are the East Asian Wide (W) and Fullwidth (F) blocks of Unicode
// that terminals draw two columns wide, with the emoji blocks.
var wideRanges = [][2]rune{
	{0x1100, 0x115f},   // Hangul Jamo initial consonants
	{0x231a, 0x231b},   // watch, hourglass
	{0x2329, 0x232a},   // angle brackets
	{0x23e9, 0x23ec},   // media controls
	{0x23f0, 0x23f0},   // alarm clock
	{0x23f3, 0x23f3},   // hourglass with flowing sand
	{0x25fd, 0x25fe},   // medium small squares
	{0x2614, 0x2615},   // umbrella, hot beverage
	{0x2648, 0x2653},   // zodiac
	{0x267f, 0x267f},   // wheelchair
	{0x2693, 0x2693},   // anchor
	{0x26a1, 0x26a1},   // high voltage
	{0x26aa, 0x26ab},   // circles
	{0x26bd, 0x26be},   // balls
	{0x26c4, 0x26c5},   // snowman, sun behind cloud
	{0x26ce, 0x26ce},   // ophiuchus
	{0x26d4, 0x26d4},   // no entry
	{0x26ea, 0x26ea},   // church
	{0x26f2, 0x26f3},   // fountain, golf
	{0x26f5, 0x26f5},   // sailboat
	{0x26fa, 0x26fa},   // tent
	{0x26fd, 0x26fd},   // fuel pump
	{0x2705, 0x2705},   // check mark button
	{0x270a, 0x270b},   // fists
	{0x2728, 0x2728},   // sparkles
	{0x274c, 0x274c},   // cross mark
	{0x274e, 0x274e},   // cross mark button
	{0x2753, 0x2755},   // question and exclamation marks
	{0x2757, 0x2757},   // exclamation mark
	{0x2795, 0x2797},   // plus, minus, divide
	{0x27b0, 0x27b0},   // curly loop
	{0x27bf, 0x27bf},   // double curly loop
	{0x2b1b, 0x2b1c},   // large squares
	{0x2b50, 0x2b50},   // star
	{0x2b55, 0x2b55},   // circle
	{0x2e80, 0x303e},   // CJK radicals, Kangxi, CJK symbols and punctuation
	{0x3041, 0x33ff},   // Hiragana, Katakana, Bopomofo, Hangul compatibility, CJK compatibility
	{0x3400, 0x4dbf},   // CJK unified ideographs extension A
	{0x4e00, 0x9fff},   // CJK unified ideographs
	{0xa000, 0xa4cf},   // Yi
	{0xa960, 0xa97f},   // Hangul Jamo extended A
	{0xac00, 0xd7a3},   // Hangul syllables
	{0xf900, 0xfaff},   // CJK compatibility ideographs
	{0xfe10, 0xfe19},   // vertical forms
	{0xfe30, 0xfe6f},   // CJK compatibility forms, small form variants
	{0xff00, 0xff60},   // fullwidth forms
	{0xffe0, 0xffe6},   // fullwidth signs
	{0x16fe0, 0x16fe4}, // ideographic symbols
	{0x17000, 0x18cff}, // Tangut
	{0x1b000, 0x1b2ff}, // Kana supplement and extensions
	{0x1f004, 0x1f004}, // mahjong tile
	{0x1f0cf, 0x1f0cf}, // playing card
	{0x1f18e, 0x1f18e}, // AB button
	{0x1f191, 0x1f19a}, // squared words
	{0x1f200, 0x1f2ff}, // enclosed ideographic supplement
	{0x1f300, 0x1f64f}, // pictographs and emoticons
	{0x1f680, 0x1f6ff}, // transport and map symbols
	{0x1f7e0, 0x1f7eb}, // colored circles and squares
	{0x1f90c, 0x1f9ff}, // supplemental symbols and pictographs
	{0x1fa70, 0x1faff}, // symbols and pictographs extended A
	{0x20000, 0x3fffd}, // CJK unified ideographs extensions B and later
}

func isWideRune(character rune) bool {
	if character < 0x1100 {
		return false
	}
	for _, block := range wideRanges {
		if character < block[0] {
			return false
		}
		if character <= block[1] {
			return true
		}
	}
	return false
}

// Truncate shortens text to at most width columns, ending it with "…"
// when anything is cut. Text already shortened with "..." keeps no dots
// before the "…".
func Truncate(text string, width int) string {
	if Width(text) <= width {
		return text
	}
	if width < 1 {
		return ""
	}
	shortened := strings.HasSuffix(text, "...")
	var builder strings.Builder
	used := 0
	for _, character := range text {
		characterWidth := RuneWidth(character)
		if used+characterWidth > width-1 {
			break
		}
		builder.WriteRune(character)
		used += characterWidth
	}
	kept := builder.String()
	if shortened {
		kept = strings.TrimRight(kept, ".")
	}
	return kept + "…"
}

// Prefix returns the longest start of text that takes at most width columns,
// cut between characters.
func Prefix(text string, width int) string {
	used := 0
	for index, character := range text {
		characterWidth := RuneWidth(character)
		if used+characterWidth > width {
			return text[:index]
		}
		used += characterWidth
	}
	return text
}
