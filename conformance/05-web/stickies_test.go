package web

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/notification"
)

// Sticky notes saved through the Web API belong to their page, outlive the
// server, and are listed by `rotari stickies list`; a read-only server shows them
// but refuses to change them, and invalid notes are refused.
func TestWebStickiesAreSharedWithTheCLI(t *testing.T) {
	covers(t, "WEB-62")
	e := support.NewEnv(t)
	base := e.StartWeb()
	note := map[string]any{"id": "n1", "text": "re-run seed 2", "color": "pink", "x": 40, "y": 60}
	if response := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": "projects/demo", "notes": []any{note}}); response.Status != 200 {
		t.Fatalf("POST /api/stickies = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/stickies?page=projects/other"); response.Status != 200 || strings.Contains(response.Body, "seed 2") {
		t.Fatalf("another page = %d: %s", response.Status, response.Body)
	}
	all := e.HTTPGet(base + "/api/stickies")
	if all.Status != 200 || !strings.Contains(all.Body, "projects/demo") || !strings.Contains(all.Body, `"created_at":"20`) {
		t.Fatalf("GET /api/stickies without a page = %d: %s", all.Status, all.Body)
	}
	bad := map[string]any{"id": "n2", "text": "", "color": "red", "x": 0, "y": 0}
	if response := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": "p", "notes": []any{bad}}); response.Status != 400 {
		t.Fatalf("invalid note = %d: %s", response.Status, response.Body)
	}

	readOnly := e.StartWeb("--allow-control=false")
	if response := e.HTTPPostJSON(readOnly+"/api/stickies", map[string]any{"page": "p", "notes": []any{}}); response.Status != 403 {
		t.Fatalf("read-only POST = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(readOnly + "/api/stickies?page=projects/demo"); response.Status != 200 || !strings.Contains(response.Body, "re-run seed 2") {
		t.Fatalf("read-only GET = %d: %s", response.Status, response.Body)
	}

	listed := e.Rotari("stickies", "list")
	if listed.Code != 0 || !strings.Contains(listed.Stdout, "projects/demo") || !strings.Contains(listed.Stdout, "re-run seed 2") {
		t.Fatalf("rotari stickies list = %d: %s%s", listed.Code, listed.Stdout, listed.Stderr)
	}
	jsonList := e.Rotari("stickies", "list", "--json", "--page", "projects/demo")
	var decoded struct {
		Pages []struct {
			Page  string `json:"page"`
			Notes []struct {
				Text string `json:"text"`
			} `json:"notes"`
		} `json:"pages"`
	}
	if err := json.Unmarshal([]byte(jsonList.Stdout), &decoded); err != nil || len(decoded.Pages) != 1 || decoded.Pages[0].Notes[0].Text != "re-run seed 2" {
		t.Fatalf("rotari stickies list --json = %v: %s", err, jsonList.Stdout)
	}
	if none := e.Rotari("stickies", "list", "--page", "projects/none"); none.Code != 0 || !strings.Contains(none.Stdout, "No sticky notes found.") {
		t.Fatalf("rotari stickies list --page of an empty page = %d: %s", none.Code, none.Stdout)
	}
}

