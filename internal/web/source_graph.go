package web

import (
	"slices"
	"sort"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/sourcerev"
)

// SourceGraph places a project's runs in the history of the repositories
// their executed jobs ran from.
type SourceGraph struct {
	Repositories []SourceRepository `json:"repositories"`
	// Unrecorded counts the runs that recorded no source.
	Unrecorded int `json:"unrecorded,omitempty"`
	// Unreadable are the runs whose record could not be read.
	Unreadable []SourceRunError `json:"unreadable,omitempty"`
	// TitlesOmitted says that the commits' titles were left out.
	TitlesOmitted bool `json:"titles_omitted,omitempty"`
	// SourceLinks are of the listed commits, and absent from an export.
	SourceLinks
}

// SourceLinks says where commits can be seen on the websites of their
// repositories' remotes.
type SourceLinks struct {
	// Pages has the commits of the repositories that have such a remote, by
	// commit ID, null for one that none of the remotes is known to have.
	Pages map[string]*SourcePage `json:"pages,omitempty"`
	// PageErrors are the repositories whose remotes could not be read.
	PageErrors []SourcePageError `json:"page_errors,omitempty"`
}

// SourcePage is a commit's place on a website: below the address Repository,
// in the form that the website on Host uses.
type SourcePage struct {
	Host       string `json:"host"`
	Repository string `json:"repository"`
	// CommitID is the commit to show when it is not the one asked about but
	// the version of its jj change that the remote has.
	CommitID string `json:"commit_id,omitempty"`
}

type SourcePageError struct {
	Root  string `json:"root"`
	Error string `json:"error"`
}

// Add adds what was found for commits of the repository at root. A commit
// that two repositories recorded has the page that either found.
func (links *SourceLinks) Add(root string, pages map[string]*sourcerev.CommitPage, err error) {
	if err != nil {
		links.PageErrors = append(links.PageErrors, SourcePageError{Root: root, Error: err.Error()})
		return
	}
	for id, page := range pages {
		if links.Pages == nil {
			links.Pages = map[string]*SourcePage{}
		}
		if page == nil {
			if _, known := links.Pages[id]; !known {
				links.Pages[id] = nil
			}
			continue
		}
		shown := &SourcePage{Host: page.Host, Repository: page.Repository}
		if page.CommitID != id {
			shown.CommitID = page.CommitID
		}
		if known := links.Pages[id]; known == nil || (known.CommitID != "" && shown.CommitID == "") {
			links.Pages[id] = shown
		}
	}
}

// SourceRunError is a run and why its source is not known.
type SourceRunError struct {
	RunID string `json:"run_id"`
	Error string `json:"error"`
}

// SourceRepository is one repository's graph, a row per commit, or per
// change for jj, children above parents.
type SourceRepository struct {
	Root string `json:"root"`
	VCS  string `json:"vcs"`
	// Error is why the history could not be read. Unplaced then has every
	// run that recorded a commit.
	Error string      `json:"error,omitempty"`
	Rows  []SourceRow `json:"rows,omitempty"`
	// Edges go from a row to its parent's, in a lane between them.
	Edges []SourceEdge `json:"edges,omitempty"`
	Lanes int          `json:"lanes,omitempty"`
	// Cut says that there were too many commits to list all.
	Cut bool `json:"cut,omitempty"`
	// Unplaced are recorded commits that the repository does not have.
	Unplaced []SourceVersion `json:"unplaced,omitempty"`
	// Failed are the runs that could not read the revision when they started.
	Failed []SourceRunError `json:"failed,omitempty"`
	// Older counts the runs left out because their commits are too many.
	Older int `json:"older,omitempty"`
}

// SourceRow is a commit, a jj change, or Folded commits in a line that no
// run ran from.
type SourceRow struct {
	CommitID string `json:"commit_id,omitempty"`
	ChangeID string `json:"change_id,omitempty"`
	Title    string `json:"title,omitempty"`
	// Hidden reports a jj change that is no longer in the repository's view.
	Hidden bool `json:"hidden,omitempty"`
	Folded int  `json:"folded,omitempty"`
	Lane   int  `json:"lane"`
	// Continues says that the history goes on below, outside the graph.
	Continues bool            `json:"continues,omitempty"`
	Versions  []SourceVersion `json:"versions,omitempty"`
}

// SourceVersion is a recorded commit and the runs that ran from it. A jj
// change has one for each time it was edited between runs.
type SourceVersion struct {
	CommitID string `json:"commit_id"`
	// Earlier reports a commit that its change no longer has.
	Earlier bool        `json:"earlier,omitempty"`
	Runs    []SourceRun `json:"runs"`
}

