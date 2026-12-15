package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rotari-dev/rotari/internal/mcptransport"
)

// mcpCallRequest is one --call or --list-tools request to a listener.
type mcpCallRequest struct {
	MasterDir string
	Endpoint  string
	Tool      string
	Arguments string
	ListTools bool
	JSON      bool
}

// runMCPCall connects to a listener as --connect does, makes one request
// and prints its result, so shells and scripts need no MCP client.
func runMCPCall(ctx context.Context, request mcpCallRequest, stdin io.Reader, stdout, stderr io.Writer) int {
	errorf := func(format string, args ...any) int {
		printErrorf(format, args...)
		return 1
	}
	var arguments map[string]any
	if !request.ListTools {
		var err error
		arguments, err = mcpCallArguments(request.Arguments, stdin)
		if err != nil {
			return errorf("%v", err)
		}
	}
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "rotari mcp --call", Version: versionString()}, nil)
	session, err := mcptransport.Dial(ctx, request.MasterDir, request.Endpoint, client, stderr)
	if err != nil {
		return errorf("MCP connection failed: %v", err)
	}
	defer session.Close()
	var tools []*mcpsdk.Tool
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return errorf("list MCP tools: %v", err)
		}
		tools = append(tools, tool)
	}
	if request.ListTools {
		return printMCPTools(tools, request.JSON, stdout, stderr)
	}
	index := slices.IndexFunc(tools, func(tool *mcpsdk.Tool) bool { return tool.Name == request.Tool })
	if index < 0 {
		names := make([]string, 0, len(tools))
		for _, tool := range tools {
			names = append(names, tool.Name)
		}
		return errorf("the MCP listener has no tool %q; it offers: %s", request.Tool, strings.Join(names, ", "))
	}
	if _, ok := arguments["cwd"]; !ok && slices.Contains(mcpToolArgumentNames(tools[index]), "cwd") {
		cwd, err := os.Getwd()
		if err != nil {
			return errorf("resolve the current directory for cwd: %v", err)
		}
		arguments["cwd"] = cwd
	}
	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: request.Tool, Arguments: arguments})
	if err != nil {
		var refused *jsonrpc.Error
		if errors.As(err, &refused) {
			return errorf("MCP tool %s refused the call: %v", request.Tool, err)
		}
		if relayErr := session.RelayError(); relayErr != nil {
			err = relayErr
		}
		errorf("the connection ended before %s returned, so its outcome is unknown; check status or show before repeating it: %v", request.Tool, err)
		return 4
	}
	return printMCPCallResult(result, request.JSON, stdout, stderr)
}

func mcpCallArguments(value string, stdin io.Reader) (map[string]any, error) {
	if value == "-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read --arguments from stdin: %w", err)
		}
		value = string(data)
	}
	if strings.TrimSpace(value) == "" {
		return map[string]any{}, nil
	}
	var arguments map[string]any
	if err := json.Unmarshal([]byte(value), &arguments); err != nil || arguments == nil {
		return nil, fmt.Errorf("--arguments must be a JSON object, such as '{\"project\": \"demo\"}'")
	}
	return arguments, nil
}

// mcpToolArgumentNames lists a tool's required arguments in schema order,
// then its optional ones sorted by name.
func mcpToolArgumentNames(tool *mcpsdk.Tool) []string {
	schema, _ := tool.InputSchema.(map[string]any)
	properties, _ := schema["properties"].(map[string]any)
	var names []string
	required := map[string]bool{}
	if list, ok := schema["required"].([]any); ok {
		for _, entry := range list {
			if name, ok := entry.(string); ok && properties[name] != nil {
				names = append(names, name)
				required[name] = true
			}
		}
	}
	var optional []string
	for name := range properties {
		if !required[name] {
			optional = append(optional, name)
		}
	}
	slices.Sort(optional)
	return append(names, optional...)
}

func printMCPTools(tools []*mcpsdk.Tool, asJSON bool, stdout, stderr io.Writer) int {
	if asJSON {
		return writeMCPJSON(tools, stdout, stderr)
	}
	for _, tool := range tools {
		fmt.Fprintf(stdout, "%s: %s\n", tool.Name, tool.Description)
		schema, _ := tool.InputSchema.(map[string]any)
		required := map[string]bool{}
		if list, ok := schema["required"].([]any); ok {
			for _, entry := range list {
				if name, ok := entry.(string); ok {
					required[name] = true
				}
			}
		}
		var described []string
		for _, name := range mcpToolArgumentNames(tool) {
			switch {
			case name == "cwd":
				name += " (default: the current directory)"
			case required[name]:
				name += " (required)"
			}
			described = append(described, name)
		}
		if len(described) > 0 {
			fmt.Fprintf(stdout, "  arguments: %s\n", strings.Join(described, ", "))
		}
	}
	return 0
}

// printMCPCallResult prints a tool's text, on stderr when the tool failed, or
// its structured content with asJSON, and returns the tool's exit_code.
func printMCPCallResult(result *mcpsdk.CallToolResult, asJSON bool, stdout, stderr io.Writer) int {
	exitCode := 0
	structured, _ := result.StructuredContent.(map[string]any)
	if result.IsError {
		exitCode = 1
		if code, ok := structured["exit_code"].(float64); ok && code > 0 && code < 256 && code == float64(int(code)) {
			exitCode = int(code)
		}
	}
	if asJSON {
		value := result.StructuredContent
		if value == nil {
			value = result
		}
		if code := writeMCPJSON(value, stdout, stderr); code != 0 {
			return code
		}
		return exitCode
	}
	writer := stdout
	if result.IsError {
		writer = stderr
	}
	for _, content := range result.Content {
		text, ok := content.(*mcpsdk.TextContent)
		if !ok {
			continue
		}
		fmt.Fprint(writer, text.Text)
		if !strings.HasSuffix(text.Text, "\n") {
			fmt.Fprintln(writer)
		}
	}
	return exitCode
}

func writeMCPJSON(value any, stdout, stderr io.Writer) int {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		printErrorf("encode MCP result: %v", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s\n", encoded)
	return 0
}
