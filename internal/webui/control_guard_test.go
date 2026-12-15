package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A cross-site form or simple request cannot change state, whatever the
// flags: every request other than GET or HEAD needs an allowed Host and a
// same-origin Origin (or, without one, a token header), and a control API
// request needs a JSON body.
func TestControlGuardRefusesCrossSiteRequests(t *testing.T) {
	reached := false
	handler := WithControlGuard(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		reached = true
		writer.WriteHeader(http.StatusNoContent)
	}), []string{"gpu01.example"})
	const jsonType = "application/json"
	for _, test := range []struct {
		name, method, target, host, origin, contentType, token string
		want                                                   int
	}{
		{"same-origin JSON", http.MethodPost, "/api/change", "127.0.0.1:8787", "http://127.0.0.1:8787", jsonType, "", http.StatusNoContent},
		{"JSON with charset", http.MethodPost, "/api/save-notification-config", "localhost:8787", "http://localhost:8787", "application/json; charset=utf-8", "", http.StatusNoContent},
		{"text/plain form post", http.MethodPost, "/api/save-notification-config", "127.0.0.1:8787", "http://127.0.0.1:8787", "text/plain", "", http.StatusUnsupportedMediaType},
		{"urlencoded form post", http.MethodPost, "/api/change", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/x-www-form-urlencoded", "", http.StatusUnsupportedMediaType},
		{"no content type", http.MethodPost, "/api/generate-launcher-config", "127.0.0.1:8787", "http://127.0.0.1:8787", "", "", http.StatusUnsupportedMediaType},
		{"basedir mount text/plain", http.MethodPost, "/_basedir/abc/api/change", "127.0.0.1:8787", "http://127.0.0.1:8787", "text/plain", "", http.StatusUnsupportedMediaType},
		{"server shutdown text/plain", http.MethodPost, "/_server/shutdown", "127.0.0.1:8787", "http://127.0.0.1:8787", "text/plain", "", http.StatusUnsupportedMediaType},
		{"foreign origin", http.MethodPost, "/api/change", "127.0.0.1:8787", "http://attacker.example", jsonType, "", http.StatusForbidden},
		{"null origin", http.MethodPost, "/api/change", "127.0.0.1:8787", "null", jsonType, "", http.StatusForbidden},
		{"origin with another port", http.MethodPost, "/api/change", "127.0.0.1:8787", "http://127.0.0.1:9999", jsonType, "", http.StatusForbidden},
		{"missing origin, matching host", http.MethodPost, "/api/change", "127.0.0.1:8787", "", jsonType, "", http.StatusForbidden},
		{"missing origin with token header", http.MethodPost, "/api/change", "127.0.0.1:8787", "", jsonType, "secret", http.StatusNoContent},
		{"rebound host", http.MethodPost, "/api/change", "attacker.example:8787", "http://attacker.example:8787", jsonType, "", http.StatusMisdirectedRequest},
		{"allowed host", http.MethodPost, "/api/change", "GPU01.example:8787", "http://GPU01.example:8787", jsonType, "", http.StatusNoContent},
		{"delete elsewhere, foreign origin", http.MethodDelete, "/_terminal/shells/1", "127.0.0.1:8787", "http://attacker.example", "", "", http.StatusForbidden},
		{"login form post", http.MethodPost, "/_auth/login", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/x-www-form-urlencoded", "", http.StatusNoContent},
		{"GET is not checked", http.MethodGet, "/api/state", "attacker.example:8787", "http://attacker.example", "", "", http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			reached = false
			request := httptest.NewRequest(test.method, "http://"+test.host+test.target, strings.NewReader(`{}`))
			request.Host = test.host
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			if test.token != "" {
				request.Header.Set("X-Rotari-Token", test.token)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status = %d (%s), want %d", recorder.Code, strings.TrimSpace(recorder.Body.String()), test.want)
			}
			if reached != (test.want == http.StatusNoContent) {
				t.Fatalf("handler reached = %v with status %d", reached, recorder.Code)
			}
		})
	}
}

// The URL rotari web prints signs a browser in on a direct loopback
// connection and leaves the token out of where it goes next; a wrong token
// shows the form with 401.
func TestSignInURLStartsASession(t *testing.T) {
	handler := WithAuthToken(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}), "secret-token", AuthOptions{})
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787"+SignInPath("secret-token")+"&next=/runs", nil)
	request.RemoteAddr = "127.0.0.1:50000"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "/runs" {
		t.Fatalf("sign-in URL = %d to %q, want 303 to /runs", recorder.Code, recorder.Header().Get("Location"))
	}
	if recorder.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", recorder.Header().Get("Referrer-Policy"))
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != webSessionCookie {
		t.Fatalf("cookies = %v", cookies)
	}
	page := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/api/state", nil)
	page.RemoteAddr = "127.0.0.1:50000"
	page.AddCookie(cookies[0])
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, page)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("request with the session = %d", recorder.Code)
	}

	wrong := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787"+SignInPath("guess"), nil)
	wrong.RemoteAddr = "127.0.0.1:50000"
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, wrong)
	if recorder.Code != http.StatusUnauthorized || len(recorder.Result().Cookies()) != 0 || strings.Contains(recorder.Body.String(), "guess") {
		t.Fatalf("wrong token = %d, cookies %v, body %q", recorder.Code, recorder.Result().Cookies(), recorder.Body.String())
	}

	remote := httptest.NewRequest(http.MethodGet, "http://gpu01.example:8787"+SignInPath("secret-token"), nil)
	remote.RemoteAddr = "192.0.2.7:50000"
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, remote)
	if recorder.Code != http.StatusForbidden || len(recorder.Result().Cookies()) != 0 {
		t.Fatalf("plain-HTTP remote sign-in URL = %d, cookies %v", recorder.Code, recorder.Result().Cookies())
	}
}
