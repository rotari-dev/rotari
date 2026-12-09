package tableview

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The Web UI offers the Table viewer for every media file it shows as one
// row, and for no other by these patterns.
func TestMediaPatternsListEveryMediaFile(t *testing.T) {
	var want []string
	for extension := range MediaTypes {
		if name := "x" + extension; IsMediaFile(name) {
			want = append(want, "*"+extension, "*"+strings.ToUpper(extension))
		}
	}
	got := slices.Clone(mediaPatterns)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("mediaPatterns = %v, want %v", got, want)
	}
	for _, name := range []string{"plot.png", "CLIP.MP4", "a.wav"} {
		if !slices.ContainsFunc(ViewerPatterns(), func(pattern string) bool {
			matched, _ := filepath.Match(pattern, name)
			return matched
		}) {
			t.Errorf("ViewerPatterns does not offer %s", name)
		}
	}
}