// SourceRun is a run on a commit, with what the commit does not hold.
type SourceRun struct {
	RunID     string `json:"run_id"`
	Dirty     bool   `json:"dirty,omitempty"`
	Untracked int    `json:"untracked,omitempty"`
}

type SourceEdge struct {
	From int `json:"from"`
	To   int `json:"to"`
	Lane int `json:"lane"`
}

// RecordedSource is a run's record of one repository.
type RecordedSource struct {
	RunID    string
	Revision model.SourceRevision
}

type sourceNode struct {
	row      SourceRow
	rank     int // position in the history, children first
	parents  []*sourceNode
	children []*sourceNode
	gone     bool
}

// BuildSourceRepository draws the runs of recorded, newest first and all of
// one repository, in history.
func BuildSourceRepository(recorded []RecordedSource, history sourcerev.History) SourceRepository {
	repository := SourceRepository{Cut: history.Cut}
	nodes, byCommit := sourceNodes(history.Commits)
	unplaced := map[string]int{}
	for _, source := range recorded {
		revision := source.Revision
		repository.Root, repository.VCS = revision.Root, revision.VCS
		if revision.Error != "" {
			repository.Failed = append(repository.Failed, SourceRunError{RunID: source.RunID, Error: revision.Error})
			continue
		}
		run := SourceRun{RunID: source.RunID, Dirty: revision.Dirty, Untracked: revision.Untracked}
		if node := byCommit[revision.CommitID]; node != nil {
			node.add(revision.CommitID, run)
			continue
		}
		index, ok := unplaced[revision.CommitID]
		if !ok {
			index = len(repository.Unplaced)
			unplaced[revision.CommitID] = index
			repository.Unplaced = append(repository.Unplaced, SourceVersion{CommitID: revision.CommitID})
		}
		repository.Unplaced[index].Runs = append(repository.Unplaced[index].Runs, run)
	}
	ordered := orderSourceNodes(foldSourceNodes(pruneSourceNodes(nodes)))
	repository.Rows, repository.Edges, repository.Lanes = layoutSourceNodes(ordered)
	return repository
}

// add puts run on the node's version commitID. The version that the change
// has now comes first, and the others in the order of their latest runs.
func (node *sourceNode) add(commitID string, run SourceRun) {
	for index := range node.row.Versions {
		if node.row.Versions[index].CommitID == commitID {
			node.row.Versions[index].Runs = append(node.row.Versions[index].Runs, run)
			return
		}
	}
	version := SourceVersion{CommitID: commitID, Earlier: commitID != node.row.CommitID, Runs: []SourceRun{run}}
	if version.Earlier {
		node.row.Versions = append(node.row.Versions, version)
	} else {
		node.row.Versions = append([]SourceVersion{version}, node.row.Versions...)
	}
}

// sourceNodes makes a node of each commit, and one of all the commits of a
// jj change. Such a node stands where the change is now: at its visible
// commit, or at its newest one when it was abandoned. A divergent change has
// a node for each visible commit.
func sourceNodes(commits []sourcerev.Commit) ([]*sourceNode, map[string]*sourceNode) {
	var nodes []*sourceNode
	byCommit, byChange := map[string]*sourceNode{}, map[string]*sourceNode{}
	parents := map[*sourceNode][]string{}
	for _, hidden := range []bool{false, true} {
		for rank, commit := range commits {
			if commit.Hidden != hidden {
				continue
			}
			if node := byChange[commit.ChangeID]; hidden && node != nil {
				byCommit[commit.ID] = node
				continue
			}
			node := &sourceNode{rank: rank, row: SourceRow{CommitID: commit.ID, ChangeID: commit.ChangeID, Title: commit.Title, Hidden: hidden}}
			nodes = append(nodes, node)
			byCommit[commit.ID] = node
			if commit.ChangeID != "" && byChange[commit.ChangeID] == nil {
				byChange[commit.ChangeID] = node
			}
			parents[node] = commit.Parents
		}
	}
	for _, node := range nodes {
		seen := map[*sourceNode]bool{node: true}
		for _, id := range parents[node] {
			parent := byCommit[id]
			if parent == nil {
				node.row.Continues = true
			} else if !seen[parent] {
				seen[parent] = true
				node.parents = append(node.parents, parent)
				parent.children = append(parent.children, node)
			}
		}
	}
	return nodes, byCommit
}

