package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/joblist"
)

// jobsFilter is what the Recent jobs page lists besides the time range: one
// state directory (BaseDirID) or every registered one (empty), the state
// groups shown (joblist.Groups, all of them when empty), and whether failed
// jobs are grouped by cause.
type jobsFilter struct {
	BaseDirID string
	Groups    []string
	ByCause   bool
}

// shows reports whether the filter lists group.
func (filter jobsFilter) shows(group string) bool {
	return len(filter.Groups) == 0 || slices.Contains(filter.Groups, group)
}

// parseJobsFilter reads basedir (all, or a registered state directory's
// ID; defaultID when absent), show (state groups, comma-separated; all when
// absent), and group (cause, or absent). An unknown value, or one given
// twice, is refused rather than ignored.
func parseJobsFilter(query url.Values, basedirs []webBaseDir, defaultID string) (jobsFilter, error) {
	for _, name := range []string{"basedir", "show", "group"} {
		if len(query[name]) > 1 {
			return jobsFilter{}, fmt.Errorf("%s was given more than once", name)
		}
	}
	filter := jobsFilter{BaseDirID: defaultID}
	if query.Has("basedir") {
		filter.BaseDirID = query.Get("basedir")
		switch filter.BaseDirID {
		case "":
			return jobsFilter{}, errors.New("basedir is empty: want all or a registered state directory's ID")
		case "all":
			filter.BaseDirID = ""
		}
	}
	if filter.BaseDirID != "" && !slices.ContainsFunc(basedirs, func(entry webBaseDir) bool { return entry.ID == filter.BaseDirID }) {
		return jobsFilter{}, fmt.Errorf("invalid basedir %q: want all or a registered state directory's ID", filter.BaseDirID)
	}
	if query.Has("show") {
		groups, err := joblist.ParseGroups(query.Get("show"))
		if err != nil {
			return jobsFilter{}, fmt.Errorf("invalid show: %w", err)
		}
		if len(groups) < len(joblist.Groups) {
			filter.Groups = groups
		}
	}
	switch group := query.Get("group"); {
	case !query.Has("group"):
	case group == "cause":
		filter.ByCause = true
	default:
		return jobsFilter{}, fmt.Errorf("invalid group %q: want cause", group)
	}
	return filter, nil
}

// jobsView is everything the Recent jobs page shows.
type jobsView struct {
	// homePath is where the page's Views links start: the server's root,
	// or a static export's.
	homePath            string
	rows                []joblist.Row
	selection           jobsSelection
	filter              jobsFilter
	live                bool
	notifications       bool
	notificationSession string
	// basedirs are the registered state directories; a static export
	// passes its own, or none and projects instead.
	basedirs []webBaseDir
	projects []string
	// problems name what could not be read; the rest is listed.
	problems []string
}

// jobsLinkPrefix is what links to pages of the state directory baseDir start
// with: a static export's own pages, the server's own state directory, or
// another's mount.
func (view jobsView) jobsLinkPrefix(baseDir string) string {
	if !view.live {
		return view.homePath
	}
	for _, entry := range view.basedirs {
		if entry.Path == baseDir {
			return jobsBasedirHomePath(entry)
		}
	}
	return view.homePath
}

// jobsIconKey keys a row's project icon by its registered state directory,
// as the script's pageBasedirIconKey does.
func (view jobsView) jobsIconKey(baseDir string) string {
	for _, entry := range view.basedirs {
		if entry.Path == baseDir {
			return basedirIconKey(entry)
		}
	}
	return baseDir
}

func (view jobsView) basedirEntry(baseDir string) (webBaseDir, bool) {
	for _, entry := range view.basedirs {
		if entry.Path == baseDir {
			return entry, true
		}
	}
	return webBaseDir{}, false
}

