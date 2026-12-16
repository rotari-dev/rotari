// Package updatecheck asks where rotari's releases are published for the latest one
// and compares it with the running version. It fetches only when asked: nothing in
// rotari calls it on a timer or at startup.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultURL is GitHub's latest-release endpoint for rotari, which leaves out drafts and
// pre-releases.
const DefaultURL = "https://api.github.com/repos/rotari-dev/rotari/releases/latest"

// releasePagePrefix is where GitHub shows a rotari release and its notes, followed by
// the release's tag.
const releasePagePrefix = "https://github.com/rotari-dev/rotari/releases/tag/"

// releaseTagPattern is a tag the release workflow publishes notes for.
var releaseTagPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// ReleaseNotesURL is the page of the release whose version (as main.version holds it,
// such as "v0.1.37") is given, which carries its notes. A version that is not a release
// tag vX.Y.Z, such as "dev", has none: ok is false. It asks nothing over the network.
func ReleaseNotesURL(version string) (page string, ok bool) {
	if len(version) > maxTag || !releaseTagPattern.MatchString(version) {
		return "", false
	}
	return releasePagePrefix + version, true
}

const (
	// requestTimeout bounds one fetch, so a host with no route out answers soon.
	requestTimeout = 10 * time.Second
	// cacheFor keeps a successful answer, so repeated clicks stay far inside GitHub's
	// unauthenticated limit of 60 requests an hour per address.
	cacheFor = 10 * time.Minute
	// maxBody is the most of the reply read; a release object is a few kilobytes.
	maxBody = 1 << 20
	// maxTag is the longest tag accepted, so a reply cannot fill the page.
	maxTag = 64
)

// Outcome is what a check found.
type Outcome string

const (
	// UpdateAvailable means the latest release is newer than this rotari.
	UpdateAvailable Outcome = "update_available"
	// UpToDate means this rotari is the latest release or newer.
	UpToDate Outcome = "up_to_date"
	// UnknownCurrent means this rotari has no release version to compare, as a
	// development build has not.
	UnknownCurrent Outcome = "unknown_current"
)

// Result is a check's answer. Current is the version compared, Latest the latest
// release's tag, and URL its release page.
type Result struct {
	Outcome Outcome `json:"outcome"`
	Current string  `json:"current"`
	Latest  string  `json:"latest"`
	URL     string  `json:"url"`
}

// Checker answers checks for one running version, sharing a fetch among concurrent
// checks and keeping a successful answer for a while. Failures are not kept.
type Checker struct {
	current   string
	url       string
	client    *http.Client
	userAgent string
	now       func() time.Time

	mu       sync.Mutex
	cached   *Result
	cachedAt time.Time
	inflight *call
}

type call struct {
	done   chan struct{}
	result Result
	err    error
}

// New returns a Checker for the running version (as main.version holds it, such as
// "v0.1.34" or "dev") that asks releaseURL, or DefaultURL when it is empty. A releaseURL
// that is not an absolute http or https URL is an error.
func New(current, releaseURL string) (*Checker, error) {
	if releaseURL == "" {
		releaseURL = DefaultURL
	}
	if err := checkWebURL(releaseURL); err != nil {
		return nil, fmt.Errorf("update check URL %q: %w", releaseURL, err)
	}
	return &Checker{
		current:   current,
		url:       releaseURL,
		client:    &http.Client{Timeout: requestTimeout, CheckRedirect: sameHostRedirect},
		userAgent: "rotari/" + userAgentVersion(current),
		now:       time.Now,
	}, nil
}

// Check returns the comparison with the latest release, fetching it unless a recent
// answer is kept. An error says why the latest release is not known; it is never
// reported as up to date.
func (c *Checker) Check(ctx context.Context) (Result, error) {
	c.mu.Lock()
	if c.cached != nil && c.now().Sub(c.cachedAt) < cacheFor {
		result := *c.cached
		c.mu.Unlock()
		return result, nil
	}
	if pending := c.inflight; pending != nil {
		c.mu.Unlock()
		select {
		case <-pending.done:
			return pending.result, pending.err
		case <-ctx.Done():
			return Result{}, ctx.Err()
		}
	}
	pending := &call{done: make(chan struct{})}
	c.inflight = pending
	c.mu.Unlock()

	// The fetch is not tied to the first caller's request, so one closed tab does not
	// fail the others waiting on it; the client's timeout bounds it.
	pending.result, pending.err = c.fetch(context.WithoutCancel(ctx))

	c.mu.Lock()
	c.inflight = nil
	if pending.err == nil {
		result := pending.result
		c.cached = &result
		c.cachedAt = c.now()
	}
	c.mu.Unlock()
	close(pending.done)
	return pending.result, pending.err
}

