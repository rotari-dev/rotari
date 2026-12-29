package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/rotari-dev/rotari/conformance/support"
)

type terminalPortEntry struct {
	Port    int    `json:"port"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	State   string `json:"state"`
	Program string `json:"program"`
	Address string `json:"address"`
}

// portApp is a program with a page of its own, which says what it was sent.
func portApp(t *testing.T) (*httptest.Server, int) {
	t.Helper()
	mux := http.NewServeMux()
	port := 0
	mux.HandleFunc("/echo", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Add("Set-Cookie", "app=1; Path=/; Domain=localhost")
		writer.Header().Add("Set-Cookie", "rotari_port_session_1=stolen; Path=/")
		_ = json.NewEncoder(writer).Encode(map[string]string{
			"host": request.Host, "origin": request.Header.Get("Origin"), "cookie": request.Header.Get("Cookie"),
			"forwarded": request.Header.Get("X-Forwarded-Host"), "authorization": request.Header.Get("Authorization"),
			"query": request.URL.RawQuery, "method": request.Method,
		})
	})
	mux.HandleFunc("/hello", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(writer, "<!doctype html><title>the app</title><p>hello")
	})
	mux.HandleFunc("/redirect", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Location", fmt.Sprintf("http://localhost:%d/echo?from=redirect", port))
		writer.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/ws", func(writer http.ResponseWriter, request *http.Request) {
		// The library compares Origin with Host, as many programs do.
		connection, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.CloseNow()
		for {
			kind, message, err := connection.Read(request.Context())
			if err != nil || connection.Write(request.Context(), kind, append([]byte("echo "), message...)) != nil {
				return
			}
		}
	})
	app := httptest.NewServer(mux)
	t.Cleanup(app.Close)
	port = app.Listener.Addr().(*net.TCPAddr).Port
	return app, port
}

// portBrowser resolves every name under localhost to this host, as browsers do, and
// follows no redirect.
func portBrowser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{
		Jar: jar,
		Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func portRequest(t *testing.T, client *http.Client, method, address string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequest(method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

// foreignPort is a port of this host that another user listens on, or 0.
func foreignPort(t *testing.T) int {
	t.Helper()
	table, err := os.Open("/proc/net/tcp")
	if err != nil {
		return 0
	}
	defer table.Close()
	for scanner := bufio.NewScanner(table); scanner.Scan(); {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || fields[3] != "0A" || fields[7] == strconv.Itoa(os.Geteuid()) {
			continue
		}
		address, hexPort, _ := strings.Cut(fields[1], ":")
		port, err := strconv.ParseInt(hexPort, 16, 32)
		if err == nil && (address == "0100007F" || address == "00000000") {
			return int(port)
		}
	}
	return 0
}

func portsOf(t *testing.T, e *support.Env, base string) map[int]terminalPortEntry {
	t.Helper()
	got := e.HTTPDo(http.MethodGet, base+"/_terminal/ports", map[string]string{"X-Rotari-Token": launchToken}, "")
	var listed struct {
		Ports []terminalPortEntry `json:"ports"`
	}
	if err := json.Unmarshal([]byte(got.Body), &listed); got.Status != http.StatusOK || err != nil {
		t.Fatalf("ports: %d, %v: %s", got.Status, err, got.Body)
	}
	ports := map[int]terminalPortEntry{}
	for _, port := range listed.Ports {
		ports[port.Port] = port
	}
	return ports
}

// A port that a program of this user listens on opens at a name of its own through the
// Web UI's port, with a sign-in of its own, WebSocket included; the program sees itself
// addressed as localhost and nothing of rotari's sign-in. One of another user, one that
// nothing listens on, and rotari web's own are refused with the reason.
func TestTerminalRelaysAPort(t *testing.T) {
	covers(t, "WEB-101")
	e := terminalEnv(t)
	app, port := portApp(t)
	base := strings.Replace(e.StartWeb("--allow-terminal"), "127.0.0.1", "localhost", 1)
	webPort := base[strings.LastIndexByte(base, ':')+1:]
	relayed := fmt.Sprintf("http://p%d.localhost:%s", port, webPort)
	browser := portBrowser(t)
	html := map[string]string{"Accept": "text/html"}
	token := map[string]string{"X-Rotari-Token": launchToken}
	open := func(body map[string]any) support.HTTPResult {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, base+"/_terminal/ports/open", strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Rotari-Token", launchToken)
		response, err := portBrowser(t).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		answer, _ := io.ReadAll(response.Body)
		return support.HTTPResult{Status: response.StatusCode, Body: string(answer)}
	}

	// Not signed in: a page is sent to the Web UI, anything else refused, and the token
	// is no way in, so that it never travels to a program.
	if response, _ := portRequest(t, browser, http.MethodGet, relayed+"/echo", token); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a request without a session = %d", response.StatusCode)
	}
	response, _ := portRequest(t, browser, http.MethodGet, relayed+"/echo?a=1", html)
	back := response.Header.Get("Location")
	if response.StatusCode != http.StatusSeeOther || !strings.HasPrefix(back, base+"/_auth/port?") {
		t.Fatalf("a page without a session = %d to %q", response.StatusCode, back)
	}
	// Signed in, a port no one opened from the list is not opened by a link.
	if response, body := portRequest(t, browser, http.MethodGet, back, html); response.StatusCode != http.StatusOK || !strings.Contains(body, "again=1") {
		t.Errorf("coming back without a session = %d %s", response.StatusCode, body)
	}
	if response, _ := portRequest(t, browser, http.MethodGet, back+"&again=1", html); !strings.HasPrefix(response.Header.Get("Location"), "/_auth/login?next=%2F_auth%2Fport") {
		t.Errorf("coming back again goes to %q", response.Header.Get("Location"))
	}
	if response, _ := portRequest(t, browser, http.MethodGet, base+"/_auth/login?token="+launchToken, nil); response.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign in = %d", response.StatusCode)
	}
	if response, body := portRequest(t, browser, http.MethodGet, back, html); response.StatusCode != http.StatusForbidden || !strings.Contains(body, "Ports list") {
		t.Errorf("a port not in the list = %d %s", response.StatusCode, body)
	}

	// The address as it was printed opens at its path.
	var opened struct {
		URL string `json:"url"`
	}
	answer := open(map[string]any{"address": fmt.Sprintf("http://127.0.0.1:%d/echo?token=x#part", port)})
	if err := json.Unmarshal([]byte(answer.Body), &opened); answer.Status != http.StatusOK || err != nil || !strings.HasPrefix(opened.URL, relayed+"/") {
		t.Fatalf("open = %d %s", answer.Status, answer.Body)
	}
	// Through ssh -L from another port, the address is at that port.
	forwarded, err := http.NewRequest(http.MethodPost, base+"/_terminal/ports/open", strings.NewReader(fmt.Sprintf(`{"port":%d}`, port)))
	if err != nil {
		t.Fatal(err)
	}
	forwarded.Host = "localhost:9999"
	forwarded.Header.Set("Content-Type", "application/json")
	forwarded.Header.Set("X-Rotari-Token", launchToken)
	if response, err := portBrowser(t).Do(forwarded); err != nil {
		t.Fatal(err)
	} else {
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if !strings.Contains(string(body), fmt.Sprintf(`"http://p%d.localhost:9999/`, port)) {
			t.Errorf("open at another port = %d %s", response.StatusCode, body)
		}
	}
	response, _ = portRequest(t, browser, http.MethodGet, opened.URL, html)
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/echo?token=x#part" {
		t.Fatalf("entering = %d to %q", response.StatusCode, response.Header.Get("Location"))
	}
	if response, _ := portRequest(t, portBrowser(t), http.MethodGet, opened.URL, html); response.StatusCode != http.StatusForbidden {
		t.Errorf("a used link = %d", response.StatusCode)
	}
	echo := func(method string, headers map[string]string) map[string]string {
		t.Helper()
		response, body := portRequest(t, browser, method, relayed+"/echo?q=1", headers)
		var seen map[string]string
		if err := json.Unmarshal([]byte(body), &seen); response.StatusCode != http.StatusOK || err != nil {
			t.Fatalf("%s /echo = %d %s", method, response.StatusCode, body)
		}
		return seen
	}
	echo(http.MethodGet, nil)
	seen := echo(http.MethodPost, map[string]string{"Origin": relayed, "Authorization": "Bearer of-the-app"})
	want := map[string]string{
		"host": fmt.Sprintf("localhost:%d", port), "origin": fmt.Sprintf("http://localhost:%d", port), "cookie": "app=1",
		"forwarded": strings.TrimPrefix(relayed, "http://"), "authorization": "Bearer of-the-app", "query": "q=1", "method": "POST",
	}
	for name, value := range want {
		if seen[name] != value {
			t.Errorf("the program saw %s %q, want %q", name, seen[name], value)
		}
	}
	if response, _ := portRequest(t, browser, http.MethodPost, relayed+"/echo", map[string]string{"Origin": base}); response.StatusCode != http.StatusForbidden {
		t.Errorf("a request from another origin = %d", response.StatusCode)
	}
	if response, _ := portRequest(t, browser, http.MethodGet, relayed+"/redirect", nil); response.Header.Get("Location") != relayed+"/echo?from=redirect" {
		t.Errorf("a redirect to itself goes to %q", response.Header.Get("Location"))
	}

	// The relayed page's origin cannot use the rotari API.
	for _, headers := range []map[string]string{
		{"Origin": relayed, "Content-Type": "application/json"},
		{"Origin": relayed, "Content-Type": "application/json", "X-Rotari-Token": launchToken},
	} {
		if response, _ := portRequest(t, browser, http.MethodPost, base+"/_terminal/ports/open", headers); response.StatusCode != http.StatusForbidden {
			t.Errorf("a relayed page's API call = %d", response.StatusCode)
		}
	}
	if response, _ := portRequest(t, browser, http.MethodGet, relayed+"/api/server", nil); response.StatusCode != http.StatusNotFound {
		t.Errorf("rotari's API at the relayed name = %d", response.StatusCode)
	}

	// WebSocket, ended by removing the port.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	socketURL := strings.Replace(relayed, "http:", "ws:", 1) + "/ws"
	socket, _, err := websocket.Dial(ctx, socketURL, &websocket.DialOptions{HTTPClient: browser, HTTPHeader: http.Header{"Origin": {relayed}}})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.CloseNow()
	if err := socket.Write(ctx, websocket.MessageText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if _, message, err := socket.Read(ctx); err != nil || string(message) != "echo hello" {
		t.Fatalf("the WebSocket answered %q, %v", message, err)
	}
	if _, _, err := websocket.Dial(ctx, socketURL, &websocket.DialOptions{HTTPClient: portBrowser(t)}); err == nil {
		t.Error("a WebSocket opened without a session")
	}
	if got := e.HTTPDo(http.MethodPost, strings.Replace(base, "localhost", "127.0.0.1", 1)+"/_terminal/ports/remove", map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "application/json"}, fmt.Sprintf(`{"port":%d}`, port)); got.Status != http.StatusNoContent {
		t.Fatalf("remove = %d %s", got.Status, got.Body)
	}
	if _, _, err := socket.Read(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("the WebSocket outlived its port's removal: %v", err)
	}
	if response, _ := portRequest(t, browser, http.MethodGet, relayed+"/echo", nil); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a removed port = %d", response.StatusCode)
	}

	// What is not this user's program is not opened, and says why.
	app.Close()
	refused := map[string]int{"Nothing is running": port, "rotari web itself": 0}
	refused["rotari web itself"], _ = strconv.Atoi(webPort)
	if foreign := foreignPort(t); foreign != 0 {
		refused["another user"] = foreign
	}
	for reason, port := range refused {
		if got := open(map[string]any{"port": port}); got.Status != http.StatusConflict || !strings.Contains(got.Body, reason) {
			t.Errorf("opening port %d = %d %s, want %q", port, got.Status, got.Body, reason)
		}
	}
	for _, body := range []map[string]any{{}, {"port": 70000}, {"address": "http://example.test:80/"}, {"address": "https://localhost:8000/"}} {
		if got := open(body); got.Status != http.StatusBadRequest {
			t.Errorf("opening %v = %d %s", body, got.Status, got.Body)
		}
	}
}

