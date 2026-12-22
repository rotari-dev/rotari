package joblist

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/textwidth"
)

func TestShortenTextCutsWholeCharactersByDisplayWidth(t *testing.T) {
	for _, test := range []struct {
		value string
		max   int
		want  string
	}{
		{"echo hello", 40, "echo hello"},
		{"abcdefghij", 8, "abcde..."},
		{"abcdefghij", 3, "abc"},
		{"python train.py --name とても長いジョブの名前", 30, "python train.py --name とて..."},
		{"とても長いジョブの名前", 10, "とても..."},
		{"とても長い", 10, "とても長い"},
		{"とても長い", 2, "と"},
	} {
		got := ShortenText(test.value, test.max)
		if got != test.want {
			t.Errorf("ShortenText(%q, %d) = %q, want %q", test.value, test.max, got, test.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("ShortenText(%q, %d) = %q is not valid UTF-8", test.value, test.max, got)
		}
		if width := textwidth.Width(got); width > test.max {
			t.Errorf("ShortenText(%q, %d) = %q takes %d columns", test.value, test.max, got, width)
		}
		if strings.HasSuffix(got, "...") && textwidth.Width(got) < test.max-1 {
			t.Errorf("ShortenText(%q, %d) = %q wastes columns", test.value, test.max, got)
		}
	}
}
