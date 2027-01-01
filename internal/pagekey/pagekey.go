// Package pagekey names the pages of the Web UI, for what people and agents
// leave on them (internal/stickies, internal/notes). A page key is the page's
// route without the /_basedir/ID prefix, such as /, project/NAME, or
// project/NAME/run/RUN_ID. It is an arbitrary string, never a path.
package pagekey

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/state"
)

// MaxBytes is the longest a page key may be.
const MaxBytes = 1024

// Root is the basedir's All projects page.
const Root = "/"

// Validate reports why page cannot be a page key.
func Validate(page string) error {
	if page == "" {
		return errors.New("page is required")
	}
	if len(page) > MaxBytes || !utf8.ValidString(page) {
		return fmt.Errorf("page must be valid UTF-8 of at most %d bytes", MaxBytes)
	}
	return nil
}

// Of is the page used when none is named: the project's page, or Root
// without a project.
func Of(project string) (string, error) {
	if project == "" {
		return Root, nil
	}
	if !state.IsValidPathElement(project) {
		return "", fmt.Errorf("invalid project name %q", project)
	}
	return "project/" + project, nil
}

// OfRun is the page of a run.
func OfRun(project, runID string) string {
	return "project/" + project + "/run/" + runID
}

// Run returns the project and run whose page this is, if it is a run's.
func Run(page string) (project, runID string, ok bool) {
	parts := strings.Split(page, "/")
	if len(parts) != 4 || parts[0] != "project" || parts[2] != "run" {
		return "", "", false
	}
	return parts[1], parts[3], true
}