// writeJobsBasedirPicker writes the state directory choice as a menu of
// radio buttons, so that each choice shows its basedir icon as the sidebar
// does; the closed menu shows the chosen one.
func writeJobsBasedirPicker(builder *strings.Builder, view jobsView) {
	chosen := `<span class="jobs-basedir-all">All</span>`
	var options strings.Builder
	writeOption := func(value, title, label string, checked bool) {
		options.WriteString(`<label class="jobs-basedir-option"`)
		if title != "" {
			options.WriteString(` title="`)
			options.WriteString(html.EscapeString(title))
			options.WriteString(`"`)
		}
		options.WriteString(`><input type="radio" name="basedir" value="`)
		options.WriteString(html.EscapeString(value))
		options.WriteString(`"`)
		if checked {
			options.WriteString(` checked`)
		}
		options.WriteString(`>`)
		options.WriteString(label)
		options.WriteString(`</label>`)
	}
	writeOption("all", "Every registered state directory", `<span class="jobs-basedir-all">All</span>`, view.filter.BaseDirID == "")
	for _, entry := range view.basedirs {
		label := basedirLabelHTML(entry)
		if entry.ID == view.filter.BaseDirID {
			chosen = label
		}
		writeOption(entry.ID, entry.Path, label, entry.ID == view.filter.BaseDirID)
	}
	builder.WriteString(`<div class="jobs-filter-basedir"><span id="jobs-basedir-label">State directory</span><details class="jobs-basedir-picker"><summary aria-describedby="jobs-basedir-label">`)
	builder.WriteString(chosen)
	builder.WriteString(`</summary><div class="jobs-basedir-menu" role="radiogroup" aria-labelledby="jobs-basedir-label">`)
	builder.WriteString(options.String())
	builder.WriteString(`</div></details></div>`)
}

// writeJobsFilters writes the page's state directory and state choices as
// a form the page script submits on change; its hidden fields keep the
// range.
func writeJobsFilters(builder *strings.Builder, view jobsView) {
	builder.WriteString(`<form class="jobs-filters" method="get" data-jobs-filters>`)
	writeJobsBasedirPicker(builder, view)
	builder.WriteString(`<fieldset class="jobs-filter-groups"><legend>Show</legend>`)
	for _, group := range joblist.Groups {
		builder.WriteString(`<label><input type="checkbox" name="show" value="`)
		builder.WriteString(group)
		builder.WriteString(`"`)
		if view.filter.shows(group) {
			builder.WriteString(` checked`)
		}
		builder.WriteString(`> `)
		builder.WriteString(group)
		builder.WriteString(`</label>`)
	}
	builder.WriteString(`</fieldset><label class="jobs-filter-cause"><input type="checkbox" name="group" value="cause"`)
	if view.filter.ByCause {
		builder.WriteString(` checked`)
	}
	if !view.filter.shows(joblist.GroupFailed) {
		builder.WriteString(` disabled title="Show failed jobs to group them by cause"`)
	}
	builder.WriteString(`> Group failed jobs by cause</label>`)
	for _, name := range []string{"window", "from", "to", "view", "end"} {
		builder.WriteString(`<input type="hidden" name="`)
		builder.WriteString(name)
		builder.WriteString(`" data-range-field>`)
	}
	builder.WriteString(`</form>`)
	if command := jobsCommand(view); command != "" {
		builder.WriteString(`<div class="jobs-cli meta">In a terminal: <code>`)
		builder.WriteString(html.EscapeString(command))
		builder.WriteString(`</code>`)
		writeJobsCopyButton(builder, command, "rotari jobs command")
		builder.WriteString(`</div>`)
	}
}

// jobsCommand is the `rotari jobs` command that lists the same jobs, or
// empty for a range, which `rotari jobs --since` cannot name.
func jobsCommand(view jobsView) string {
	if !view.selection.From.IsZero() {
		return ""
	}
	words := []string{"rotari", "jobs"}
	if view.filter.BaseDirID != "" {
		for _, entry := range view.basedirs {
			if entry.ID == view.filter.BaseDirID {
				words = append(words, "--basedir", jobsShellWord(entry.Path))
			}
		}
	}
	if len(view.filter.Groups) > 0 {
		words = append(words, "--show", strings.Join(view.filter.Groups, ","))
	}
	if window := view.selection.Window; window != 0 && window != joblist.DefaultSince {
		words = append(words, "--since", strconv.Itoa(int(window.Hours()))+"h")
	}
	return strings.Join(words, " ")
}

// jobsShellWord quotes value for a POSIX shell when it needs it.
func jobsShellWord(value string) string {
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+:@%", r))
	}) < 0 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func writeJobsProblems(builder *strings.Builder, problems []string) {
	if len(problems) == 0 {
		return
	}
	builder.WriteString(`<div class="jobs-problems" role="status"><strong>Not everything could be read; the rest is listed.</strong><ul>`)
	for _, problem := range problems {
		builder.WriteString(`<li>`)
		builder.WriteString(html.EscapeString(problem))
		builder.WriteString(`</li>`)
	}
	builder.WriteString(`</ul></div>`)
}

// jobsCauseGroup is the failed rows of one cause.
type jobsCauseGroup struct {
	key     string
	title   string
	rows    []joblist.Row
	counts  map[string]int
	hosts   map[string]int
	pending int
}