// The list keeps a port opened once until it is removed, after rotari web restarts too,
// and says for each whether its program runs now. One that kept running opens again at
// the same address, once signed in.
func TestTerminalPortsAreListedAcrossRestarts(t *testing.T) {
	covers(t, "WEB-101")
	e := terminalEnv(t)
	_, running := portApp(t)
	stopping, stopped := portApp(t)
	base := e.StartWeb("--allow-terminal")
	headers := map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "application/json"}
	if ports := portsOf(t, e, base); len(ports) != 0 {
		t.Fatalf("ports before any was opened: %+v", ports)
	}
	find, _ := json.Marshal(map[string]any{"addresses": []string{
		fmt.Sprintf("http://localhost:%d/lab?token=x", running), fmt.Sprintf("http://0.0.0.0:%d", stopped),
		"http://example.test:" + strconv.Itoa(running), "http://localhost:1/", "https://localhost:" + strconv.Itoa(running),
	}})
	got := e.HTTPDo(http.MethodPost, base+"/_terminal/ports/find", headers, string(find))
	var found struct {
		Ports []terminalPortEntry `json:"ports"`
	}
	if err := json.Unmarshal([]byte(got.Body), &found); err != nil || len(found.Ports) != 2 || found.Ports[0].Port != running || found.Ports[1].Port != stopped {
		t.Fatalf("find = %d %s", got.Status, got.Body)
	}
	if ports := portsOf(t, e, base); len(ports) != 0 {
		t.Errorf("finding kept %+v", ports)
	}
	for _, port := range []int{running, stopped} {
		if got := e.HTTPDo(http.MethodPost, base+"/_terminal/ports/open", headers, fmt.Sprintf(`{"port":%d}`, port)); got.Status != http.StatusOK {
			t.Fatalf("open = %d %s", got.Status, got.Body)
		}
	}
	stopping.Close()

	again := e.StartWeb("--allow-terminal")
	ports := portsOf(t, e, again)
	if len(ports) != 2 || ports[running].State != "running" || ports[stopped].State != "stopped" || ports[running].Program == "" || ports[stopped].Program == "" {
		t.Errorf("after a restart: %+v", ports)
	}
	browser := portBrowser(t)
	local := strings.Replace(again, "127.0.0.1", "localhost", 1)
	html := map[string]string{"Accept": "text/html"}
	portRequest(t, browser, http.MethodGet, local+"/_auth/login?token="+launchToken, nil)
	visit := func(port int) (*http.Response, string) {
		t.Helper()
		address, err := url.Parse(strings.Replace(local, "localhost", fmt.Sprintf("p%d.localhost", port), 1) + "/echo?q=2")
		if err != nil {
			t.Fatal(err)
		}
		for range 5 {
			response, body := portRequest(t, browser, http.MethodGet, address.String(), html)
			next, err := response.Location()
			if err != nil {
				return response, body
			}
			address = next
		}
		t.Fatalf("still redirected at %s", address)
		return nil, ""
	}
	if response, body := visit(running); response.StatusCode != http.StatusOK || !strings.Contains(body, `"query":"q=2"`) {
		t.Errorf("the port that kept running = %d %s", response.StatusCode, body)
	}
	if response, body := visit(stopped); response.StatusCode != http.StatusBadGateway || !strings.Contains(body, "Nothing is running on port") {
		t.Errorf("the stopped port = %d %s", response.StatusCode, body)
	}
	if got := e.HTTPDo(http.MethodPost, again+"/_terminal/ports/remove", headers, fmt.Sprintf(`{"port":%d}`, stopped)); got.Status != http.StatusNoContent {
		t.Fatalf("remove = %d %s", got.Status, got.Body)
	}
	if ports := portsOf(t, e, again); len(ports) != 1 || ports[running].Port == 0 {
		t.Errorf("after a removal: %+v", ports)
	}

	// Signing out ends the relayed pages' sessions too.
	if response, _ := portRequest(t, browser, http.MethodPost, local+"/_auth/logout", map[string]string{"Origin": local}); response.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign out = %d", response.StatusCode)
	}
	if response, _ := portRequest(t, browser, http.MethodGet, strings.Replace(local, "localhost", fmt.Sprintf("p%d.localhost", running), 1)+"/echo", nil); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a relayed page after signing out = %d", response.StatusCode)
	}

	// Only with the terminal.
	off := e.StartWeb("--allow-terminal=false")
	if got := e.HTTPDo(http.MethodGet, off+"/_terminal/ports", headers, ""); got.Status != http.StatusNotFound {
		t.Errorf("ports without the terminal = %d", got.Status)
	}
}

