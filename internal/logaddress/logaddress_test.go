package logaddress

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFind(t *testing.T) {
	for line, want := range map[string][]Address{
		"no address":                                                nil,
		"see https://wandb.ai/a/b/runs/c.":                          {{Text: "https://wandb.ai/a/b/runs/c"}},
		"(http://a.example/x_(y)) and 'http://b.example/'":          {{Text: "http://a.example/x_(y)"}, {Text: "http://b.example/"}},
		"\x1b[32mhttp://127.0.0.1:8888/lab?token=a\x1b[0m":          {{Text: "http://127.0.0.1:8888/lab?token=a", OfHost: true}},
		"HTTP://LOCALHOST/":                                         {{Text: "HTTP://LOCALHOST/", OfHost: true}},
		"http://[::1]:8000, http://0.0.0.0":                         {{Text: "http://[::1]:8000", OfHost: true}, {Text: "http://0.0.0.0", OfHost: true}},
		"https://a.example/%zz http://localhost/%zz http://b:1/%zz": {{Text: "https://a.example/%zz"}},
		"http://gpu-03:8000":                                        {{Text: "http://gpu-03:8000", OfHost: true}},
		"http:// http://a.example:99999/ http://%":                  nil,
		"rotari: Spark's page: http://127.0.0.1:4040 on login01":    {{Text: "http://127.0.0.1:4040", Host: "login01", OfHost: true}},
		"rotari: Spark's page: http://login01:4040 on login01":      {{Text: "http://login01:4040", OfHost: true}},
		"x rotari: Spark's page: http://127.0.0.1:4040 on login01":  {{Text: "http://127.0.0.1:4040", OfHost: true}},
		strings.Repeat("あ", lineLimit-19) + " http://a.example/":    {{Text: "http://a.example/"}},
		strings.Repeat("x", lineLimit) + " http://a.example/":       nil,
	} {
		if got := Find(line); !reflect.DeepEqual(got, want) {
			t.Errorf("%.80q = %+v, want %+v", line, got, want)
		}
	}
}

func TestReaderGoesOnWhereItStopped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output")
	later := time.Now().Add(time.Hour)
	reader := NewReader(path)
	write := func(flag int, text string) {
		t.Helper()
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|flag, 0o600)
		if err == nil {
			_, err = file.WriteString(text)
		}
		if err == nil {
			err = file.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, ended bool, want ...string) {
		t.Helper()
		if done, err := reader.Read(later, ended); !done || err != nil {
			t.Fatalf("%s: %v, %v", step, done, err)
		}
		found, more := reader.Found()
		var got []string
		for _, address := range found {
			got = append(got, fmt.Sprintf("%d %s", address.Line, address.Text))
		}
		if !reflect.DeepEqual(got, want) || more != 0 {
			t.Errorf("%s: found %q and %d more, want %q", step, got, more, want)
		}
	}
	check("no log yet", false)
	write(os.O_APPEND, "start\nhttp://a.example/\nhttp://127.0.0.1:88")
	check("half an address", false, "2 http://a.example/")
	write(os.O_APPEND, "88/\nhttp://a.example/\n")
	check("the rest, and one known", false, "2 http://a.example/", "3 http://127.0.0.1:8888/")
	// One line longer than the buffer, in two parts.
	write(os.O_APPEND, "http://long.example/ "+strings.Repeat("x", 2*bufferSize))
	check("a long line", false, "2 http://a.example/", "3 http://127.0.0.1:8888/")
	write(os.O_APPEND, " http://long.example/\nhttp://b.example/")
	check("after the long line", false, "2 http://a.example/", "3 http://127.0.0.1:8888/")
	check("ended without a newline", true, "2 http://a.example/", "3 http://127.0.0.1:8888/", "6 http://b.example/")
	write(os.O_TRUNC, "http://c.example/\n")
	check("written again", false, "1 http://c.example/")
}

func TestReaderStopsInTimeAndAtItsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output")
	var text strings.Builder
	for index := range foundLimit + 7 {
		fmt.Fprintf(&text, "http://a.example/%d\n", index)
	}
	for text.Len() < 3*checkEvery {
		text.WriteString(strings.Repeat("x", 1000) + "\n")
	}
	if err := os.WriteFile(path, []byte(text.String()+"end\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := NewReader(path)
	reads := 1
	for ; ; reads++ {
		done, err := reader.Read(time.Time{}, true)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	if found, more := reader.Found(); reads != 3 || len(found) != foundLimit || more != 7 {
		t.Errorf("%d reads found %d and %d more, want 3, %d, 7", reads, len(found), more, foundLimit)
	}
	if _, err := NewReader(t.TempDir()).Read(time.Time{}, true); err == nil {
		t.Error("a directory was read as a log")
	}
}

func TestContext(t *testing.T) {
	const address = "https://a.example/"
	long := strings.Repeat("あ", 200)
	for line, want := range map[string]string{
		address:                      "",
		"(" + address + ").":         "",
		"  View run at " + address:   "View run at …",
		"see\t" + address + ", now ": "see …, now",
		"\x1b[32mINFO\x1b[0m: " + address + "\x1b[0m":         "INFO: …",
		" 10%\r 20%\rat " + address + "\r 30%":                "at …",
		"\x1b]8;;" + address + "\x1b\\the docs\x1b]8;;\x1b\\": "the docs…",
		long + address + long:                                 "…" + strings.Repeat("あ", contextBefore) + "…" + strings.Repeat("あ", contextAfter) + "…",
	} {
		if got := Context(line, address); got != want {
			t.Errorf("%q = %q, want %q", line, got, want)
		}
	}
}
