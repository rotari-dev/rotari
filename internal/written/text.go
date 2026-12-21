package written

import (
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// shownPaths bounds the paths one line of Describe names.
const shownPaths = 3

func DescribeMissing(patterns []string) string {
	return "wrote nothing matching: " + strings.Join(patterns, ", ")
}

// DescribeOmitted says, in one line, that omitted more attempts than a
// result lists wrote files its attempt wrote.
func DescribeOmitted(omitted int) string {
	if omitted == 1 {
		return "and 1 more job's attempt wrote files this attempt wrote"
	}
	return fmt.Sprintf("and %d more jobs' attempts wrote files this attempt wrote", omitted)
}

// Describe says, in one line, what overlap means for the attempt it belongs
// to, naming the other job and how to show it.
func Describe(overlap model.WrittenOverlap) string {
	job := overlap.JobID
	if overlap.JobName != "" {
		job = overlap.JobName
	}
	other := fmt.Sprintf("job %s (project %s, run %s; rotari show -p %s -j %s)", job, overlap.Project, overlap.RunID, overlap.Project, overlap.AttemptID)
	files := fmt.Sprintf("%d file", overlap.PathCount)
	if overlap.PathCount != 1 {
		files += "s"
	}
	shown := overlap.Paths
	if len(shown) > shownPaths {
		shown = shown[:shownPaths]
	}
	list := strings.Join(shown, ", ")
	if more := overlap.PathCount - len(shown); more > 0 {
		list += fmt.Sprintf(", and %d more", more)
	}
	if overlap.Kind == model.WrittenConcurrent {
		return fmt.Sprintf("%s also written by %s while both ran: %s", files, other, list)
	}
	return fmt.Sprintf("overwrote %s written by %s: %s", files, other, list)
}