// Ports are added by hand, running or not, and given a name and the path to open there,
// which last over restarts and over opening the port. A refusal changes nothing.
func TestTerminalPortsAreAddedAndEdited(t *testing.T) {
	covers(t, "WEB-102")
	e := terminalEnv(t)
	_, running := portApp(t)
	stopping, stopped := portApp(t)
	stopping.Close()
	base := e.StartWeb("--allow-terminal")
	own, err := strconv.Atoi(base[strings.LastIndexByte(base, ':')+1:])
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "application/json"}
	post := func(action string, body map[string]any) support.HTTPResult {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return e.HTTPDo(http.MethodPost, base+"/_terminal/ports/"+action, headers, string(data))
	}
	accepted := func(action string, body map[string]any) {
		t.Helper()
		if got := post(action, body); got.Status != http.StatusNoContent {
			t.Fatalf("%s %v = %d %s", action, body, got.Status, got.Body)
		}
	}
	accepted("add", map[string]any{"port": stopped, "name": " later ", "path": "/"})
	accepted("add", map[string]any{"port": running, "name": "app"})
	accepted("edit", map[string]any{"port": running, "name": "the app", "path": "/echo?token=x#part"})

	opened := func(body map[string]any) string {
		t.Helper()
		got := post("open", body)
		var answer struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal([]byte(got.Body), &answer); got.Status != http.StatusOK || err != nil {
			t.Fatalf("open %v = %d %s", body, got.Status, got.Body)
		}
		response, _ := portRequest(t, portBrowser(t), http.MethodGet, answer.URL, nil)
		return response.Header.Get("Location")
	}
	if got := opened(map[string]any{"port": running}); got != "/echo?token=x#part" {
		t.Errorf("a port with a path opens at %q", got)
	}
	if got := opened(map[string]any{"address": fmt.Sprintf("http://localhost:%d/printed", running)}); got != "/printed" {
		t.Errorf("a printed address opens at %q", got)
	}

	for _, refused := range []struct {
		action string
		body   map[string]any
		status int
		reason string
	}{
		{"add", map[string]any{"port": running, "name": "again"}, http.StatusConflict, "already in the list"},
		{"add", map[string]any{"port": own}, http.StatusConflict, "rotari web itself"},
		{"add", map[string]any{"port": 0}, http.StatusBadRequest, "from 1 to 65535"},
		{"add", map[string]any{"port": 65536}, http.StatusBadRequest, "from 1 to 65535"},
		{"edit", map[string]any{"port": 1, "name": "x"}, http.StatusNotFound, "not in the list"},
		{"edit", map[string]any{"port": running, "name": "a\nb"}, http.StatusBadRequest, "control characters"},
		{"edit", map[string]any{"port": running, "name": strings.Repeat("あ", 101)}, http.StatusBadRequest, "100 characters"},
		{"edit", map[string]any{"port": running, "path": "lab"}, http.StatusBadRequest, "path must be"},
		{"edit", map[string]any{"port": running, "path": "//example.test/"}, http.StatusBadRequest, "path must be"},
		{"edit", map[string]any{"port": running, "path": "http://example.test/"}, http.StatusBadRequest, "path must be"},
		{"edit", map[string]any{"port": running, "state": "running"}, http.StatusBadRequest, "unknown field"},
	} {
		if got := post(refused.action, refused.body); got.Status != refused.status || !strings.Contains(got.Body, refused.reason) {
			t.Errorf("%s %v = %d %s, want %d with %q", refused.action, refused.body, got.Status, got.Body, refused.status, refused.reason)
		}
	}

	ports := portsOf(t, e, e.StartWeb("--allow-terminal"))
	if got := ports[running]; len(ports) != 2 || got.Name != "the app" || got.Path != "/echo?token=x#part" || got.State != "running" {
		t.Errorf("the edited port after a restart: %+v", ports)
	}
	if got := ports[stopped]; got.Name != "later" || got.Path != "" || got.State != "stopped" || got.Program != "" {
		t.Errorf("the port that never ran: %+v", got)
	}
}
