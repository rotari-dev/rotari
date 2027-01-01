package sourcerev

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// CommitPage is where a commit can be seen on the website of a remote that
// has it.
type CommitPage struct {
	// Host is the website's host, with its port when the remote's http or
	// https address has one.
	Host string
	// Repository is the repository's address there, without a trailing
	// slash. The commit's page is below it, in a form that depends on the
	// website.
	Repository string
	// CommitID is the commit to show. It is another one than asked for when
	// a jj change was rewritten and only its present version is on the
	// remote.
	CommitID string
}

// publishedChunk is how many commits one command is asked about: a revset is
// one argument, whose length the system limits.
const publishedChunk = 500

// ReadPublished finds the page of each of ids in the repository at root. The
// value is nil for a commit that no remote with a website is known to have,
// as of the last fetch or push, and the map is empty when the repository has
// no such remote. origin comes first, then the other remotes by name. Like
// ReadHistory it changes nothing in the repository and uses no network, and
// anything that is not a full commit ID is an error.
func ReadPublished(ctx context.Context, root, vcs string, ids []string) (map[string]*CommitPage, error) {
	reader, err := openHistory(ctx, root, vcs, ids)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	pages, err := readPublished(reader, ids)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("reading the %s remotes took too long", vcs)
	}
	return pages, err
}

func readPublished(reader historyReader, ids []string) (map[string]*CommitPage, error) {
	remotes, err := reader.remotes()
	if err != nil {
		return nil, err
	}
	sort.Slice(remotes, func(i, j int) bool {
		if first := remotes[i].name == "origin"; first != (remotes[j].name == "origin") {
			return first
		}
		return remotes[i].name < remotes[j].name
	})
	pages := map[string]*CommitPage{}
	for _, remote := range remotes {
		host, repository, ok := remoteWebsite(remote.url)
		if !ok {
			continue
		}
		var rest []string
		for _, id := range ids {
			if pages[id] == nil {
				pages[id] = nil
				rest = append(rest, id)
			}
		}
		for start := 0; start < len(rest); start += publishedChunk {
			found, err := reader.published(remote.name, rest[start:min(start+publishedChunk, len(rest))])
			if err != nil {
				return nil, err
			}
			for id, shown := range found {
				pages[id] = &CommitPage{Host: host, Repository: repository, CommitID: shown}
			}
		}
	}
	return pages, nil
}

type remote struct{ name, url string }

var (
	remoteHostPattern = regexp.MustCompile(`^[a-z0-9_](?:[a-z0-9._-]*[a-z0-9_])?$`)
	remotePortPattern = regexp.MustCompile(`^[0-9]{1,5}$`)
	// scpPattern is HOST:PATH with an optional user, which git takes for SSH
	// when no slash precedes the colon. A host of one letter is a Windows
	// drive, and HELPER::ADDRESS is for a program of git's.
	scpPattern = regexp.MustCompile(`^(?:[^/:@]+@)?([^/:@]{2,}):([^:].*)$`)
)

// sshHosts are the hosts that serve a website's SSH on the HTTPS port.
var sshHosts = map[string]string{"ssh.github.com": "github.com", "altssh.gitlab.com": "gitlab.com"}

// remoteWebsite returns the host and the repository's address on the website
// of a remote, without the user, password, and query of the remote's own. ok
// is false for a remote that names no host, such as a local path, or whose
// path is not of an owner and a repository.
func remoteWebsite(address string) (host, repository string, ok bool) {
	scheme, port, path := "https", "", ""
	if match := scpPattern.FindStringSubmatch(address); match != nil && !strings.Contains(address, "://") {
		host, path = match[1], match[2]
	} else {
		parsed, err := url.Parse(address)
		if err != nil {
			return "", "", false
		}
		host, path = parsed.Hostname(), parsed.Path
		switch parsed.Scheme {
		case "http", "https":
			scheme, port = parsed.Scheme, parsed.Port()
		case "ssh", "git", "git+ssh", "ssh+git":
			// The port is not the website's.
		default:
			return "", "", false
		}
	}
	host = strings.ToLower(host)
	if site := sshHosts[host]; site != "" {
		host = site
	}
	if !remoteHostPattern.MatchString(host) {
		return "", "", false
	}
	if port != "" {
		if !remotePortPattern.MatchString(port) {
			return "", "", false
		}
		host += ":" + port
	}
	parts := strings.Split(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	for index, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", "", false
		}
		parts[index] = url.PathEscape(part)
	}
	return host, scheme + "://" + host + "/" + strings.Join(parts, "/"), true
}

