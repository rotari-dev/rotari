package tableview

import (
	"fmt"
	"path/filepath"
)

// mediaPatterns are the base names of the files IsMediaFile accepts, as
// TablePatterns are written: each extension in lower and upper case.
var mediaPatterns = []string{
	"*.png", "*.PNG", "*.jpg", "*.JPG", "*.jpeg", "*.JPEG", "*.gif", "*.GIF", "*.svg", "*.SVG",
	"*.wav", "*.WAV", "*.mp3", "*.MP3", "*.flac", "*.FLAC", "*.ogg", "*.OGG", "*.oga", "*.OGA",
	"*.opus", "*.OPUS", "*.m4a", "*.M4A",
	"*.mp4", "*.MP4", "*.webm", "*.WEBM", "*.mov", "*.MOV",
}

// IsMediaFile reports whether a file of name name is an image, audio, or
// video file the viewer shows on its own as one row: its path and
// properties, as a directory's Files view lists them.
func IsMediaFile(name string) bool {
	switch MediaKind(name) {
	case "image", "audio", "video":
		return true
	}
	return false
}

// OpenMediaFile reads target, an image, audio, or video file, as a table of
// one row in a directory's Files view columns. Its path cell is the file's
// name, so it resolves from the file's directory (FileBase), the only base
// the table takes.
func OpenMediaFile(target Target) (*Table, error) {
	if !IsMediaFile(target.Path) {
		return nil, fmt.Errorf("%s is not an image, audio, or video file", target.Path)
	}
	info, err := target.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", target.Path)
	}
	directory := filepath.Dir(target.Path)
	file := listedFile{path: filepath.Base(target.Path), size: info.Size(), modified: info.ModTime()}
	source := &directoryTable{
		// The row's properties are probed under the file's directory.
		target:  Target{Path: directory, Roots: target.Roots, FollowLinks: target.FollowLinks},
		listing: Listing{View: ViewFiles},
		files:   []listedFile{file},
		id:      fmt.Sprintf("media\x00%s\x00%d\x00%d", target.Path, info.Size(), info.ModTime().UnixNano()),
	}
	// The caller's bases do not apply: the one path is the file's own name.
	own := Target{Path: target.Path, Roots: target.Roots, FollowLinks: target.FollowLinks}
	return &Table{source: source, target: own}, nil
}