// jobsCauseGroups groups failed rows by cause, most still failing first;
// rows with no cause (cancelled jobs, or a run that could not be read)
// share one group at the end.
func jobsCauseGroups(rows []joblist.Row) []*jobsCauseGroup {
	byKey := map[string]*jobsCauseGroup{}
	var groups []*jobsCauseGroup
	for _, row := range rows {
		key, title := "", "No cause recorded"
		if row.Failure != nil {
			key, title = row.Failure.Kind+"\x00"+row.Failure.Cause, row.Failure.CauseText()
		}
		group, ok := byKey[key]
		if !ok {
			group = &jobsCauseGroup{key: key, title: title, counts: map[string]int{}, hosts: map[string]int{}}
			byKey[key] = group
			groups = append(groups, group)
		}
		group.rows = append(group.rows, row)
		if row.Failure != nil {
			group.counts[row.Failure.Followup]++
		}
		for _, host := range row.Hosts {
			group.hosts[host]++
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		left, right := groups[i], groups[j]
		if (left.key == "") != (right.key == "") {
			return right.key == ""
		}
		if left.counts[joblist.StillFailing] != right.counts[joblist.StillFailing] {
			return left.counts[joblist.StillFailing] > right.counts[joblist.StillFailing]
		}
		if len(left.rows) != len(right.rows) {
			return len(left.rows) > len(right.rows)
		}
		return left.title < right.title
	})
	return groups
}

// jobsCauseSummary is a cause group's counts by follow-up and its hosts,
// most failures first.
func jobsCauseSummary(group *jobsCauseGroup) string {
	parts := []string{plural(len(group.rows), "job", "jobs")}
	for _, item := range []struct{ followup, text string }{
		{joblist.StillFailing, "still failing"},
		{joblist.FailedAgain, "failed again"},
		{joblist.Fixed, "fixed"},
		{joblist.InProgress, "running again"},
		{joblist.FollowupUnknown, "unknown"},
	} {
		if count := group.counts[item.followup]; count > 0 {
			parts = append(parts, strconv.Itoa(count)+" "+item.text)
		}
	}
	text := strings.Join(parts, ", ")
	if len(group.hosts) > 0 {
		hosts := make([]string, 0, len(group.hosts))
		for host := range group.hosts {
			hosts = append(hosts, host)
		}
		sort.Slice(hosts, func(i, j int) bool {
			if group.hosts[hosts[i]] != group.hosts[hosts[j]] {
				return group.hosts[hosts[i]] > group.hosts[hosts[j]]
			}
			return hosts[i] < hosts[j]
		})
		shown := make([]string, 0, 3)
		for _, host := range hosts[:min(3, len(hosts))] {
			shown = append(shown, fmt.Sprintf("%s ×%d", host, group.hosts[host]))
		}
		if len(hosts) > 3 {
			shown = append(shown, fmt.Sprintf("%d more", len(hosts)-3))
		}
		text += " · on " + strings.Join(shown, ", ")
	}
	return text
}

