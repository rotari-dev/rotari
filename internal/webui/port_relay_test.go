package webui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/rotari-dev/rotari/internal/openedports"
)

// What follows the last colon of a Host is a port only if it is a number; as
// anything else it could make the redirect to sign in name another host.
func TestPortRelaySignInRedirectStaysOnThisHost(t *testing.T) {
	handler := NewPortRelay(openedports.Store{}, false).Handler(http.NotFoundHandler())
	for host, want := range map[string]string{
		"p8000.localhost:7788":           "localhost:7788",
		"p8000.localhost":                "localhost",
		"p8000.localhost:80@example.com": "localhost",
		"p8000.localhost:@example.com":   "localhost",
	} {
		request := httptest.NewRequest(http.MethodGet, "/page", nil)
		request.Host = host
		request.RemoteAddr = "127.0.0.1:40000"
		request.Header.Set("Accept", "text/html")
		request.Header.Set("Sec-Fetch-Mode", "navigate")
		request.Header.Set("Sec-Fetch-Dest", "document")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		location := response.Header().Get("Location")
		target, err := url.Parse(location)
		if response.Code != http.StatusSeeOther || err != nil || target.Host != want || target.User != nil {
			t.Errorf("Host %q: status %d, Location %q (%v); want a redirect to %s", host, response.Code, location, err, want)
		}
	}
}
