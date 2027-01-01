package tableview

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
)

// mediaFormats are the formats a file whose name has no registered format can be
// shown in as media, by the name a reader chooses, with the extension that
// MediaTypes and Probe know each by.
var mediaFormats = map[string]string{
	"png": ".png", "jpeg": ".jpg", "gif": ".gif", "svg": ".svg",
	"wav": ".wav", "mp3": ".mp3", "flac": ".flac", "ogg": ".ogg", "m4a": ".m4a",
	"mp4": ".mp4", "webm": ".webm", "mov": ".mov",
	"pdf": ".pdf",
}

// MediaFormatType is the content type of a media format a reader chose, and
// whether there is one of that name.
func MediaFormatType(format string) (string, bool) {
	extension, ok := mediaFormats[format]
	return MediaTypes[extension], ok
}

// Contents is what the start of a file says about it, for a file whose name does
// not say how to open it.
type Contents struct {
	// Format is the media format the file starts as, or "".
	Format string
	// Properties are the file's in that format, or nil without one.
	Properties *Properties
	// Binary reports a file that is not text: a media format other than SVG, or
	// a NUL byte at its start.
	Binary bool
}

// detectBytes bounds how much of a file's start Detect reads.
const detectBytes = 64 << 10

// Detect reads the start of the target, a regular file.
func (target Target) Detect() (Contents, error) {
	file, err := target.open(target.Path)
	if err != nil {
		return Contents{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Contents{}, err
	}
	if !info.Mode().IsRegular() {
		return Contents{}, fmt.Errorf("%s is not a regular file", filepath.Base(target.Path))
	}
	head := headerReader{file: file, size: info.Size()}.read(0, detectBytes)
	contents := Contents{Format: detectMedia(head)}
	contents.Binary = contents.Format != "" && contents.Format != "svg" || bytes.IndexByte(head, 0) >= 0
	if contents.Format != "" {
		properties := Probe(file, info.Size(), mediaFormats[contents.Format])
		contents.Properties = &properties
	}
	return contents, nil
}

// detectMedia names the media format whose signature head starts with, or "".
func detectMedia(head []byte) string {
	starts := func(prefix string) bool { return bytes.HasPrefix(head, []byte(prefix)) }
	switch {
	case starts("\x89PNG\r\n\x1a\n"):
		return "png"
	case starts("\xff\xd8\xff"):
		return "jpeg"
	case starts("GIF87a"), starts("GIF89a"):
		return "gif"
	case starts("%PDF-"):
		return "pdf"
	case starts("RIFF") && len(head) >= 12 && string(head[8:12]) == "WAVE":
		return "wav"
	case starts("fLaC"):
		return "flac"
	case starts("OggS"):
		return "ogg"
	case starts("ID3"):
		return "mp3"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return detectMP4(string(head[8:12]))
	case starts("\x1a\x45\xdf\xa3"):
		// Matroska starts the same way; only its document type tells WebM.
		if bytes.Contains(head[:min(len(head), 64)], []byte("webm")) {
			return "webm"
		}
		return ""
	}
	if frame, ok := parseMPEGFrame(head); ok && frame.length+4 <= len(head) {
		// A second frame where the first ends rules out a false sync.
		if _, ok := parseMPEGFrame(head[frame.length:]); ok {
			return "mp3"
		}
	}
	if isSVG(head) {
		return "svg"
	}
	return ""
}

// detectMP4 names the format of an ISO media file by its major brand. Other
// brands, such as HEIC's, are of formats the viewer does not show.
func detectMP4(brand string) string {
	switch brand {
	case "qt  ":
		return "mov"
	case "M4A ", "M4B ":
		return "m4a"
	case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "mp41", "mp42", "avc1", "M4V ", "MSNV", "dash":
		return "mp4"
	}
	return ""
}

// isSVG reports whether head is XML whose first element is svg.
func isSVG(head []byte) bool {
	if !bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))), []byte("<")) {
		return false
	}
	decoder := xml.NewDecoder(bytes.NewReader(head))
	decoder.Strict = false
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if start, ok := token.(xml.StartElement); ok {
			return strings.EqualFold(start.Name.Local, "svg")
		}
	}
}