func plural(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// writeJobsTables writes the listed rows: one table, or with grouping by
// cause a section for each cause and one for the other rows.
func writeJobsTables(builder *strings.Builder, view jobsView) {
	if !view.filter.ByCause {
		writeJobsTable(builder, view, view.rows)
		return
	}
	var failed, others []joblist.Row
	for _, row := range view.rows {
		if joblist.StateGroup(row.State) == joblist.GroupFailed {
			failed = append(failed, row)
		} else {
			others = append(others, row)
		}
	}
	for _, group := range jobsCauseGroups(failed) {
		builder.WriteString(`<section class="jobs-cause"><h2 class="jobs-cause-title">`)
		builder.WriteString(html.EscapeString(group.title))
		builder.WriteString(`</h2><div class="jobs-cause-summary meta">`)
		builder.WriteString(html.EscapeString(jobsCauseSummary(group)))
		builder.WriteString(`</div>`)
		writeJobsTable(builder, view, group.rows)
		builder.WriteString(`</section>`)
	}
	if len(others) > 0 {
		builder.WriteString(`<section class="jobs-cause"><h2 class="jobs-cause-title">Other jobs</h2>`)
		writeJobsTable(builder, view, others)
		builder.WriteString(`</section>`)
	}
}

// writeJobsTable writes rows as a sortable table: a State directory column
// when the page lists more than one, and Cause and Since when it shows
// failed jobs.
func writeJobsTable(builder *strings.Builder, view jobsView, rows []joblist.Row) {
	showBaseDir := view.live && view.filter.BaseDirID == "" && len(view.basedirs) > 1
	showFailure := view.live && view.filter.shows(joblist.GroupFailed)
	builder.WriteString(`<section class="jobs-section"><table class="jobs-table"><thead><tr><th data-sort="state">State</th>`)
	if showBaseDir {
		builder.WriteString(`<th data-sort="basedir">State directory</th>`)
	}
	builder.WriteString(`<th data-sort="project">Project</th><th data-sort="job">Job</th>`)
	if showFailure {
		builder.WriteString(`<th data-sort="cause">Cause</th><th data-sort="since">Since</th>`)
	}
	builder.WriteString(`<th data-sort="attempt">Attempt</th><th data-sort="started">Started</th><th data-sort="finished">Finished</th><th data-sort="elapsed">Elapsed</th></tr></thead><tbody>`)
	for _, row := range rows {
		prefix := view.jobsLinkPrefix(row.BaseDir)
		builder.WriteString(`<tr><td class="jobs-state">`)
		builder.WriteString(statusPillHTML(row.State))
		builder.WriteString(`</td>`)
		if showBaseDir {
			builder.WriteString(`<td class="jobs-basedir">`)
			if entry, ok := view.basedirEntry(row.BaseDir); ok {
				builder.WriteString(`<a href="`)
				builder.WriteString(html.EscapeString(prefix + strings.TrimPrefix(overviewRoute, "/")))
				builder.WriteString(`" title="`)
				builder.WriteString(html.EscapeString(entry.Path))
				builder.WriteString(`">`)
				builder.WriteString(basedirLabelHTML(entry))
				builder.WriteString(`</a>`)
			} else {
				builder.WriteString(html.EscapeString(row.BaseDir))
			}
			builder.WriteString(`</td>`)
		}
		builder.WriteString(`<td><a href="`)
		builder.WriteString(html.EscapeString(prefix))
		builder.WriteString(`project/`)
		builder.WriteString(url.PathEscape(row.Project))
		builder.WriteString(`">`)
		builder.WriteString(idIconHTML("project", view.jobsIconKey(row.BaseDir), row.Project))
		builder.WriteString(html.EscapeString(row.Project))
		builder.WriteString(`</a></td><td><a href="`)
		builder.WriteString(html.EscapeString(prefix))
		builder.WriteString(`project/`)
		builder.WriteString(url.PathEscape(row.Project))
		builder.WriteString(`/run/`)
		builder.WriteString(url.PathEscape(row.RunID))
		builder.WriteString(`">`)
		builder.WriteString(html.EscapeString(row.JobName))
		// The command is shown under the job name, as on the run page.
		builder.WriteString(`</a><div class="jobs-command"><code title="`)
		builder.WriteString(html.EscapeString(row.FullCommand))
		builder.WriteString(`">`)
		builder.WriteString(html.EscapeString(row.Command))
		builder.WriteString(`</code>`)
		writeJobsCopyButton(builder, row.FullCommand, "command")
		builder.WriteString(`</div></td>`)
		if showFailure {
			writeJobsFailureCells(builder, prefix, row)
		}
		if row.AttemptID == "" {
			builder.WriteString(`<td>-`)
		} else {
			builder.WriteString(`<td class="jobs-attempt" data-sort-value="`)
			builder.WriteString(html.EscapeString(row.AttemptID))
			builder.WriteString(`">`)
			builder.WriteString(idTailHTML(row.AttemptID))
			writeJobsCopyButton(builder, row.AttemptID, "attempt ID")
		}
		writeJobsTimeCell(builder, row.StartedAt)
		writeJobsTimeCell(builder, row.FinishedAt)
		builder.WriteString(`</td><td>`)
		builder.WriteString(html.EscapeString(joblist.FormatRunTime(row.RunTime)))
		builder.WriteString(`</td></tr>`)
	}
	builder.WriteString(`</tbody></table></section>`)
}

// writeJobsFailureCells writes a row's Cause and Since: why it failed, and
// a link to the newest run of its job.
func writeJobsFailureCells(builder *strings.Builder, prefix string, row joblist.Row) {
	if row.Failure == nil {
		builder.WriteString(`<td>-</td><td>-</td>`)
		return
	}
	failure := row.Failure
	builder.WriteString(`<td class="jobs-cause-cell">`)
	builder.WriteString(html.EscapeString(failure.CauseText()))
	builder.WriteString(`</td><td class="jobs-followup jobs-followup-`)
	builder.WriteString(strings.ReplaceAll(failure.Followup, "_", "-"))
	builder.WriteString(`" data-sort-value="`)
	builder.WriteString(html.EscapeString(failure.Followup))
	builder.WriteString(`">`)
	if failure.Followup == joblist.StillFailing {
		builder.WriteString(`still failing`)
	} else {
		text := strings.TrimSuffix(failure.FollowupText(), failure.LatestRunID)
		builder.WriteString(html.EscapeString(text))
		builder.WriteString(`<a href="`)
		builder.WriteString(html.EscapeString(prefix))
		builder.WriteString(`project/`)
		builder.WriteString(url.PathEscape(row.Project))
		builder.WriteString(`/run/`)
		builder.WriteString(url.PathEscape(failure.LatestRunID))
		builder.WriteString(`">`)
		builder.WriteString(idTailHTML(failure.LatestRunID))
		builder.WriteString(`</a>`)
	}
	builder.WriteString(`</td>`)
}

func writeJobsTimeCell(builder *strings.Builder, value time.Time) {
	builder.WriteString(`</td><td class="jobs-time" data-sort-value="`)
	if !value.IsZero() {
		builder.WriteString(html.EscapeString(value.Format(time.RFC3339Nano)))
	}
	builder.WriteString(`">`)
	if value.IsZero() {
		builder.WriteString(`-`)
	} else {
		builder.WriteString(html.EscapeString(joblist.FormatTimestamp(value)))
	}
}

// jobsEmptyText says that nothing matched, naming the choice when some
// state groups are left out.
func jobsEmptyText(filter jobsFilter) string {
	if len(filter.Groups) > 0 {
		return "No " + strings.Join(filter.Groups, ", ") + " jobs found."
	}
	return "No unfinished or recently finished jobs found."
}

// jobsBasedirsJSON is the registered state directories for the page
// script, or an empty list.
func jobsBasedirsJSON(basedirs []webBaseDir) string {
	if basedirs == nil {
		basedirs = []webBaseDir{}
	}
	data, err := json.Marshal(basedirs)
	if err != nil {
		return "[]"
	}
	return string(data)
}

// serveRecentJobs answers the Recent jobs page. It is one page across the
// registered state directories: a state directory's mount redirects to the
// server's /jobs/ with that one chosen, so its old links keep their meaning.
// A master directory's mounts have no root of their own and answer in place.
func (s site) serveRecentJobs(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	prefix := s.currentBasePrefix()
	if prefix != "" && s.masterPrefix == "" {
		if !query.Has("basedir") {
			query.Set("basedir", s.currentBaseID())
		}
		http.Redirect(writer, request, "/jobs/?"+query.Encode(), http.StatusFound)
		return
	}
	now := time.Now()
	selection, err := parseJobsSelection(query, now)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	_ = s.reloadBaseDirs()
	entries := s.basedirEntries()
	defaultID := ""
	if prefix != "" {
		defaultID = s.currentBaseID()
	}
	filter, err := parseJobsFilter(query, entries, defaultID)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	var paths, missing []string
	for _, entry := range entries {
		if filter.BaseDirID != "" && entry.ID != filter.BaseDirID {
			continue
		}
		if entry.Missing {
			missing = append(missing, entry.Path)
			continue
		}
		paths = append(paths, entry.Path)
	}
	if selection, err = resolveJobsDefault(selection, paths, now); err != nil {
		writeWebError(writer, err)
		return
	}
	var problems []string
	if len(missing) > 0 {
		problems = append(problems, fmt.Sprintf("%s registered but gone, so not listed (rotari gc removes stale entries): %s", plural(len(missing), "state directory is", "state directories are"), strings.Join(missing, ", ")))
	}
	rows, unreadable := joblist.CollectAcross(s.Store, paths, "", now, selection.Spans)
	rows = joblist.Select(rows, joblist.Selection{Groups: filter.Groups})
	joblist.Sort(rows)
	if filter.shows(joblist.GroupFailed) {
		unreadable = append(unreadable, joblist.AnnotateFailures(s.Store, rows)...)
	}
	for _, problem := range unreadable {
		if problem.RunID != "" {
			problems = append(problems, "Cause and Since leave out "+problem.Error())
			continue
		}
		problems = append(problems, "Jobs could not be listed for "+problem.Error())
	}
	homePath := "/"
	if prefix != "" {
		homePath = prefix + "/"
	}
	view := jobsView{
		homePath: homePath, rows: rows, selection: selection, filter: filter, live: true,
		notifications: s.Notifications, notificationSession: s.notificationSession,
		basedirs: entries, problems: problems,
	}
	writer.Header().Set(headerContentType, "text/html; charset=utf-8")
	_, _ = writer.Write([]byte(jobsPage(s.livePage(writer), view)))
}
