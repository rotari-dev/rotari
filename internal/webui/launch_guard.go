package webui

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// loopbackHostNames are always accepted as Host while launching or the terminal
// is enabled, with any port: SSH forwarding can use a different local port, and DNS
// rebinding needs an attacker's name, not these.
var loopbackHostNames = []string{"localhost", "127.0.0.1", "::1"}

// WithExecGuard protects a server that can launch commands from requests a
// browser makes on behalf of another site:
//
//   - Host must be a loopback name or one of allowedHosts (DNS rebinding).
//   - A request that is not GET or HEAD, and a WebSocket handshake, must
//     carry an Origin equal to its own scheme and Host, or, without Origin,
//     an X-Rotari-Token or bearer Authorization header, which a browser
//     never adds by itself. A missing Origin is never taken as proof that
//     the request is same-origin.
//
// Authentication itself is WithAuthToken's job. WithControlGuard still
// applies inside it.
func WithExecGuard(next http.Handler, allowedHosts []string) http.Handler {
	allowed := hostAllowList(allowedHosts)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host := requestHostName(request.Host)
		if !allowed[host] {
			http.Error(writer, "Host "+request.Host+" is not allowed while launching or the terminal is enabled; open the server as localhost, or restart rotari web with --allowed-host "+host, http.StatusMisdirectedRequest)
			return
		}
		// A WebSocket handshake is a GET, but it opens a channel another
		// site could drive, such as a launched notebook's kernel.
		if (request.Method != http.MethodGet && request.Method != http.MethodHead) || isUpgrade(request) {
			if message := crossOriginRejection(request, execGuardContext); message != "" {
				http.Error(writer, message, http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

// WithControlGuard protects a live server's state-changing requests from
// requests a browser makes on behalf of another site, whatever its flags.
// Every request other than GET or HEAD:
//
//   - must have a Host that is a loopback name or one of allowedHosts (DNS
//     rebinding), or gets 421;
//   - must carry an Origin equal to its own scheme and Host, or, without
//     Origin, an X-Rotari-Token or bearer Authorization header, or gets 403;
//   - when it is for the control API (/api/ and /_server/, also under a
//     basedir's /_basedir/ID/), must be Content-Type: application/json,
//     which a form or a simple request from another site cannot send without
//     a CORS preflight, or gets 415.
//
// The checks come before authentication and before any handler reads the
// body.
func WithControlGuard(next http.Handler, allowedHosts []string) http.Handler {
	allowed := hostAllowList(allowedHosts)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet || request.Method == http.MethodHead {
			next.ServeHTTP(writer, request)
			return
		}
		host := requestHostName(request.Host)
		if !allowed[host] {
			http.Error(writer, "Host "+request.Host+" is not allowed to change state; open the server as localhost, or restart rotari web with --allowed-host "+host, http.StatusMisdirectedRequest)
			return
		}
		if message := crossOriginRejection(request, controlGuardContext); message != "" {
			http.Error(writer, message, http.StatusForbidden)
			return
		}
		if isControlAPIPath(request.URL.Path) {
			if mediaType, _, err := mime.ParseMediaType(request.Header.Get(headerContentType)); err != nil || mediaType != "application/json" {
				http.Error(writer, "a state-changing API request must be JSON (Content-Type: application/json)", http.StatusUnsupportedMediaType)
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

const (
	execGuardContext    = "while launching or the terminal is enabled"
	controlGuardContext = "for a request that is not GET or HEAD"
)

// hostAllowList is the set of Host names, lowercased and unbracketed, that
// the guards accept: the loopback names and allowedHosts.
func hostAllowList(allowedHosts []string) map[string]bool {
	allowed := map[string]bool{}
	for _, name := range append(append([]string{}, loopbackHostNames...), allowedHosts...) {
		allowed[strings.ToLower(strings.Trim(name, "[]"))] = true
	}
	return allowed
}

// isControlAPIPath reports a path of the control API: /api/ or /_server/,
// directly or under a basedir's /_basedir/ID/ mount.
func isControlAPIPath(path string) bool {
	if rest, mounted := strings.CutPrefix(path, basedirRoutePrefix); mounted {
		_, remainder, _ := strings.Cut(rest, "/")
		path = "/" + remainder
	}
	return strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/_server/")
}

func isUpgrade(request *http.Request) bool {
	return request.Header.Get("Upgrade") != ""
}

// requestHostName is Host without its port, lowercased and unbracketed.
func requestHostName(hostPort string) string {
	host, _, err := net.SplitHostPort(hostPort)
	if err != nil {
		host = hostPort
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

// crossOriginRejection says why request, which is not GET or HEAD or is a
// WebSocket handshake, is refused as cross-origin, naming context; it is empty
// for a same-origin request or one authenticated by a header no browser adds.
func crossOriginRejection(request *http.Request, context string) string {
	origin := request.Header.Get("Origin")
	if origin == "" {
		if request.Header.Get("X-Rotari-Token") != "" || strings.HasPrefix(request.Header.Get("Authorization"), authBearerPrefix) {
			return ""
		}
		return "a request without Origin must authenticate with X-Rotari-Token or Authorization: Bearer " + context
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Host, request.Host) {
		return "cross-origin request from " + origin + " rejected " + context
	}
	return ""
}
