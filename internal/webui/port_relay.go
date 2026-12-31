package webui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/openedports"
	"github.com/rotari-dev/rotari/internal/portlistener"
)

// A port that a program of this user listens on opens at
// http://pPORT.localhost through the Web UI's own port, so that a browser that
// reaches the Web UI over ssh -L reaches the program too. The name, unlike a
// path of the Web UI, makes the program's page another site: it holds no
// sign-in of rotari and cannot call its API, and its own paths need no prefix.

const (
	// portScheme starts every address of a relayed port, and of the Web UI that
	// relays it.
	portScheme = "http://" // NOSONAR: rotari web serves plain HTTP, and a port is relayed only over a direct loopback connection, where ssh -L ends as well.
	// portHostSuffix follows pPORT in a relayed port's host name. Browsers
	// resolve every name under localhost to the machine they run on.
	portHostSuffix = ".localhost"
	// portEnterPath, on a relayed name, exchanges a ticket for that name's own
	// session cookie, and then checks that a tab's browser kept it. It is the one
	// path the program does not receive.
	portEnterPath = "/_rotari_port/enter"
	// portSignInPath, on the Web UI's name, sends a signed-in browser that has
	// no session on a relayed name back there with a ticket.
	portSignInPath = "/_auth/port"

	portSessionCookie   = "rotari_port_session"
	portSessionLifetime = 12 * time.Hour
	// portHomeCookie, after the session cookie's name, keeps the name the Web UI
	// was open at, since its session is only sent there.
	portHomeCookie     = "_home"
	portHomeLifetime   = 365 * 24 * time.Hour
	portTicketLifetime = time.Minute
)

var portHostForm = regexp.MustCompile(`^p([1-9][0-9]{0,4})(?:-([0-9a-f]{16}))?\.localhost$`)

// portTarget is what a relayed name opens: a port of this host, or with job,
// a jobPort's ID, one of the host that job runs on.
type portTarget struct {
	port int
	job  string
}

// label is the target's part of its name before portHostSuffix.
func (target portTarget) label() string {
	label := "p" + strconv.Itoa(target.port)
	if target.job != "" {
		label += "-" + target.job
	}
	return label
}

// query names the target to portSignInPath.
func (target portTarget) query(next string) string {
	values := url.Values{"port": {strconv.Itoa(target.port)}, "next": {next}}
	if target.job != "" {
		values.Set("job", target.job)
	}
	return values.Encode()
}

// PortRelay relays the ports in the Web UI's list. Whether a port
// may be relayed is looked up for every connection to it, and nothing of a
// connection outlives rotari web.
type PortRelay struct {
	store openedports.Store

	mu         sync.Mutex
	tickets    map[string]portTicket
	sessions   map[string]portSession
	transports map[portTarget]*http.Transport
	// jobs are the ports of jobs on other hosts, kept only in memory.
	jobs map[portTarget]*jobPort
	// overSSH says that those may be connected to.
	overSSH bool
}

// portTicket carries a sign-in from the Web UI's name to a relayed one, once.
type portTicket struct {
	target  portTarget
	next    string
	home    string
	expires time.Time
}

// portSession lets one browser open one port. Its context ends with it, and
// with the context every request and WebSocket it carries.
type portSession struct {
	target portTarget
	// framed is set for a session that began in a tab of the Web UI, where the
	// browser sends only cookies made for a page within another site's.
	framed bool
	ctx    context.Context
	end    context.CancelFunc
}

// NewPortRelay returns the relay that remembers the ports it opened in store.
// With overSSH it also connects to the ports of jobs on other hosts.
func NewPortRelay(store openedports.Store, overSSH bool) *PortRelay {
	return &PortRelay{store: store, tickets: map[string]portTicket{}, sessions: map[string]portSession{}, transports: map[portTarget]*http.Transport{},
		jobs: map[portTarget]*jobPort{}, overSSH: overSSH}
}

// portRefusal is why a port is not relayed now, for whoever opens it.
type portRefusal struct {
	status  int
	message string
}

func (refusal portRefusal) Error() string { return refusal.message }

// Handler relays what is addressed to pPORT.localhost, or to a job's
// pPORT-ID.localhost, and hands the rest to
// next. It goes around the guards and the sign-in of the Web UI, whose names
// and session are not a relayed port's.
func (relay *PortRelay) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		target, ok := relayedPort(request.Host)
		if !ok {
			next.ServeHTTP(writer, request)
			return
		}
		relay.serve(writer, request, target)
	})
}

