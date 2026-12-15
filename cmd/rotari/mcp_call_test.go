package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serveOneMCPCall accepts one connection on socket and answers it as a
// listener would until tools/call, which answer handles: it returns the
// response's result or error, or nothing to drop the connection.
func serveOneMCPCall(t *testing.T, socket string, answer func() map[string]any) {
	t.Helper()
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		encoder := json.NewEncoder(conn)
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var message struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params struct {
					ProtocolVersion string `json:"protocolVersion"`
				} `json:"params"`
			}
			if json.Unmarshal(scanner.Bytes(), &message) != nil || message.ID == nil {
				continue
			}
			response := map[string]any{"jsonrpc": "2.0", "id": message.ID}
			switch message.Method {
			case "initialize":
				response["result"] = map[string]any{
					"protocolVersion": message.Params.ProtocolVersion,
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "fake listener", "version": "1"},
				}
			case "tools/list":
				response["result"] = map[string]any{"tools": []any{map[string]any{
					"name": "run", "description": "start a run",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"project": map[string]any{"type": "string"}}},
				}}}
			case "tools/call":
				reply := answer()
				if reply == nil {
					return
				}
				for key, value := range reply {
					response[key] = value
				}
			}
			if encoder.Encode(response) != nil {
				return
			}
		}
	}()
}

// TestRunMCPCallExitsWithTheToolsOutcome checks that --call exits with the
// tool's exit_code, 1 when the listener refuses the call, and 4 when the
// connection ends before the result, whose outcome is then unknown.
func TestRunMCPCallExitsWithTheToolsOutcome(t *testing.T) {
	for _, test := range []struct {
		name       string
		answer     map[string]any
		wantCode   int
		wantStderr string
	}{
		{"tool failed", map[string]any{"result": map[string]any{
			"isError": true, "content": []any{map[string]any{"type": "text", "text": "submission failed"}},
			"structuredContent": map[string]any{"exit_code": 3},
		}}, 3, "submission failed\n"},
		{"call refused", map[string]any{"error": map[string]any{"code": -32602, "message": "invalid params"}}, 1, ""},
		{"connection lost", nil, 4, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory, err := os.MkdirTemp("", "rc")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(directory) })
			socket := filepath.Join(directory, "l.sock")
			serveOneMCPCall(t, socket, func() map[string]any { return test.answer })
			var stdout, stderr bytes.Buffer
			code := runMCPCall(context.Background(), mcpCallRequest{Endpoint: "unix:" + socket, Tool: "run", Arguments: `{"project": "demo"}`},
				strings.NewReader(""), &stdout, &stderr)
			if code != test.wantCode || stdout.Len() != 0 || stderr.String() != test.wantStderr {
				t.Fatalf("exit %d stdout=%q stderr=%q; want exit %d with stderr %q", code, stdout.String(), stderr.String(), test.wantCode, test.wantStderr)
			}
		})
	}
}
