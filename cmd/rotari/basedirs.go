package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
)

func showBaseDirs(masterDir string) int {
	servers, err := listServers(masterDir)
	if err != nil {
		printErrorf("failed to list servers: %v", err)
		return 1
	}
	baseDirs, err := listKnownBaseDirs(masterDir, servers)
	if err != nil {
		printErrorf("failed to list known state directories: %v", err)
		return 1
	}
	fmt.Printf("%s\n%s %s\n", cyan("=== BASE DIRECTORIES ==="), cyan("Master directory:"), masterDir)
	if len(baseDirs) == 0 {
		fmt.Println("No known state directories.")
		return 0
	}
	fmt.Printf("\n%s\n", cyan(fmt.Sprintf("Known state directories: %d", len(baseDirs))))
	fmt.Println(cyan(fmt.Sprintf("%-8s %-24s %s", "PID", "SOURCE", "BASE DIRECTORY")))
	for _, baseDir := range baseDirs {
		pid := "-"
		if baseDir.PID != 0 {
			pid = strconv.Itoa(baseDir.PID)
		}
		fmt.Printf("%-8s %-24s %s\n", pid, strings.Join(baseDir.Sources, ", "), baseDir.BaseDir)
	}
	return 0
}

// createBaseDir creates an empty basedir at path, relative to the working
// directory, and registers it under masterDir, through the one rule that
// rotari init and the Web UI also use.
func createBaseDir(masterDir, path string) int {
	if path == "" {
		printError("basedirs create: PATH must not be empty")
		return 1
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		printErrorf("basedirs create: %v", err)
		return 1
	}
	created, err := basedirregistry.Open(masterDir).Create(absolute)
	if err != nil {
		printErrorf("basedirs create: %v", err)
		return 1
	}
	fmt.Println(created.Message())
	return 0
}