// relayedPort is what a Host of the form of portHostForm names.
func relayedPort(host string) (portTarget, bool) {
	match := portHostForm.FindStringSubmatch(requestHostName(host))
	if match == nil {
		return portTarget{}, false
	}
	port, err := strconv.Atoi(match[1])
	return portTarget{port: port, job: match[2]}, err == nil && port <= 65535
}

// portAddress is a path of a relayed port as the browser that sent request
// reaches it: at the port that brought it to the Web UI.
func portAddress(request *http.Request, target portTarget, path string) string {
	return portScheme + withPortOf(request.Host, target.label()+portHostSuffix) + path
}

// withPortOf is name with the port that host has. Host may hold more than a
// number there, such as 80@example.com, which would name another host.
func withPortOf(host, name string) string {
	if _, port, err := net.SplitHostPort(host); err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err == nil {
			return net.JoinHostPort(name, port)
		}
	}
	return name
}

func (relay *PortRelay) serve(writer http.ResponseWriter, request *http.Request, target portTarget) {
	// The session's cookie crosses plain HTTP, so only on this host, where
	// ssh -L ends as well.
	if !isLoopbackConnection(request) {
		http.Error(writer, "a port opens only over a direct connection to localhost, or through ssh -L", http.StatusForbidden)
		return
	}
	if request.URL.Path == portEnterPath {
		relay.enter(writer, request, target)
		return
	}
	session, ok := relay.session(request, target)
	if !ok {
		noCacheAuthResponse(writer)
		if isHTMLNavigation(request) {
			http.Redirect(writer, request, portScheme+withPortOf(request.Host, portHome(request))+portSignInPath+"?"+target.query(request.URL.RequestURI()), http.StatusSeeOther) // NOSONAR: always this host; portHome is one of two loopback names, and withPortOf adds only a number.
			return
		}
		http.Error(writer, "authentication required", http.StatusUnauthorized)
		return
	}
	if (request.Method != http.MethodGet && request.Method != http.MethodHead || isUpgrade(request)) && fromAnotherOrigin(request) {
		http.Error(writer, "cross-origin request from "+request.Header.Get("Origin")+" rejected", http.StatusForbidden)
		return
	}
	// Lax keeps the cookie of a browser tab from what another site's page
	// embeds; that of a Web UI tab would be sent there.
	if fromAnotherSite(request) {
		http.Error(writer, "request from another site's page rejected", http.StatusForbidden)
		return
	}
	if target.job == "" && target.port == servingPort(request) {
		http.Error(writer, ownPortRefusal(target.port).Error(), http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()
	defer context.AfterFunc(session.ctx, cancel)()
	relay.proxy(target, session.framed).ServeHTTP(writer, request.WithContext(ctx))
}

// fromAnotherOrigin reports a request that a page of another origin made. The
// session's cookie is SameSite=Lax, so a browser does not send it then; this
// holds where one would. A page that hides its origin is taken at the
// browser's word that it is the same.
func fromAnotherOrigin(request *http.Request) bool {
	origin := request.Header.Get("Origin")
	return origin != "" && !strings.EqualFold(origin, portScheme+request.Host) && request.Header.Get("Sec-Fetch-Site") != "same-origin"
}

// fromAnotherSite reports a request, other than following a link, that a page of
// another site made. A WebSocket is judged by its Origin.
func fromAnotherSite(request *http.Request) bool {
	switch request.Header.Get("Sec-Fetch-Site") {
	case "", "none", "same-origin":
		return false
	}
	return request.Header.Get("Sec-Fetch-Mode") != "navigate" && !isUpgrade(request)
}

// isFramed reports a page asked for by a frame, as a tab of the Web UI is.
func isFramed(request *http.Request) bool {
	return request.Header.Get("Sec-Fetch-Dest") == "iframe"
}

// servingPort is the port this server took the request on.
func servingPort(request *http.Request) int {
	if address, ok := request.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
		return address.Port
	}
	return 0
}

func ownPortRefusal(port int) portRefusal {
	return portRefusal{http.StatusConflict, fmt.Sprintf("Port %d is this rotari web itself.", port)}
}

// ticket returns the address that signs the browser that sent request in to
// target and then opens next, a path there.
func (relay *PortRelay) ticket(request *http.Request, target portTarget, next string) string {
	id := rand.Text()
	now := time.Now()
	relay.mu.Lock()
	defer relay.mu.Unlock()
	for old, ticket := range relay.tickets {
		if !now.Before(ticket.expires) {
			delete(relay.tickets, old)
		}
	}
	relay.tickets[id] = portTicket{target: target, next: next, home: requestHostName(request.Host), expires: now.Add(portTicketLifetime)}
	return portAddress(request, target, portEnterPath+"?ticket="+id)
}

// enter gives the browser its session for target in exchange for a ticket.
func (relay *PortRelay) enter(writer http.ResponseWriter, request *http.Request, target portTarget) {
	noCacheAuthResponse(writer)
	writer.Header().Set("Referrer-Policy", "no-referrer")
	query := request.URL.Query()
	if query.Has("kept") {
		relay.checkKept(writer, request, target, portPath(query.Get("next")))
		return
	}
	id := query.Get("ticket")
	framed := isFramed(request)
	relay.mu.Lock()
	ticket, ok := relay.tickets[id]
	delete(relay.tickets, id)
	relay.mu.Unlock()
	if !ok || ticket.target != target || !time.Now().Before(ticket.expires) {
		http.Error(writer, "This link was already used or is too old. Open the port again from Ports in the Web UI, or from the job's log.", http.StatusForbidden)
		return
	}
	value := rand.Text()
	ctx, end := context.WithTimeout(context.Background(), portSessionLifetime)
	relay.mu.Lock()
	for old, session := range relay.sessions {
		if session.ctx.Err() != nil {
			delete(relay.sessions, old)
		}
	}
	relay.sessions[value] = portSession{target: target, framed: framed, ctx: ctx, end: end}
	relay.mu.Unlock()
	setCookie := func(name, value string, lifetime time.Duration) {
		cookie := &http.Cookie{ // NOSONAR: only a direct loopback connection gets here, over plain HTTP, where Safari would discard a Secure cookie; see docs/SECURITY.md.
			Name:     name,
			Value:    value,
			Path:     "/",
			MaxAge:   int(lifetime.Seconds()),
			HttpOnly: true,
			// Strict would leave the cookie out of the redirect below, which
			// starts at the Web UI, another site.
			SameSite: http.SameSiteLaxMode,
		}
		if framed {
			// Partitioned keeps it to frames within the Web UI's own site.
			cookie.SameSite, cookie.Secure, cookie.Partitioned = http.SameSiteNoneMode, true, true
		}
		http.SetCookie(writer, cookie) // NOSONAR: Secure is left out only outside a frame, for the reason above.
	}
	setCookie(portCookieName(request), value, portSessionLifetime)
	setCookie(portCookieName(request)+portHomeCookie, ticket.home, portHomeLifetime)
	next := ticket.next
	if framed {
		// Without the cookie, the page would come back for another ticket
		// without end.
		next = portEnterPath + "?" + url.Values{"kept": {""}, "next": {next}}.Encode()
	}
	writer.Header().Set("Location", next)
	writer.WriteHeader(http.StatusSeeOther)
}

// checkKept goes on to next in a tab whose browser kept the session, and
// otherwise offers a browser tab.
func (relay *PortRelay) checkKept(writer http.ResponseWriter, request *http.Request, target portTarget, next string) {
	if _, ok := relay.session(request, target); ok {
		writer.Header().Set("Location", next)
		writer.WriteHeader(http.StatusSeeOther)
		return
	}
	address := portAddress(request, target, next)
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'")
	writer.WriteHeader(http.StatusForbidden)
	_, _ = fmt.Fprintf(writer, `<!doctype html><html lang="en"><meta charset="utf-8"><title>Port %d</title><p>This browser does not keep the sign-in of a port inside a tab of the Web UI. <a href="%s" target="_blank" rel="noopener">Open port %d in a browser tab</a></p></html>`, target.port, html.EscapeString(address), target.port)
}

// portCookieName is the session's cookie at the port the browser reaches this
// server at. Cookies do not tell ports apart, so one name for all would let
// two rotari web, such as one here and one through ssh -L, end each other's.
func portCookieName(request *http.Request) string {
	if _, port, err := net.SplitHostPort(request.Host); err == nil {
		return portSessionCookie + "_" + port
	}
	return portSessionCookie
}

// portHome is the Web UI's name for a browser to sign in at: the one it opened
// the port from, or localhost.
func portHome(request *http.Request) string {
	if cookie, err := request.Cookie(portCookieName(request) + portHomeCookie); err == nil && cookie.Value == "127.0.0.1" {
		return cookie.Value
	}
	return "localhost"
}

func (relay *PortRelay) session(request *http.Request, target portTarget) (portSession, bool) {
	cookie, err := request.Cookie(portCookieName(request))
	if err != nil {
		return portSession{}, false
	}
	relay.mu.Lock()
	defer relay.mu.Unlock()
	session, ok := relay.sessions[cookie.Value]
	return session, ok && session.target == target && session.ctx.Err() == nil
}

// endSessions ends the sessions of target, or of every one for the zero value.
func (relay *PortRelay) endSessions(target portTarget) {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	for id, session := range relay.sessions {
		if target == (portTarget{}) || session.target == target {
			session.end()
			delete(relay.sessions, id)
		}
	}
	for id, ticket := range relay.tickets {
		if target == (portTarget{}) || ticket.target == target {
			delete(relay.tickets, id)
		}
	}
}

// SignOut ends every relayed page's session, as signing out of the Web UI
// does, and the connections to other hosts.
func (relay *PortRelay) SignOut() {
	relay.endSessions(portTarget{})
	relay.closeJobPorts()
}

// Close is SignOut for a server that stops, which leaves no ssh behind.
func (relay *PortRelay) Close() { relay.SignOut() }

// signIn answers portSignInPath on the Web UI's name. A browser leaves the
// Web UI's SameSite=Strict cookie out of a navigation that another site
// started, and the relayed name is one, so without a session the page first
// comes back here by itself, and only then is asked to sign in. Only a port
// already in the list opens this way: a link on any page can lead here.
//
// With again it answers a page that goes on to the port, not a redirect: one
// that follows the sign-in form would be held to the form's form-action, which
// allows no other site.
func (relay *PortRelay) signIn(writer http.ResponseWriter, request *http.Request, signedIn bool) {
	noCacheAuthResponse(writer)
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := request.URL.Query()
	port, err := strconv.Atoi(query.Get("port"))
	if err != nil || port < 1 || port > 65535 {
		http.Error(writer, portNumberProblem, http.StatusBadRequest)
		return
	}
	target := portTarget{port: port, job: query.Get("job")}
	if _, ok := relayedPort(target.label() + portHostSuffix); !ok {
		http.Error(writer, "job names no job's port", http.StatusBadRequest)
		return
	}
	again := query.Has("again")
	query.Del("again")
	if !signedIn {
		here := portSignInPath + "?" + query.Encode()
		if again {
			http.Redirect(writer, request, webLoginPath+"?next="+url.QueryEscape(here+"&again=1"), http.StatusSeeOther)
			return
		}
		goOnToPort(writer, port, here+"&again=1")
		return
	}
	if !isDirectLoopbackRequest(request) {
		http.Error(writer, portsNeedLocalhost, http.StatusForbidden)
		return
	}
	if target.job != "" {
		if _, err := relay.openJobPort(target); err != nil {
			http.Error(writer, err.Error(), http.StatusForbidden)
			return
		}
	} else {
		ports, err := relay.store.List()
		if err != nil {
			http.Error(writer, "could not read the list of ports: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if !slices.ContainsFunc(ports, func(kept openedports.Port) bool { return kept.Port == port }) {
			http.Error(writer, fmt.Sprintf("Port %d is not in the Ports list of the Web UI. Open it from there first.", port), http.StatusForbidden)
			return
		}
	}
	address := relay.ticket(request, target, portPath(query.Get("next")))
	if again {
		goOnToPort(writer, port, address)
		return
	}
	http.Redirect(writer, request, address, http.StatusSeeOther) // NOSONAR: address is a relayed name, with a checked port, at a path of the relay's own.
}

// goOnToPort answers a page of the Web UI that leads on to target by itself.
func goOnToPort(writer http.ResponseWriter, port int, target string) {
	target = html.EscapeString(target)
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'; base-uri 'none'")
	_, _ = fmt.Fprintf(writer, `<!doctype html><html lang="en"><meta charset="utf-8"><title>Opening port %d</title><meta http-equiv="refresh" content="0;url=%s"><p><a href="%s">Open port %d</a></p></html>`, port, target, target, port)
}

// portPath is a path, with its query and fragment, to open on a relayed port,
// or / for anything that would lead elsewhere.
func portPath(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") ||
		strings.HasPrefix(parsed.Path, "//") || strings.Contains(value, `\`) || parsed.Path == portEnterPath {
		return "/"
	}
	path := parsed.RequestURI()
	if fragment := parsed.EscapedFragment(); fragment != "" {
		path += "#" + fragment
	}
	return path
}

// portsHere looks ports up on this host.
func portsHere(ports ...int) (map[int]portlistener.Status, error) {
	statuses, err := portlistener.Lookup(ports...)
	if err != nil {
		return nil, fmt.Errorf("cannot tell who listens on a port: %w", err)
	}
	return statuses, nil
}

// refusePort is why port, in the state it is in, is not relayed; nil when it
// is.
func refusePort(port int, status portlistener.Status) error {
	switch status.State {
	case portlistener.Running:
		return nil
	case portlistener.Unavailable:
		return portRefusal{http.StatusForbidden, fmt.Sprintf("Port %d is in use by another user on %s, so rotari does not open it.", port, thisHost())}
	}
	return portRefusal{http.StatusBadGateway, fmt.Sprintf("Nothing is running on port %d of %s.", port, thisHost())}
}

func thisHost() string {
	if host, err := os.Hostname(); err == nil && host != "" {
		return host
	}
	return "this host"
}

// dialPort connects to port on this host's loopback. It checks who listens
// before, so that another user's program is never even connected to, and
// after, since the port may have changed hands meanwhile.
func dialPort(ctx context.Context, port int) (net.Conn, error) {
	status, err := portStatus(port)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var problem error
	for _, address := range status.Addresses {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address, strconv.Itoa(port)))
		if err != nil {
			problem = err
			continue
		}
		after, err := portStatus(port)
		if err == nil && !after.Reaches(address) {
			err = refusePort(port, portlistener.Status{State: portlistener.Unavailable})
		}
		if err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	}
	return nil, problem
}

// portStatus is the status of a port that may be relayed, or why it may not.
func portStatus(port int) (portlistener.Status, error) {
	statuses, err := portsHere(port)
	if err != nil {
		return portlistener.Status{}, err
	}
	return statuses[port], refusePort(port, statuses[port])
}

func (relay *PortRelay) transport(target portTarget) *http.Transport {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	if transport := relay.transports[target]; transport != nil {
		return transport
	}
	dial, idle := func(ctx context.Context) (net.Conn, error) { return dialPort(ctx, target.port) }, 30*time.Second
	if target.job != "" {
		dial, idle = func(context.Context) (net.Conn, error) { return relay.dialJobPort(target) }, jobPortIdle
	}
	transport := &http.Transport{
		Proxy:               nil,
		DialContext:         func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     idle,
		// The browser and the program settle compression between them.
		DisableCompression: true,
	}
	relay.transports[target] = transport
	return transport
}

// proxy relays to target. The program is addressed as localhost:PORT, in Host
// and in the Origin and Referer of its own pages, since many refuse any other
// name; X-Forwarded-Host tells one that writes whole addresses what the
// browser used. framed answers a tab of the Web UI.
func (relay *PortRelay) proxy(target portTarget, framed bool) *httputil.ReverseProxy {
	port := target.port
	local := "localhost:" + strconv.Itoa(port)
	return &httputil.ReverseProxy{
		Rewrite: func(out *httputil.ProxyRequest) {
			out.Out.URL.Scheme, out.Out.URL.Host, out.Out.Host = "http", local, local
			public := portScheme + out.In.Host
			for _, name := range []string{"Origin", "Referer"} {
				if rest, ok := strings.CutPrefix(out.In.Header.Get(name), public); ok && (rest == "" || rest[0] == '/') {
					out.Out.Header.Set(name, portScheme+local+rest)
				}
			}
			out.Out.Header.Set("X-Forwarded-Host", out.In.Host)
			out.Out.Header.Set("X-Forwarded-Proto", "http")
			out.Out.Header.Del("X-Rotari-Token")
			withoutRotariCookies(out.Out.Header)
		},
		Transport:     relay.transport(target),
		FlushInterval: -1,
		ModifyResponse: func(response *http.Response) error {
			public := response.Request.Header.Get("X-Forwarded-Host")
			keepOnRelayedName(response.Header, port, public)
			if framed {
				allowInTab(response.Header, public)
			}
			return nil
		},
		ErrorHandler: func(writer http.ResponseWriter, _ *http.Request, err error) {
			var refusal portRefusal
			if errors.As(err, &refusal) {
				noCacheAuthResponse(writer)
				message := refusal.message
				if refusal.status == http.StatusBadGateway && target.job == "" {
					message += " Start the program again, then reload this page."
				}
				http.Error(writer, message, refusal.status)
				return
			}
			http.Error(writer, fmt.Sprintf("the program on port %d did not answer: %v", port, err), http.StatusBadGateway)
		},
	}
}

// withoutRotariCookies leaves out rotari's own cookies and keeps the rest as
// the browser wrote them.
func withoutRotariCookies(header http.Header) {
	var kept []string
	for _, line := range header.Values("Cookie") {
		for part := range strings.SplitSeq(line, ";") {
			part = strings.TrimSpace(part)
			if name, _, _ := strings.Cut(part, "="); part != "" && !strings.HasPrefix(name, portSessionCookie) && name != webSessionCookie && name != launchAuthCookie {
				kept = append(kept, part)
			}
		}
	}
	header.Del("Cookie")
	if len(kept) > 0 {
		header.Set("Cookie", strings.Join(kept, "; "))
	}
}

// allowInTab lets a program's page show in a tab of the Web UI, and in frames
// of its own there, whatever it says of frames, and in no other page's. Its
// cookies become ones that the browser sends there.
func allowInTab(header http.Header, public string) {
	header.Del("X-Frame-Options")
	policies := header.Values("Content-Security-Policy")
	header.Del("Content-Security-Policy")
	for _, policy := range policies {
		// A comma separates whole policies, and is in none.
		for part := range strings.SplitSeq(policy, ",") {
			directives := slices.DeleteFunc(strings.Split(part, ";"), func(directive string) bool {
				name, _, _ := strings.Cut(strings.TrimSpace(directive), " ")
				return name == "" || strings.EqualFold(name, "frame-ancestors")
			})
			if len(directives) > 0 {
				header.Add("Content-Security-Policy", strings.Join(directives, ";"))
			}
		}
	}
	header.Add("Content-Security-Policy", "frame-ancestors 'self' "+portScheme+withPortOf(public, "localhost")+" "+portScheme+withPortOf(public, "127.0.0.1"))
	cookies := header.Values("Set-Cookie")
	header.Del("Set-Cookie")
	for _, cookie := range cookies {
		parts := slices.DeleteFunc(strings.Split(cookie, ";"), func(part string) bool {
			name, _, _ := strings.Cut(part, "=")
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "samesite", "secure", "partitioned":
				return true
			}
			return false
		})
		header.Add("Set-Cookie", strings.Join(parts, ";")+"; SameSite=None; Secure; Partitioned")
	}
}

// portTabAddress is the Web UI's address that opens path of target, in a tab
// of the Web UI and again whenever that tab loads.
func portTabAddress(target portTarget, path string) string {
	return portSignInPath + "?" + target.query(path)
}

// keepOnRelayedName changes what a program answered as localhost:PORT to fit
// the name the browser knows, public: a redirect to itself, and cookies, which
// may neither name a wider domain nor replace the relay's own.
func keepOnRelayedName(header http.Header, port int, public string) {
	if target, err := url.Parse(header.Get("Location")); err == nil && target.Scheme == "http" &&
		slices.Contains([]string{"localhost", "127.0.0.1", "::1", "0.0.0.0"}, target.Hostname()) && target.Port() == strconv.Itoa(port) {
		target.Host = public
		header.Set("Location", target.String())
	}
	cookies := header.Values("Set-Cookie")
	header.Del("Set-Cookie")
	for _, cookie := range cookies {
		parts := strings.Split(cookie, ";")
		if name, _, _ := strings.Cut(parts[0], "="); strings.HasPrefix(strings.TrimSpace(name), portSessionCookie) {
			continue
		}
		parts = slices.DeleteFunc(parts, func(part string) bool {
			name, _, _ := strings.Cut(part, "=")
			return strings.EqualFold(strings.TrimSpace(name), "domain")
		})
		header.Add("Set-Cookie", strings.Join(parts, ";"))
	}
}