func (c *Checker) fetch(ctx context.Context) (Result, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return Result{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", c.userAgent)
	response, err := c.client.Do(request)
	var elsewhere *redirectedError
	if errors.As(err, &elsewhere) {
		return Result{}, fmt.Errorf("%s redirected the request to %s; a network sign-in page or proxy may be answering in its place", hostOf(c.url), elsewhere.target)
	}
	if err != nil {
		return Result{}, fmt.Errorf("asking %s: %w", hostOf(c.url), unwrapURLError(err))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("%s answered %s", hostOf(c.url), statusText(response))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return Result{}, fmt.Errorf("reading the answer from %s: %w", hostOf(c.url), err)
	}
	if len(body) > maxBody {
		return Result{}, fmt.Errorf("the answer from %s is larger than %d bytes", hostOf(c.url), maxBody)
	}
	var release struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if kind := mediaType(response); kind == "text/html" || kind == "application/xhtml+xml" {
		return Result{}, fmt.Errorf("%s answered with %s, not a release in JSON; a network sign-in page or proxy may be answering in its place", hostOf(c.url), kind)
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return Result{}, fmt.Errorf("the answer from %s is not a release: %w", hostOf(c.url), err)
	}
	latest, ok := parseVersion(release.TagName)
	if !ok || len(release.TagName) > maxTag || !strings.HasPrefix(release.TagName, "v") {
		return Result{}, fmt.Errorf("the latest release from %s has no release version (tag %q)", hostOf(c.url), truncate(release.TagName))
	}
	if err := checkWebURL(release.HTMLURL); err != nil {
		return Result{}, fmt.Errorf("the latest release from %s has an unusable page address: %w", hostOf(c.url), err)
	}
	result := Result{Current: c.current, Latest: release.TagName, URL: release.HTMLURL}
	current, ok := parseVersion(c.current)
	switch {
	case !ok:
		result.Outcome = UnknownCurrent
	case current.less(latest):
		result.Outcome = UpdateAvailable
	default:
		result.Outcome = UpToDate
	}
	return result, nil
}

// version is a release version's numbers. A pre-release suffix counts as earlier than
// the same numbers without one.
type version struct {
	parts      [3]int
	prerelease bool
}

var versionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?$`)

func parseVersion(text string) (version, bool) {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return version{}, false
	}
	var parsed version
	for index := range parsed.parts {
		number, err := strconv.Atoi(match[index+1])
		if err != nil {
			return version{}, false
		}
		parsed.parts[index] = number
	}
	parsed.prerelease = match[4] != ""
	return parsed, true
}

func (v version) less(other version) bool {
	for index := range v.parts {
		if v.parts[index] != other.parts[index] {
			return v.parts[index] < other.parts[index]
		}
	}
	return v.prerelease && !other.prerelease
}

// maxRedirects is how many redirects within the endpoint's host are followed, as a
// renamed repository's are.
const maxRedirects = 5

// redirectedError is a redirect to another host than the endpoint's, which a check does
// not follow: a network's sign-in page answers that way. target is the address without
// its query, which may hold a token.
type redirectedError struct {
	target string
}

func (e *redirectedError) Error() string { return "redirected to " + e.target }

// sameHostRedirect follows a redirect only to the first request's scheme and host.
func sameHostRedirect(request *http.Request, via []*http.Request) error {
	first := via[0].URL
	if request.URL.Host != first.Host || request.URL.Scheme != first.Scheme {
		return &redirectedError{target: withoutQuery(request.URL)}
	}
	if len(via) > maxRedirects {
		return fmt.Errorf("more than %d redirects", maxRedirects)
	}
	return nil
}

// withoutQuery is address's scheme, host, and path, cut to a readable length.
func withoutQuery(address *url.URL) string {
	text := (&url.URL{Scheme: address.Scheme, Host: address.Host, Path: address.Path}).String()
	const limit = 200
	if len(text) > limit {
		text = text[:limit] + "..."
	}
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, text)
}

// mediaType is the reply's Content-Type without parameters, empty when it has none. A
// page in HTML is what a network's sign-in page or block page answers with.
func mediaType(response *http.Response) string {
	kind, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil {
		return ""
	}
	return kind
}

// checkWebURL accepts an absolute http or https URL with a host, which is all a link in
// the page or a request may be.
func checkWebURL(text string) error {
	parsed, err := url.Parse(text)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return errors.New("not an http or https address")
	}
	if parsed.Host == "" {
		return errors.New("no host")
	}
	return nil
}

func hostOf(text string) string {
	if parsed, err := url.Parse(text); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return text
}

// unwrapURLError drops url.Error's method and address, which the message already names.
func unwrapURLError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return fmt.Errorf("no answer within %s", requestTimeout)
		}
		return urlErr.Err
	}
	return err
}

func statusText(response *http.Response) string {
	text := response.Status
	if text == "" {
		text = strconv.Itoa(response.StatusCode)
	}
	if (response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests) &&
		response.Header.Get("X-RateLimit-Remaining") == "0" {
		text += " (request limit reached; try again later)"
	}
	return text
}

func truncate(text string) string {
	const limit = maxTag
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "..."
}

// userAgentVersion keeps the User-Agent a plain token.
func userAgentVersion(current string) string {
	if current == "" || strings.ContainsFunc(current, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "unknown"
	}
	return current
}
