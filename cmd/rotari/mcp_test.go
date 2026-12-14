package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/rotari-dev/rotari/internal/model"
)

func TestMCPStdioError(t *testing.T) {
	closing := &jsonrpc.Error{Code: -32004, Message: "server is closing"}
	for _, test := range []struct {
		name  string
		err   error
		clean bool
	}{
		{name: "normal shutdown", clean: true},
		{name: "SDK write after EOF", err: fmt.Errorf("%w: %v", closing, io.EOF), clean: true},
		{name: "unexpected EOF", err: fmt.Errorf("%w: %v", closing, io.ErrUnexpectedEOF)},
		{name: "broken output", err: fmt.Errorf("%w: broken pipe", closing)},
		{name: "closing without EOF", err: closing},
		{name: "cancelled", err: context.Canceled},
		{name: "parse error", err: &jsonrpc.Error{Code: jsonrpc.CodeParseError, Message: "server is closing: EOF"}},
		{name: "untyped lookalike", err: errors.New("server is closing: EOF")},
		{name: "joined failure", err: errors.Join(fmt.Errorf("%w: %v", closing, io.EOF), errors.New("broken pipe"))},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := mcpStdioError(test.err)
			if test.clean {
				if got != nil {
					t.Fatalf("mcpStdioError(%v) = %v, want nil", test.err, got)
				}
			} else if got != test.err {
				t.Fatalf("mcpStdioError(%v) = %v, want original error", test.err, got)
			}
		})
	}
}

func TestMCPCLIEnvironmentRemovesClientSideOverrides(t *testing.T) {
	got := mcpCLIEnvironment("/state/master", []string{
		"PATH=/bin", "ROTARI_BASEDIR=/job/state", "ROTARI_PROJECT_NAME=job",
		"ROTARI_ACTOR=client", "HOME=/home/user",
	})
	values := make(map[string]string)
	for _, entry := range got {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatalf("environment entry %q has no equals sign", entry)
		}
		values[name] = value
	}
	if values["PATH"] != "/bin" || values["HOME"] != "/home/user" {
		t.Fatalf("non-rotari environment was not preserved: %#v", values)
	}
	if values[envBaseDir] != "" || values[envProjectName] != "" || values[envActor] != "" {
		t.Fatalf("client ROTARI overrides were retained: %#v", values)
	}
	if values[envMasterDir] != "/state/master" || values[envInternalStartedBy] != model.StartedByMCP {
		t.Fatalf("server environment = %#v", values)
	}
}

func TestLimitedCLIWriterDrainsAndCountsTruncatedOutput(t *testing.T) {
	writer := &limitedCLIWriter{}
	data := strings.Repeat("x", maxCLIOutputBytes) + "tail\n"
	if n, err := writer.Write([]byte(data)); err != nil || n != len(data) {
		t.Fatalf("Write() = %d, %v; want %d, nil", n, err, len(data))
	}
	output, totalBytes, lines, truncated := writer.result()
	if len(output) != maxCLIOutputBytes || totalBytes != int64(len(data)) || lines != 1 || !truncated {
		t.Fatalf("result() = bytes %d, total %d, lines %d, truncated %t", len(output), totalBytes, lines, truncated)
	}
}
