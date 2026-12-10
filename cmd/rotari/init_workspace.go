package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if len(fs.Args()) > 2 {
		printError("usage: " + cliUsage("init"))
		return 1
	}
	base := ".rotari-state"
	if len(fs.Args()) > 0 {
		base = fs.Args()[0]
	}
	if base == "" || filepath.IsAbs(base) {
		printError("init basedir must be a non-empty relative path")
		return 1
	}
	var name string
	if len(fs.Args()) == 2 {
		name = fs.Args()[1]
		if !state.IsValidPathElement(name) {
			printErrorf("invalid project name %q", name)
			return 1
		}
		if err := model.ValidateReservedName("project", name); err != nil {
			printError(err.Error())
			return 1
		}
	} else {
		var err error
		if name, err = directoryProjectName(); err != nil {
			printErrorf("%v; name the project: rotari init %s PROJECT", err, base)
			return 1
		}
	}
	data, err := configTemplateWithDefaults("toml", map[string]any{"basedir": base, "project-name": name}, "workspace")
	if err != nil {
		printError(err.Error())
		return 1
	}
	if _, err := os.Lstat(config.WorkspaceFile); err == nil {
		printErrorf("%s already exists; init does not overwrite workspace settings. To change the defaults, edit it directly", config.WorkspaceFile)
		return 1
	} else if !errors.Is(err, os.ErrNotExist) {
		printErrorf("failed to check %s: %v", config.WorkspaceFile, err)
		return 1
	}
	// The basedir comes first, so that one that cannot be created leaves
	// no workspace file naming it. Its project is made by the first add.
	absoluteBase, err := filepath.Abs(base)
	if err != nil {
		printError(err.Error())
		return 1
	}
	registry, err := basedirregistry.Default()
	if err != nil {
		printErrorf("failed to resolve the basedir registry: %v", err)
		return 1
	}
	created, err := registry.Create(absoluteBase)
	if err != nil {
		printErrorf("init: %v; %s was not written", err, config.WorkspaceFile)
		return 1
	}
	// Link an already complete temporary file without replacing an existing
	// workspace file, including symlinks.
	tmp, err := os.CreateTemp(".", ".rotari-init-*")
	if err != nil {
		printError(err.Error())
		return 1
	}
	defer os.Remove(tmp.Name())
	if err = tmp.Chmod(state.FileMode()); err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Link(tmp.Name(), config.WorkspaceFile)
	}
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			printErrorf("%s already exists; init does not overwrite workspace settings. To change the defaults, edit it directly", config.WorkspaceFile)
		} else {
			printErrorf("failed to create %s: %v", config.WorkspaceFile, err)
		}
		if created.Made || created.Registered {
			printErrorf("the basedir stays: %s", created.Message())
		}
		return 1
	}
	fmt.Printf("Created %s: basedir %q, project %q\n", config.WorkspaceFile, base, name)
	fmt.Println(created.Message() + "; the project is created by the first add.")
	fmt.Println("Commands run from this directory use them without --basedir or --project-name.")
	return 0
}

// directoryProjectName names the project of a workspace that init is not
// given one for: the current directory's name, as an agent or a person
// would call the repository.
func directoryProjectName() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	name := filepath.Base(cwd)
	if !state.IsValidPathElement(name) {
		return "", fmt.Errorf("the current directory's name %q cannot name a project", name)
	}
	if err := model.ValidateReservedName("project", name); err != nil {
		return "", fmt.Errorf("the current directory's name cannot name a project: %w", err)
	}
	return name, nil
}