// A note's last update time is the server's: a save that changes a note's
// text or colour sets it to the time of the save, moving or resizing a note
// keeps it whatever the browser sends, a note new to the page gets its
// creation time, and a note stored without one reads as its creation time.
// `rotari stickies list` shows it and lists the page with the most recently
// updated note first and each page's notes most recently updated first, in
// text and in JSON.
func TestStickyNotesKeepTheirLastUpdateTime(t *testing.T) {
	covers(t, "WEB-62")
	e := support.NewEnv(t)
	const old, older, created = "2020-06-15T12:00:00Z", "2019-06-15T12:00:00Z", "2021-06-15T12:00:00Z"
	note := func(id, text, color, createdAt string) map[string]any {
		return map[string]any{"id": id, "text": text, "color": color, "x": 10, "y": 10, "created_at": createdAt}
	}
	stored, err := json.Marshal(map[string]any{"pages": map[string]any{
		"project/zeta": []any{
			note("moved", "moved note", "yellow", old),
			note("edited", "before the edit", "yellow", old),
			note("recolored", "recolored note", "yellow", old),
		},
		"project/alpha": []any{note("untouched", "untouched note", "green", older)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.Base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.Base, "stickies.json"), stored, 0o644); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	moved := note("moved", "moved note", "yellow", old)
	moved["x"], moved["width"], moved["updated_at"] = 200, 300, "2030-01-01T00:00:00Z"
	before := time.Now().Add(-time.Second)
	response := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": "project/zeta", "notes": []any{
		moved,
		note("edited", "after the edit", "yellow", old),
		note("recolored", "recolored note", "pink", old),
		note("new", "new note", "blue", created),
	}})
	var saved struct {
		Notes []struct {
			ID        string `json:"id"`
			UpdatedAt string `json:"updated_at"`
		} `json:"notes"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &saved) != nil || len(saved.Notes) != 4 {
		t.Fatalf("POST /api/stickies = %d: %s", response.Status, response.Body)
	}
	updated := map[string]string{}
	for _, entry := range saved.Notes {
		updated[entry.ID] = entry.UpdatedAt
	}
	if updated["moved"] != old || updated["new"] != created {
		t.Errorf("moved note updated_at = %q, want %q; new note updated_at = %q, want %q", updated["moved"], old, updated["new"], created)
	}
	for _, id := range []string{"edited", "recolored"} {
		if at, err := time.Parse(time.RFC3339, updated[id]); err != nil || at.Before(before) {
			t.Errorf("%s note updated_at = %q, want the time of the save", id, updated[id])
		}
	}
	if response := e.HTTPGet(base + "/api/stickies?page=project/alpha"); response.Status != 200 || !strings.Contains(response.Body, `"updated_at":"`+older+`"`) {
		t.Errorf("a note stored without updated_at = %d: %s", response.Status, response.Body)
	}

	listed := e.Rotari("stickies", "list")
	order := []string{"=== project/zeta ===", "after the edit", "recolored note", "new note", "moved note", "=== project/alpha ===", "untouched note"}
	at := 0
	for _, want := range order {
		found := strings.Index(listed.Stdout[at:], want)
		if found < 0 {
			t.Fatalf("rotari stickies list = %d: %q not in order %q:\n%s%s", listed.Code, want, order, listed.Stdout, listed.Stderr)
		}
		at += found + len(want)
	}
	for _, line := range strings.Split(listed.Stdout, "\n") {
		if strings.Contains(line, "moved note") && !strings.Contains(line, "2020-06-15") || strings.Contains(line, "untouched note") && !strings.Contains(line, "2019-06-15") {
			t.Errorf("rotari stickies list does not show the last update time: %q", line)
		}
	}
	var decoded struct {
		Pages []struct {
			Page  string `json:"page"`
			Notes []struct {
				ID string `json:"id"`
			} `json:"notes"`
		} `json:"pages"`
	}
	jsonList := e.Rotari("stickies", "list", "--json")
	if err := json.Unmarshal([]byte(jsonList.Stdout), &decoded); err != nil {
		t.Fatalf("rotari stickies list --json = %v: %s", err, jsonList.Stdout)
	}
	var jsonOrder []string
	for _, entry := range decoded.Pages {
		for _, listedNote := range entry.Notes {
			jsonOrder = append(jsonOrder, entry.Page+":"+listedNote.ID)
		}
	}
	if want := "project/zeta:edited project/zeta:recolored project/zeta:new project/zeta:moved project/alpha:untouched"; strings.Join(jsonOrder, " ") != want {
		t.Errorf("rotari stickies list --json order = %q, want %q", jsonOrder, want)
	}
}

// Searching sticky notes finds the notes whose text holds every word, ignoring
// case, across pages or within one page, the same way through the Web API and
// `rotari stickies list --search`; an empty search is refused rather than listing
// everything.
func TestWebStickiesAreSearchable(t *testing.T) {
	covers(t, "WEB-62")
	e := support.NewEnv(t)
	base := e.StartWeb()
	save := func(page string, notes ...map[string]any) {
		t.Helper()
		items := []any{}
		for _, note := range notes {
			items = append(items, note)
		}
		if response := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": page, "notes": items}); response.Status != 200 {
			t.Fatalf("POST /api/stickies = %d: %s", response.Status, response.Body)
		}
	}
	save("projects/demo",
		map[string]any{"id": "a", "text": "Re-run SEED 2", "color": "pink", "x": 0, "y": 0},
		map[string]any{"id": "b", "text": "seed only", "color": "blue", "x": 0, "y": 0})
	save("projects/other", map[string]any{"id": "c", "text": "re-run later", "color": "green", "x": 0, "y": 0})

	if response := e.HTTPGet(base + "/api/stickies?q=SEED+re-run"); response.Status != 200 ||
		!strings.Contains(response.Body, "Re-run SEED 2") || strings.Contains(response.Body, "seed only") || strings.Contains(response.Body, "re-run later") {
		t.Fatalf("search across pages = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/stickies?page=projects/demo&q=seed"); response.Status != 200 ||
		!strings.Contains(response.Body, "seed only") || !strings.Contains(response.Body, "Re-run SEED 2") {
		t.Fatalf("search within a page = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/stickies?page=projects/other&q=seed"); response.Status != 200 || strings.Contains(response.Body, "later") || !strings.Contains(response.Body, `"notes":[]`) {
		t.Fatalf("search without a match = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/stickies?q="); response.Status != 400 {
		t.Fatalf("empty search = %d: %s", response.Status, response.Body)
	}

	found := e.Rotari("stickies", "list", "--search", "later")
	if found.Code != 0 || !strings.Contains(found.Stdout, "projects/other") || strings.Contains(found.Stdout, "seed") {
		t.Fatalf("rotari stickies list --search = %d: %s%s", found.Code, found.Stdout, found.Stderr)
	}
	if none := e.Rotari("stickies", "list", "--search", "later", "--page", "projects/demo"); none.Code != 0 || !strings.Contains(none.Stdout, "No sticky notes found.") {
		t.Fatalf("rotari stickies list --search with --page = %d: %s", none.Code, none.Stdout)
	}
	if empty := e.Rotari("stickies", "list", "--search", " "); empty.Code == 0 || !strings.Contains(empty.Stderr, "--search") {
		t.Fatalf("empty --search = %d: %s%s", empty.Code, empty.Stdout, empty.Stderr)
	}
}

// `rotari stickies add` puts a note on a page next to the notes already
// there, and the Web UI's save, which says which notes it has seen, keeps that
// note instead of dropping it. Without --page the note goes on the page of
// the project named by -p or ROTARI_PROJECT_NAME, or else on /. Text and page
// are required, add takes no list option, list takes no -p, and `rotari stickies`
// needs list or add.
func TestCLIStickyIsKeptByWebSaves(t *testing.T) {
	covers(t, "WEB-68")
	e := support.NewEnv(t)
	base := e.StartWeb()
	mine := map[string]any{"id": "mine", "text": "look at seed 2", "color": "pink", "x": 40, "y": 60}
	if response := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": "project/demo", "notes": []any{mine}}); response.Status != 200 {
		t.Fatalf("POST /api/stickies = %d: %s", response.Status, response.Body)
	}
	put := e.Rotari("stickies", "add", "--page", "project/demo", "re-ran seed 2; see the last column")
	if put.Code != 0 || !strings.Contains(put.Stdout, "on page project/demo") {
		t.Fatalf("rotari stickies add = %d: %s%s", put.Code, put.Stdout, put.Stderr)
	}
	home := e.Rotari("stickies", "add", "for", "the", "home", "page")
	if home.Code != 0 || !strings.Contains(home.Stdout, "on page /.") {
		t.Fatalf("rotari stickies add without --page = %d: %s%s", home.Code, home.Stdout, home.Stderr)
	}
	if response := e.HTTPGet(base + "/api/stickies?page=/"); !strings.Contains(response.Body, `"text":"for the home page"`) {
		t.Fatalf("home page notes: %s", response.Body)
	}
	for _, project := range []struct {
		env  *support.Env
		args []string
		page string
	}{
		{e, []string{"-p", "other"}, "project/other"},
		{e.WithVar("ROTARI_PROJECT_NAME", "other"), nil, "project/other"},
		{e, []string{"-p", "other", "--page", "jobs"}, "jobs"},
	} {
		args := append(append([]string{"stickies", "add"}, project.args...), "for", "a", "project")
		if put := project.env.Rotari(args...); put.Code != 0 || !strings.Contains(put.Stdout, "on page "+project.page+".") {
			t.Errorf("rotari %v = %d: %s%s, want the note on %s", args, put.Code, put.Stdout, put.Stderr, project.page)
		}
	}

	mine["x"] = 200
	saved := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": "project/demo", "notes": []any{mine}, "seen": []string{"mine"}})
	if saved.Status != 200 || !strings.Contains(saved.Body, "re-ran seed 2") {
		t.Fatalf("POST with seen = %d: %s", saved.Status, saved.Body)
	}
	listed := e.Rotari("stickies", "list", "--page", "project/demo", "--json")
	var decoded struct {
		Pages []struct {
			Notes []struct {
				ID   string  `json:"id"`
				Text string  `json:"text"`
				X    float64 `json:"x"`
			} `json:"notes"`
		} `json:"pages"`
	}
	if err := json.Unmarshal([]byte(listed.Stdout), &decoded); err != nil || len(decoded.Pages) != 1 || len(decoded.Pages[0].Notes) != 2 ||
		decoded.Pages[0].Notes[0].X != 200 || decoded.Pages[0].Notes[1].Text != "re-ran seed 2; see the last column" {
		t.Fatalf("notes after a save with seen = %v: %s", err, listed.Stdout)
	}
	added := decoded.Pages[0].Notes[1].ID
	if response := e.HTTPPostJSON(base+"/api/stickies", map[string]any{"page": "project/demo", "notes": []any{mine}, "seen": []string{"mine", added}}); response.Status != 200 || strings.Contains(response.Body, "re-ran") {
		t.Fatalf("POST that removes a seen note = %d: %s", response.Status, response.Body)
	}

	for _, args := range [][]string{{"stickies"}, {"stickies", "add"}, {"stickies", "add", " "}, {"stickies", "add", "--page", "", "x"}, {"stickies", "add", "--json", "x"}, {"stickies", "add", "-p", "../x", "x"}, {"stickies", "list", "-p", "demo"}, {"stickies", "list", "--notify"}} {
		if refused := e.Rotari(args...); refused.Code == 0 {
			t.Errorf("rotari %v succeeded: %s", args, refused.Stdout)
		}
	}
}

func TestCLIStickyNotifyAddsUnreadInboxEntry(t *testing.T) {
	covers(t, "WEB-69")
	covers(t, "NOT-3")
	e := support.NewEnv(t)
	base := e.StartWeb()
	put := e.Rotari("stickies", "add", "--notify", "-p", "demo", "please review the latest result")
	if put.Code != 0 || !strings.Contains(put.Stdout, "added an inbox notification") {
		t.Fatalf("rotari stickies add --notify = %d: %s%s", put.Code, put.Stdout, put.Stderr)
	}

	web := e.HTTPGet(base + "/api/notifications?basedirs=" + notification.WebBaseDirID(e.Base))
	var inbox struct {
		Entries []struct {
			Title string `json:"title"`
			Body  string `json:"body"`
			URL   string `json:"url"`
		} `json:"entries"`
	}
	if web.Status != 200 || json.Unmarshal([]byte(web.Body), &inbox) != nil || len(inbox.Entries) != 1 {
		t.Fatalf("GET /api/notifications = %d: %s", web.Status, web.Body)
	}
	if inbox.Entries[0].Title != "rotari: new sticky note" ||
		!strings.Contains(inbox.Entries[0].Body, "Page: project/demo") ||
		!strings.Contains(inbox.Entries[0].Body, "please review the latest result") || inbox.Entries[0].URL != "" {
		t.Fatalf("inbox entry = %#v", inbox.Entries[0])
	}

	listed := e.Rotari("notifications", "--basedir", e.Base, "--json", "--unread")
	var messages []struct {
		Project string `json:"project"`
		RunID   string `json:"run_id"`
		Page    string `json:"page"`
		Body    string `json:"body"`
		Unread  bool   `json:"unread"`
	}
	if listed.Code != 0 || json.Unmarshal([]byte(listed.Stdout), &messages) != nil || len(messages) != 1 {
		t.Fatalf("rotari notifications --unread --json = %d: %s%s", listed.Code, listed.Stdout, listed.Stderr)
	}
	if messages[0].Project != "demo" || messages[0].RunID != "" || messages[0].Page != "project/demo" ||
		!messages[0].Unread || !strings.Contains(messages[0].Body, "please review the latest result") {
		t.Fatalf("CLI inbox message = %#v", messages[0])
	}
}

func TestCLIStickyNotifyReportsPartialSuccess(t *testing.T) {
	covers(t, "WEB-69")
	e := support.NewEnv(t)
	badMaster := filepath.Join(e.Root, "master-is-a-file")
	if err := os.WriteFile(badMaster, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	put := e.WithVar("ROTARI_MASTERDIR", badMaster).Rotari(
		"stickies", "add", "--basedir", e.Base, "--page", "jobs", "--notify", "keep the sticky note")
	if put.Code == 0 || !strings.Contains(put.Stderr, "was added on page jobs, but its inbox notification failed") {
		t.Fatalf("rotari stickies add with inbox failure = %d: %s%s", put.Code, put.Stdout, put.Stderr)
	}
	listed := e.Rotari("stickies", "list", "--basedir", e.Base, "--page", "jobs")
	if listed.Code != 0 || !strings.Contains(listed.Stdout, "keep the sticky note") {
		t.Fatalf("sticky note after inbox failure = %d: %s%s", listed.Code, listed.Stdout, listed.Stderr)
	}
}

// Sticky notes of every basedir are listed together, whichever basedir a page
// is mounted on: `GET /api/stickies?all_basedirs=1` from the server's basedir
// and from another basedir's mount answers the same basedirs, each with its
// own notes, and `rotari stickies list --all-basedirs` lists the same notes
// under each basedir's path. A basedir whose notes cannot be read is reported
// with its error while the others are still listed.
func TestStickiesOfEveryBasedirAreListedTogether(t *testing.T) {
	covers(t, "WEB-70")
	e := support.NewEnv(t)
	other := filepath.Join(e.Root, "other-state")
	broken := filepath.Join(e.Root, "broken-state")
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("add", "-b", other, "-p", "beta", "--", "true")
	e.MustRotari("add", "-b", broken, "-p", "gamma", "--", "true")
	e.MustRotari("stickies", "add", "-p", "alpha", "note in the server basedir")
	e.MustRotari("stickies", "add", "-b", other, "note on the other home")
	if err := os.WriteFile(filepath.Join(broken, "stickies.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := func(path string) string {
		absolute, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absolute)))
	}
	type listedBasedir struct {
		ID      string `json:"id"`
		Path    string `json:"path"`
		BaseDir string `json:"basedir"`
		Error   string `json:"error"`
		Pages   []struct {
			Page  string `json:"page"`
			Notes []struct {
				Text string `json:"text"`
			} `json:"notes"`
		} `json:"pages"`
	}
	notesByID := func(response support.HTTPResult) map[string][]string {
		t.Helper()
		var decoded struct {
			Basedirs []listedBasedir `json:"basedirs"`
		}
		if response.Status != 200 {
			t.Fatalf("status %d: %s", response.Status, response.Body)
		}
		if err := json.Unmarshal([]byte(response.Body), &decoded); err != nil {
			t.Fatalf("%v: %s", err, response.Body)
		}
		found := map[string][]string{}
		for _, entry := range decoded.Basedirs {
			found[entry.ID] = []string{}
			if entry.Error != "" {
				found[entry.ID] = append(found[entry.ID], "error")
			}
			for _, page := range entry.Pages {
				for _, note := range page.Notes {
					found[entry.ID] = append(found[entry.ID], page.Page+": "+note.Text)
				}
			}
		}
		return found
	}
	base := e.StartWeb()
	want := map[string][]string{
		id(e.Base): {"project/alpha: note in the server basedir"},
		id(other):  {"/: note on the other home"},
		id(broken): {"error"},
	}
	for _, prefix := range []string{"", "/_basedir/" + id(other)} {
		found := notesByID(e.HTTPGet(base + prefix + "/api/stickies?all_basedirs=1"))
		for basedir, notes := range want {
			if strings.Join(found[basedir], "|") != strings.Join(notes, "|") {
				t.Errorf("%s/api/stickies?all_basedirs=1: basedir %s has %q, want %q", prefix, basedir, found[basedir], notes)
			}
		}
	}
	searched := notesByID(e.HTTPGet(base + "/api/stickies?all_basedirs=true&q=OTHER"))
	if len(searched[id(e.Base)]) != 0 || len(searched[id(other)]) != 1 {
		t.Errorf("search across basedirs = %q", searched)
	}
	if single := e.HTTPGet(base + "/api/stickies?all_basedirs=0"); single.Status != 200 || !strings.Contains(single.Body, "note in the server basedir") || strings.Contains(single.Body, "other home") {
		t.Errorf("all_basedirs=0 = %d: %s", single.Status, single.Body)
	}
	for _, query := range []string{"all_basedirs=1&page=/", "all_basedirs=maybe", "all_basedirs=1&q="} {
		if response := e.HTTPGet(base + "/api/stickies?" + query); response.Status != 400 {
			t.Errorf("/api/stickies?%s = %d: %s", query, response.Status, response.Body)
		}
	}

	listed := e.Rotari("stickies", "list", "--all-basedirs")
	if listed.Code != 1 || !strings.Contains(listed.Stderr, broken) ||
		!strings.Contains(listed.Stdout, "### "+e.Base) || !strings.Contains(listed.Stdout, "note in the server basedir") ||
		!strings.Contains(listed.Stdout, "### "+other) || !strings.Contains(listed.Stdout, "note on the other home") {
		t.Errorf("rotari stickies list --all-basedirs = %d:\n%s%s", listed.Code, listed.Stdout, listed.Stderr)
	}
	if err := os.Remove(filepath.Join(broken, "stickies.json")); err != nil {
		t.Fatal(err)
	}
	jsonList := e.Rotari("stickies", "list", "--all-basedirs", "--json", "--search", "other")
	var decoded struct {
		Basedirs []listedBasedir `json:"basedirs"`
	}
	if err := json.Unmarshal([]byte(jsonList.Stdout), &decoded); jsonList.Code != 0 || err != nil {
		t.Fatalf("rotari stickies list --all-basedirs --json = %d %v: %s%s", jsonList.Code, err, jsonList.Stdout, jsonList.Stderr)
	}
	texts := map[string]int{}
	for _, entry := range decoded.Basedirs {
		for _, page := range entry.Pages {
			texts[entry.BaseDir] += len(page.Notes)
		}
	}
	if texts[other] != 1 || texts[e.Base] != 0 {
		t.Errorf("rotari stickies list --all-basedirs --json --search other = %v: %s", texts, jsonList.Stdout)
	}
	if conflict := e.Rotari("stickies", "list", "--all-basedirs", "-b", other); conflict.Code != 1 || !strings.Contains(conflict.Stderr, "--basedir") {
		t.Errorf("--all-basedirs with -b = %d: %s%s", conflict.Code, conflict.Stdout, conflict.Stderr)
	}
}
