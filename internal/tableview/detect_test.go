package tableview

import (
	"os"
	"path/filepath"
	"testing"
)

// Each sample is read under a name that says nothing about it.
func TestDetectReadsContentsNotNames(t *testing.T) {
	directory := t.TempDir()
	detect := func(content []byte) Contents {
		t.Helper()
		path := filepath.Join(directory, "sample.xyz")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		contents, err := Target{Path: path, Roots: []string{directory}}.Detect()
		if err != nil {
			t.Fatal(err)
		}
		return contents
	}
	for name, want := range map[string]string{
		"pcm16.wav": "wav", "tone.flac": "flac", "cbr.mp3": "mp3", "vbr.mp3": "mp3", "mpeg2.mp3": "mp3",
		"speech.opus": "ogg", "vorbis.ogg": "ogg", "aac.m4a": "m4a",
		"clip.mp4": "mp4", "clip.mov": "mov", "clip.webm": "webm",
	} {
		content, err := os.ReadFile(filepath.Join("testdata", "media", name))
		if err != nil {
			t.Fatal(err)
		}
		got := detect(content)
		if got.Format != want || !got.Binary || got.Properties == nil || got.Properties.Duration == 0 {
			t.Errorf("%s = %+v, want %s with its duration", name, got, want)
		}
	}
	for content, want := range map[string]Contents{
		"\x89PNG\r\n\x1a\n":                      {Format: "png", Binary: true},
		"\xff\xd8\xff\xe0":                       {Format: "jpeg", Binary: true},
		"GIF89a":                                 {Format: "gif", Binary: true},
		"%PDF-1.7\n":                             {Format: "pdf", Binary: true},
		"<?xml version='1.0'?>\n<svg width='2'>": {Format: "svg"},
		"\x00\x00\x00\x18ftypheic\x00":           {Binary: true},
		"\x1a\x45\xdf\xa3\x42\x82\x88matroska":   {},
		"PK\x03\x04\x00\x00":                     {Binary: true},
		"<html></html>":                          {},
		"a,b\n1,2\n":                             {},
		"RIFF notes\n":                           {},
		"":                                       {},
	} {
		if got := detect([]byte(content)); got.Format != want.Format || got.Binary != want.Binary {
			t.Errorf("%q = %+v, want %+v", content, got, want)
		}
	}
}

func TestMediaFormatsHaveAContentType(t *testing.T) {
	kinds := map[string]bool{}
	for format := range mediaFormats {
		contentType, ok := MediaFormatType(format)
		if !ok || contentType == "" {
			t.Errorf("%s has no content type", format)
		}
		kinds[contentType] = true
	}
	for extension, contentType := range MediaTypes {
		if !kinds[contentType] {
			t.Errorf("no format shows %s (%s)", extension, contentType)
		}
	}
	if _, ok := MediaFormatType("html"); ok {
		t.Error("html is a media format")
	}
}
