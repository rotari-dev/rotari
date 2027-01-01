package main

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/rotari-dev/rotari/internal/config"
)

// outputPipe is os.Pipe for capturing what a command prints: the reader
// takes the output while the command still runs, and Read returns it once
// the writer is closed. A pipe read only afterwards blocks the command when
// it prints more than the pipe holds, which can be as little as a page.
func outputPipe() (*pipeOutput, *os.File, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	output := &pipeOutput{file: reader, done: make(chan struct{})}
	go func() {
		defer close(output.done)
		_, output.err = io.Copy(&output.data, reader)
	}()
	return output, writer, nil
}

type pipeOutput struct {
	file *os.File
	done chan struct{}
	data bytes.Buffer
	err  error
}

func (output *pipeOutput) Read(p []byte) (int, error) {
	<-output.done
	if output.err != nil {
		return 0, output.err
	}
	return output.data.Read(p)
}

func (output *pipeOutput) Close() error { return output.file.Close() }

// resetCLIConfig starts the test with no command and no configuration
// loaded, as a new process does, whatever an earlier test in this process
// left, and restores that afterwards.
func resetCLIConfig(t *testing.T) {
	t.Helper()
	oldConfig, oldCommand, oldPath := cliConfig, cliConfigCommand, cliConfigPath
	oldFile, oldLayers := cliFileConfig, cliConfigLayers
	oldExplicit, oldDefaults, oldIgnored := cliLocationExplicit, cliLocationDefaults, cliIgnoreImplicitLocationDefaults
	oldLocated, oldGiven, oldResolved := cliLocatedBaseDir, cliGivenBaseDir, cliResolvedBaseDir
	t.Cleanup(func() {
		cliConfig, cliConfigCommand, cliConfigPath = oldConfig, oldCommand, oldPath
		cliFileConfig, cliConfigLayers = oldFile, oldLayers
		cliLocationExplicit, cliLocationDefaults, cliIgnoreImplicitLocationDefaults = oldExplicit, oldDefaults, oldIgnored
		cliLocatedBaseDir, cliGivenBaseDir, cliResolvedBaseDir = oldLocated, oldGiven, oldResolved
	})
	cliConfig, cliConfigCommand, cliConfigPath = nil, "", ""
	cliFileConfig, cliConfigLayers = config.Loaded{}, nil
	cliLocationExplicit, cliLocationDefaults, cliIgnoreImplicitLocationDefaults = nil, nil, nil
	cliLocatedBaseDir, cliGivenBaseDir, cliResolvedBaseDir = "", givenBaseDir{}, ""
}

// A command can print more than any pipe holds before the test reads.
func TestOutputPipeTakesMoreThanAPipeHolds(t *testing.T) {
	reader, writer, err := outputPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	want := bytes.Repeat([]byte("x"), 1<<20)
	if _, err := writer.Write(want); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(reader); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("read %d bytes, %v; want %d", len(got), err, len(want))
	}
}
