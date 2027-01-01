package pairruns

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// notesSubcommandFlags are the options that the notes subcommands which share
// no others take; update takes add's without -p, and append and remove the
// common ones.
var notesSubcommandFlags = map[string][]string{
	"add":  {"app", "basedir", "config", "from", "json", "page", "project-name", "title", "url"},
	"list": {"all-basedirs", "basedir", "config", "json", "page", "search"},
	"show": {"basedir", "config", "json", "page", "revision"},
}

// TestCLIFlagPairNotes runs notes add, list, and show with every pair of the
// command's options, in both orders. A pair one of them does not take is
// refused and writes nothing. Each add starts from the same restored state
// and must append exactly its note to the page the options name; list and
// show print the same in both orders.
func TestCLIFlagPairNotes(t *testing.T) {
	covers(t, "RUN-16", "WEB-114", "WEB-115", "WEB-116")
	f := newPairMutationFixture(t)
	runNotes := filepath.Join(f.E.Base, "projects", f.Project, "runs", f.Run, "notes.jsonl")
	baseNotes := filepath.Join(f.E.Base, "notes.jsonl")
	var saved struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if err := json.Unmarshal([]byte(f.E.MustRotari("notes", "add", "--page", f.Run, "--json", "saved").Stdout), &saved); err != nil {
		t.Fatal(err)
	}
	document := filepath.Join(t.TempDir(), "saved.md")
	if err := os.WriteFile(document, []byte("# saved"), 0o600); err != nil {
		t.Fatal(err)
	}
	initial := support.SavePairTree(t, f.E.Root)
	*f.Current = initial
	changed := false
	index := slices.IndexFunc(readPairSchema(t, f.E), func(c pairCommand) bool { return c.Name == "notes" })
	if index < 0 {
		t.Fatal("notes is missing from the schema")
	}
	command := readPairSchema(t, f.E)[index]
	sample := func(flag pairFlag) []string {
		switch flag.Name {
		case "page":
			return []string{"--page", f.Run}
		case "from":
			return []string{"--from", document}
		case "url":
			return []string{"--url", "https://example.com/saved"}
		case "app":
			return []string{"--app", filepath.Dir(document)}
		case "title", "search":
			return []string{"--" + flag.Name, "saved"}
		case "revision":
			return []string{"--revision", "1"}
		}
		return f.Sample(t, flag)
	}
	lines := func(path string) []string {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	for _, pair := range commandFlagPairs(command) {
		for subcommand, flags := range notesSubcommandFlags {
			taken := slices.Contains(flags, pair.A.Name) && slices.Contains(flags, pair.B.Name)
			// One state directory cannot be named beside all of them.
			if subcommand == "list" && pair.A.Name == "all-basedirs" && (pair.B.Name == "basedir" || pair.B.Name == "page") {
				taken = false
			}
			// A note holds one of a document, a link, and an app.
			if held := []string{"from", "url", "app"}; slices.Contains(held, pair.A.Name) && slices.Contains(held, pair.B.Name) {
				taken = false
			}
			t.Run(subcommand+"/"+pair.A.Name+"+"+pair.B.Name, func(t *testing.T) {
				var outputs []string
				for _, order := range [][]pairFlag{{pair.A, pair.B}, {pair.B, pair.A}} {
					args := []string{"notes", subcommand}
					for _, flag := range order {
						args = append(args, sample(flag)...)
					}
					text := "pair note " + order[0].Name + " " + order[1].Name
					if changed {
						initial.Restore(t, f.E.Root, *f.Current)
						changed = false
					}
					switch subcommand {
					case "add":
						args = append(args, text)
						if pairHasFlag(order, "app") {
							args = append(args, "--", "serve", "--app")
						}
					case "show":
						args = append(args, saved.Note.ID)
					}
					result := pairInvoke(t, f.E, args...)
					if subcommand == "add" {
						*f.Current = savePairTree(t, f.E.Root)
						changed = true
					}
					if (result.Code == 0) != taken {
						t.Fatalf("%v = %s; want success %t", args, result, taken)
					}
					if refusal := result.Stderr; result.Code != 0 && !strings.Contains(refusal, "unknown option --") && !strings.Contains(refusal, "cannot be combined") {
						t.Fatalf("%v failed for another reason than its options: %s", args, result)
					}
					outputs = append(outputs, result.Stdout)
					onRun, onPages := lines(runNotes), lines(baseNotes)
					wantRun, wantPages := 1, 0
					if subcommand == "add" && taken {
						added := &wantPages
						where := &onPages
						if pairHasFlag(order, "page") {
							added, where = &wantRun, &onRun
						}
						*added++
						var note struct {
							Text     string `json:"text"`
							Title    string `json:"title"`
							URL      string `json:"url"`
							Document struct {
								Entry string `json:"entry"`
							} `json:"document"`
							App struct {
								Directory string   `json:"directory"`
								Command   []string `json:"command"`
							} `json:"app"`
						}
						if len(*where) != *added || json.Unmarshal([]byte((*where)[*added-1]), &note) != nil || note.Text != text ||
							(note.Title == "saved") != pairHasFlag(order, "title") ||
							(note.URL != "") != pairHasFlag(order, "url") || (note.Document.Entry == "saved.md") != pairHasFlag(order, "from") ||
							(note.App.Directory == filepath.Dir(document) && slices.Equal(note.App.Command, []string{"serve", "--app"})) != pairHasFlag(order, "app") {
							t.Fatalf("notes after %v = %q", args, *where)
						}
					}
					if len(onRun) != wantRun || len(onPages) != wantPages {
						t.Fatalf("%v left %d notes on the run and %d on pages, want %d and %d", args, len(onRun), len(onPages), wantRun, wantPages)
					}
				}
				if subcommand != "add" && outputs[0] != outputs[1] {
					t.Errorf("the two orders print different output:\n%s\n%s", outputs[0], outputs[1])
				}
			})
		}
	}
}