func withoutSourceNode(nodes []*sourceNode, node *sourceNode) []*sourceNode {
	var rest []*sourceNode
	for _, other := range nodes {
		if other != node {
			rest = append(rest, other)
		}
	}
	return rest
}

// pruneSourceNodes removes nodes without runs that connect no runs: those at
// a top, and those at the foot of a single line.
func pruneSourceNodes(nodes []*sourceNode) []*sourceNode {
	pending := append([]*sourceNode{}, nodes...)
	for len(pending) > 0 {
		node := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if node.gone || len(node.row.Versions) > 0 || (len(node.children) > 0 && (len(node.children) > 1 || len(node.parents) > 0)) {
			continue
		}
		node.gone = true
		for _, parent := range node.parents {
			parent.children = withoutSourceNode(parent.children, node)
			pending = append(pending, parent)
		}
		for _, child := range node.children {
			child.parents = withoutSourceNode(child.parents, node)
			child.row.Continues = true
			pending = append(pending, child)
		}
	}
	return keptSourceNodes(nodes)
}

func keptSourceNodes(nodes []*sourceNode) []*sourceNode {
	var kept []*sourceNode
	for _, node := range nodes {
		if !node.gone {
			kept = append(kept, node)
		}
	}
	return kept
}

// foldSourceNodes makes one node of two or more in a line without runs,
// forks, or merges.
func foldSourceNodes(nodes []*sourceNode) []*sourceNode {
	plain := func(node *sourceNode) bool {
		return len(node.row.Versions) == 0 && len(node.parents) == 1 && len(node.children) == 1 && !node.row.Continues
	}
	for _, top := range nodes {
		if top.gone || !plain(top) || plain(top.children[0]) {
			continue
		}
		count, last := 1, top
		for next := top.parents[0]; plain(next) && next != top; next = next.parents[0] {
			next.gone = true
			last = next
			count++
		}
		if count == 1 {
			continue
		}
		parent := last.parents[0]
		for index, child := range parent.children {
			if child == last {
				parent.children[index] = top
			}
		}
		top.parents = []*sourceNode{parent}
		top.row = SourceRow{Folded: count}
	}
	return keptSourceNodes(nodes)
}

// orderSourceNodes puts children before parents, otherwise in the order of
// the history. The versions of jj changes can close a cycle that the commits
// do not have; the earliest node left then goes first.
func orderSourceNodes(nodes []*sourceNode) []*sourceNode {
	remaining := append([]*sourceNode{}, nodes...)
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].rank < remaining[j].rank })
	waiting := map[*sourceNode]int{}
	for _, node := range remaining {
		waiting[node] = len(node.children)
	}
	var ordered []*sourceNode
	for len(remaining) > 0 {
		next := 0
		for index, node := range remaining {
			if waiting[node] <= 0 {
				next = index
				break
			}
		}
		node := remaining[next]
		remaining = append(remaining[:next], remaining[next+1:]...)
		ordered = append(ordered, node)
		for _, parent := range node.parents {
			waiting[parent]--
		}
	}
	return ordered
}

// layoutSourceNodes gives each node a lane. A lane is held from a row to the
// parent it leads to. A row's first parent stays in the row's own lane, so
// that the main line is straight, and a merge's others join a lane that
// leads there or take a free one.
func layoutSourceNodes(nodes []*sourceNode) ([]SourceRow, []SourceEdge, int) {
	position := map[*sourceNode]int{}
	for index, node := range nodes {
		position[node] = index
	}
	var lanes []*sourceNode // the node each lane leads to
	hold := func(node *sourceNode) int {
		for index, held := range lanes {
			if held == nil {
				lanes[index] = node
				return index
			}
		}
		lanes = append(lanes, node)
		return len(lanes) - 1
	}
	rows := make([]SourceRow, 0, len(nodes))
	var edges []SourceEdge
	for index, node := range nodes {
		lane := -1
		for candidate, held := range lanes {
			if held == node {
				if lane < 0 {
					lane = candidate
				}
				lanes[candidate] = nil
			}
		}
		if lane < 0 {
			lane = hold(node)
			lanes[lane] = nil
		}
		node.row.Lane = lane
		for _, parent := range node.parents {
			if position[parent] <= index {
				continue // it would close a cycle
			}
			through := -1
			if lanes[lane] == nil {
				through = lane
				lanes[lane] = parent
			} else if through = slices.Index(lanes, parent); through < 0 {
				through = hold(parent)
			}
			edges = append(edges, SourceEdge{From: index, To: position[parent], Lane: through})
		}
		rows = append(rows, node.row)
	}
	return rows, edges, len(lanes)
}
