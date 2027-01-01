// Package logaddress finds http and https addresses in a log, and reads a log
// that grows without reading again what it has read. It knows nothing of jobs
// or of how an address opens.
package logaddress

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Address is an address in a line.
type Address struct {
	Text string
	// Host is the one a cluster of the Python client names after its page's
	// address, which is on the host of the script.
	Host string
	// OfHost is set where the address may be on the host that printed it: a
	// loopback one, or one with a port.
	OfHost bool
}

// lineLimit is how many characters a line may have to be searched, as in the
// log dialog (web_app_logs.js), whose rules on what an address is these are.
const lineLimit = 4096

var (
	addressForm = regexp.MustCompile("(?i)https?://[^\\s\"'`<>\\\\^{}|\\x00-\\x1f\\x7f]+")
	origin      = regexp.MustCompile(`^[^:]+://[^/?#]*`)
	clusterPage = regexp.MustCompile(`^rotari: (?:Spark|Dask|Ray)'s page: \S+ on (\S+)\s*$`)
)

// Find returns the addresses in line.
func Find(line string) []Address {
	if !strings.Contains(line, "://") || utf8.RuneCountInString(line) > lineLimit {
		return nil
	}
	var found []Address
	for _, text := range addressForm.FindAllString(line, -1) {
		text = trimSentence(text)
		parsed, err := url.Parse(text)
		if err != nil {
			// A browser opens an address whose path has a stray %. One of a job's host
			// is left out, since rotari itself would have to open it.
			if parsed, err = url.Parse(origin.FindString(text)); err != nil || parsed.Port() != "" || IsLoopback(parsed.Hostname()) {
				continue
			}
		}
		if parsed.Hostname() == "" {
			continue
		}
		if port := parsed.Port(); port != "" {
			if number, err := strconv.Atoi(port); err != nil || number > 65535 {
				continue
			}
		}
		address := Address{Text: text, OfHost: parsed.Port() != ""}
		if IsLoopback(parsed.Hostname()) {
			address.OfHost = true
			if match := clusterPage.FindStringSubmatch(line); match != nil {
				address.Host = match[1]
			}
		}
		found = append(found, address)
	}
	return found
}

// IsLoopback says whether name is this host to whoever reads it: a loopback
// address, or the one that stands for every address of a host.
func IsLoopback(name string) bool {
	ip := net.ParseIP(name)
	return strings.EqualFold(name, "localhost") || ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

// trimSentence removes what ends the sentence around an address, or closes a
// bracket opened before it.
func trimSentence(text string) string {
	for text != "" {
		last := text[len(text)-1]
		open := map[byte]string{')': "(", ']': "["}[last]
		if !strings.ContainsRune(".,:;!?*", rune(last)) &&
			(open == "" || strings.Count(text, string(last)) <= strings.Count(text, open)) {
			break
		}
		text = text[:len(text)-1]
	}
	return text
}

// Found is an address where a log first has it, at a line counted from 1.
type Found struct {
	Address
	Line int
	// Context is what the line says around the address (see Context).
	Context string
}

// contextBefore and contextAfter are how many characters Context keeps.
const (
	contextBefore = 100
	contextAfter  = 60
)

var (
	escapeSequence = regexp.MustCompile(`\x1b(?:\[[0-9:;<=>?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)
	blanks         = regexp.MustCompile(`[\s\x00-\x1f\x7f]+`)
)

// Context returns what line says around address, with "…" in its place, or ""
// when it says nothing else. Terminal colours are left out, and so is what a
// carriage return wrote over. The page does the same for a static export
// (logAddressContext in web_app_run_links.js).
func Context(line, address string) string {
	line = escapeSequence.ReplaceAllString(line, "")
	for _, part := range strings.Split(line, "\r") {
		if strings.Contains(part, address) {
			line = part
			break
		}
	}
	before, after, _ := strings.Cut(line, address)
	before = strings.TrimLeft(blanks.ReplaceAllString(before, " "), " ")
	after = strings.TrimRight(blanks.ReplaceAllString(after, " "), " ")
	if !strings.ContainsFunc(before+after, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
		return ""
	}
	if runes := []rune(before); len(runes) > contextBefore {
		before = "…" + string(runes[len(runes)-contextBefore:])
	}
	if runes := []rune(after); len(runes) > contextAfter {
		after = string(runes[:contextAfter]) + "…"
	}
	return before + "…" + after
}

const (
	// foundLimit is how many different addresses are kept of one log.
	foundLimit = 50
	// bufferSize is longer than any line that is searched.
	bufferSize = 64 << 10
	// checkEvery is how much is read between looks at the time.
	checkEvery = 1 << 20
)

// Reader finds the addresses of one log, each once. Read goes on where the last
// one stopped.
type Reader struct {
	path   string
	file   os.FileInfo
	offset int64
	// line is how many lines end before offset, and inLong is set while offset
	// is within a line too long to search.
	line   int
	inLong bool
	found  []Found
	seen   map[Address]bool
	more   int
}

// NewReader returns a reader of the log at path, which need not exist yet.
func NewReader(path string) *Reader { return &Reader{path: path} }

// Found returns what Read found, in the log's order, and how many more
// different addresses it has.
func (reader *Reader) Found() (found []Found, more int) { return reader.found, reader.more }

// Read searches what the log has beyond the last Read, and returns false when
// until came first. A last line without its end is searched only when ended says
// that no more follows, as the rest of an address may not be written yet.
func (reader *Reader) Read(until time.Time, ended bool) (bool, error) {
	file, err := os.Open(reader.path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", reader.path)
	}
	if reader.file != nil && (!os.SameFile(reader.file, info) || info.Size() < reader.offset) {
		// Another log, such as one written again from its start.
		*reader = Reader{path: reader.path}
	}
	reader.file = info
	if info.Size() == reader.offset {
		return true, nil
	}
	if _, err := file.Seek(reader.offset, io.SeekStart); err != nil {
		return false, err
	}
	buffered := bufio.NewReaderSize(file, bufferSize)
	for unchecked := 0; ; {
		part, err := buffered.ReadSlice('\n')
		switch {
		case err == nil:
			reader.line++
			if !reader.inLong {
				reader.search(string(part[:len(part)-1]), reader.line)
			}
			reader.inLong = false
			reader.offset += int64(len(part))
		case errors.Is(err, bufio.ErrBufferFull):
			reader.inLong = true
			reader.offset += int64(len(part))
		case errors.Is(err, io.EOF):
			if ended && !reader.inLong {
				reader.search(string(part), reader.line+1)
			}
			return true, nil
		default:
			return false, err
		}
		if unchecked += len(part); unchecked >= checkEvery {
			if unchecked = 0; time.Now().After(until) {
				return false, nil
			}
		}
	}
}

func (reader *Reader) search(line string, number int) {
	for _, address := range Find(line) {
		if reader.seen[address] {
			continue
		}
		if reader.seen == nil {
			reader.seen = map[Address]bool{}
		}
		if len(reader.found) == foundLimit {
			// Not remembered, so one that repeats counts each time; a log with so
			// many has one for each thing it names.
			reader.more++
			continue
		}
		reader.seen[address] = true
		reader.found = append(reader.found, Found{Address: address, Line: number, Context: Context(line, address.Text)})
	}
}
