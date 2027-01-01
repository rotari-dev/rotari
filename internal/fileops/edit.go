package fileops

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// MaxEditBytes is the largest file that is edited as text.
const MaxEditBytes = 2 << 20

// ErrNotEditable marks a file whose contents, kind, or owner an edit could not keep.
var ErrNotEditable = errors.New("cannot be edited here")

// ErrChanged is returned by SaveEdit for a file that is no longer what was read.
var ErrChanged = errors.New("the file changed since it was read")

// The line endings of an EditText.
const (
	NewlineLF   = "lf"
	NewlineCRLF = "crlf"
)

const byteOrderMark = "\ufeff"

// EditText is a file's contents to edit. Text has lines that end in "\n" and no byte
// order mark, whatever the file has; SaveEdit puts both back.
type EditText struct {
	Text string `json:"text"`
	// Hash names these contents to SaveEdit.
	Hash    string `json:"hash"`
	Newline string `json:"newline"`
	BOM     bool   `json:"bom"`
}

// ReadEdit reads the regular file at path, an absolute path without symbolic links, to
// edit it. It refuses with ErrNotEditable what SaveEdit could not write back with only
// the edit changed: contents that are not UTF-8 text or that mix line endings, more than
// MaxEditBytes, a file with other hard links or another owner, and a file or directory
// this process may not write.
func ReadEdit(path string) (EditText, error) {
	_, text, err := readEdit(path)
	return text, err
}

// SaveEdit writes text, whose lines end in "\n", as the contents of the file at path and
// returns their hash. It writes only over contents that hash names, or returns
// ErrChanged. The file's line endings, byte order mark, permissions, and group stay. The
// contents go into a temporary file first, renamed to path when whole, so a failure
// leaves the file as it was, and a program that has it open goes on reading what it
// opened. Another program that writes between the check and the rename is not noticed.
func SaveEdit(path, text, hash string) (string, error) {
	if !utf8.ValidString(text) || strings.ContainsAny(text, "\x00\r") {
		return "", fmt.Errorf("%w: the text must be UTF-8 without NUL or carriage returns", ErrNotEditable)
	}
	info, current, err := readEdit(path)
	if err != nil {
		return "", err
	}
	if current.Hash != hash {
		return "", ErrChanged
	}
	if current.Newline == NewlineCRLF {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if current.BOM {
		text = byteOrderMark + text
	}
	if len(text) > MaxEditBytes {
		return "", tooLarge()
	}
	temporary, file, err := createTemporary(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	if err := writeEdit(file, text, info); err != nil {
		_ = os.Remove(temporary)
		return "", err
	}
	// The write took time in which another program may have saved.
	if _, latest, err := readEdit(path); err != nil || latest.Hash != hash {
		_ = os.Remove(temporary)
		if err != nil {
			return "", err
		}
		return "", ErrChanged
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return "", err
	}
	return contentHash([]byte(text)), nil
}

// writeEdit writes text to the new file, which it closes, with the mode and group of the
// file it is to replace.
func writeEdit(file *os.File, text string, replaced fs.FileInfo) error {
	_, err := io.WriteString(file, text)
	if err == nil {
		err = keepGroup(file, replaced)
	}
	if err == nil {
		// After the group, a change of which may clear mode bits.
		err = file.Chmod(replaced.Mode())
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func keepGroup(file *os.File, replaced fs.FileInfo) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	group := replaced.Sys().(*syscall.Stat_t).Gid
	if info.Sys().(*syscall.Stat_t).Gid == group {
		return nil
	}
	if err := file.Chown(-1, int(group)); err != nil {
		return fmt.Errorf("%w: its group could not be kept: %w", ErrNotEditable, err)
	}
	return nil
}

func readEdit(path string) (fs.FileInfo, EditText, error) {
	// A FIFO would make opening wait for a writer.
	info, err := os.Lstat(path)
	if err != nil {
		return nil, EditText{}, err
	}
	if !info.Mode().IsRegular() {
		return nil, EditText{}, &fs.PathError{Op: "edit", Path: path, Err: ErrNotRegular}
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, EditText{}, err
	}
	defer file.Close()
	if info, err = file.Stat(); err != nil {
		return nil, EditText{}, err
	}
	if err := checkEditable(path, info); err != nil {
		return nil, EditText{}, err
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxEditBytes+1))
	if err != nil {
		return nil, EditText{}, err
	}
	text, err := editText(data)
	return info, text, err
}

// checkEditable refuses a file that replacing it would change in more than its contents.
func checkEditable(path string, info fs.FileInfo) error {
	status := info.Sys().(*syscall.Stat_t)
	switch {
	case !info.Mode().IsRegular():
		return &fs.PathError{Op: "edit", Path: path, Err: ErrNotRegular}
	case info.Size() > MaxEditBytes:
		return tooLarge()
	case status.Nlink > 1:
		return fmt.Errorf("%w: it has other hard links, which a save would part it from", ErrNotEditable)
	case int(status.Uid) != os.Geteuid():
		return fmt.Errorf("%w: another user owns it, and a save would make it yours", ErrNotEditable)
	}
	if err := unix.Access(path, unix.W_OK); err != nil {
		return fmt.Errorf("%w: it is not writable: %w", ErrNotEditable, err)
	}
	if err := unix.Access(filepath.Dir(path), unix.W_OK|unix.X_OK); err != nil {
		return fmt.Errorf("%w: its directory is not writable: %w", ErrNotEditable, err)
	}
	return nil
}

func tooLarge() error {
	return fmt.Errorf("%w: it is larger than %d MiB", ErrNotEditable, MaxEditBytes>>20)
}

func editText(data []byte) (EditText, error) {
	if len(data) > MaxEditBytes {
		return EditText{}, tooLarge()
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return EditText{}, fmt.Errorf("%w: it is not UTF-8 text", ErrNotEditable)
	}
	result := EditText{Hash: contentHash(data), Newline: NewlineLF}
	text := string(data)
	text, result.BOM = strings.CutPrefix(text, byteOrderMark)
	if returns := strings.Count(text, "\r"); returns > 0 {
		if pairs := strings.Count(text, "\r\n"); pairs != returns || pairs != strings.Count(text, "\n") {
			return EditText{}, fmt.Errorf("%w: it mixes line endings, which a save would make the same", ErrNotEditable)
		}
		result.Newline = NewlineCRLF
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	result.Text = text
	return result, nil
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