func (git gitHistory) remotes() ([]remote, error) {
	output, err := git.run("remote", "-v")
	if err != nil {
		return nil, err
	}
	var remotes []remote
	for _, line := range strings.Split(output, "\n") {
		name, rest, _ := strings.Cut(line, "\t")
		if address, _, fetch := strings.Cut(rest, " (fetch)"); fetch {
			remotes = append(remotes, remote{name, address})
		}
	}
	return remotes, nil
}

func (git gitHistory) published(remote string, ids []string) (map[string]string, error) {
	// Without a branch of the remote, every commit would be listed below.
	branches, err := git.run("for-each-ref", "--count=1", "--format=%(refname)", "refs/remotes/"+remote+"/")
	if err != nil || strings.TrimSpace(branches) == "" {
		return nil, err
	}
	existing, err := git.existing(ids)
	if err != nil || len(existing) == 0 {
		return nil, err
	}
	output, err := git.run(append(append([]string{"rev-list"}, existing...), "--not", "--remotes="+remote)...)
	if err != nil {
		return nil, err
	}
	unpublished := map[string]bool{}
	for _, id := range strings.Fields(output) {
		unpublished[id] = true
	}
	found := map[string]string{}
	for _, id := range existing {
		if !unpublished[id] {
			found[id] = id
		}
	}
	return found, nil
}

func (jj jjHistory) remotes() ([]remote, error) {
	output, err := jj.command("git", "remote", "list")
	if err != nil {
		return nil, err
	}
	var remotes []remote
	for _, line := range strings.Split(output, "\n") {
		if fields := strings.Fields(line); len(fields) > 1 {
			remotes = append(remotes, remote{fields[0], fields[1]})
		}
	}
	return remotes, nil
}

// published takes the visible version of a change that is on the remote for
// those versions of it that are not.
func (jj jjHistory) published(remote string, ids []string) (map[string]string, error) {
	const template = `commit_id ++ " " ++ change_id ++ "\n"`
	// changes returns the commits of a revset and the change of each.
	changes := func(revset string) (commits []string, change map[string]string, err error) {
		output, err := jj.run(revset, template)
		change = map[string]string{}
		for _, line := range strings.Split(output, "\n") {
			if fields := strings.Fields(line); len(fields) == 2 {
				commits = append(commits, fields[0])
				change[fields[0]] = fields[1]
			}
		}
		return commits, change, err
	}
	onRemote := " & ::remote_bookmarks(remote=exact:" + strconv.Quote(remote) + ")"
	asked := "(present(" + strings.Join(ids, ") | present(") + "))"
	commits, _, err := changes(asked + onRemote)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for _, id := range commits {
		found[id] = id
	}
	if len(found) == len(ids) {
		return found, nil
	}
	commits, changeOf, err := changes(asked)
	if err != nil {
		return nil, err
	}
	var wanted []string
	seen := map[string]bool{}
	for _, id := range commits {
		if change := changeOf[id]; found[id] == "" && !seen[change] {
			seen[change] = true
			wanted = append(wanted, change)
		}
	}
	if len(wanted) == 0 {
		return found, nil
	}
	versions, versionChange, err := changes("(change_id(" + strings.Join(wanted, ") | change_id(") + "))" + onRemote)
	if err != nil {
		return nil, err
	}
	present := map[string]string{}
	for _, id := range versions {
		if change := versionChange[id]; present[change] == "" {
			present[change] = id
		}
	}
	for _, id := range commits {
		if version := present[changeOf[id]]; found[id] == "" && version != "" {
			found[id] = version
		}
	}
	return found, nil
}
