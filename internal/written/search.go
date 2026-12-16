package written

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/pathglob"
	"github.com/rotari-dev/rotari/internal/state"
)

// Where a search starts: SearchFromWorkingDirectory and SearchFromJobDir
// name a directory relative to the job's working directory or to the
// attempt's directory ($ROTARI_JOB_DIR), SearchFromRoot an absolute one.
const (
	SearchFromRoot             = "root"
	SearchFromWorkingDirectory = "work"
	SearchFromJobDir           = "job"
)

// searchFields is the number of lines one search takes in OutputSearches.
const searchFields = 7

// searchOpenDepth is the -maxdepth of a search whose pattern has "**".
const searchOpenDepth = 4096

// outputSearch is one find(1) call the job's wrapper makes for an expanded
// pattern alternative: regular files newer than the attempt's marker, in
// start (relative to base), between minDepth and maxDepth below it, whose
// path from start matches pathFilter and whose name matches nameFilter.
type outputSearch struct {
	index                  int
	base, start            string
	minDepth, maxDepth     int
	pathFilter, nameFilter string
}

var jobDirReference = regexp.MustCompile(`^\$(\{` + JobDirVariable + `\}|` + JobDirVariable + `)(/|$)`)

// OutputSearches encodes, for the job's wrapper, the searches that find the
// files declared's patterns can match: for each pattern, in Patterns()
// order, and each of its {a,b} alternatives, seven lines (pattern index,
// base, start directory, minimum and maximum depth, -path and -name
// filters). declared is expanded with an empty job directory, so a pattern
// under $ROTARI_JOB_DIR keeps the reference and is searched from the
// attempt's directory, which the wrapper knows. A pattern that names
// $ROTARI_JOB_DIR anywhere but at its start cannot be searched and is an
// error.
func OutputSearches(declared Declared) (string, error) {
	var lines []string
	for index, pattern := range declared.Patterns() {
		searches, err := patternSearches(index, pattern)
		if err != nil {
			return "", err
		}
		for _, search := range searches {
			lines = append(lines, strconv.Itoa(search.index), search.base, search.start,
				strconv.Itoa(search.minDepth), strconv.Itoa(search.maxDepth), search.pathFilter, search.nameFilter)
		}
	}
	return strings.Join(lines, "\n"), nil
}

// patternSearches returns the searches of one expanded pattern.
func patternSearches(index int, pattern string) ([]outputSearch, error) {
	base := SearchFromWorkingDirectory
	rest := pattern
	if match := jobDirReference.FindString(pattern); match != "" {
		base, rest = SearchFromJobDir, strings.TrimPrefix(pattern[len(match):], "/")
		if rest == "" {
			return nil, fmt.Errorf("output pattern %q names $%s, a directory, not a file", pattern, JobDirVariable)
		}
	} else if strings.HasPrefix(pattern, "/") {
		base, rest = SearchFromRoot, strings.TrimLeft(pattern, "/")
	}
	if declarationVariable.MatchString(rest) {
		return nil, fmt.Errorf("output pattern %q names $%s other than at its start", pattern, JobDirVariable)
	}
	alternatives, err := pathglob.Expand(rest)
	if err != nil {
		return nil, fmt.Errorf("invalid written pattern %q: %w", pattern, err)
	}
	searches := make([]outputSearch, 0, len(alternatives))
	for _, alternative := range alternatives {
		segments := strings.Split(alternative, "/")
		literal := len(segments) - 1
		for position, segment := range segments[:literal] {
			if pathglob.HasMeta(segment) {
				literal = position
				break
			}
		}
		start := make([]string, literal)
		for position, segment := range segments[:literal] {
			start[position] = pathglob.Unescape(segment)
		}
		search := outputSearch{index: index, base: base, start: path.Join(start...), nameFilter: "*"}
		if search.start == "" {
			search.start = "."
		}
		matched := segments[literal:]
		if open := slices.Index(matched, "**"); open >= 0 {
			for _, segment := range matched {
				if segment != "**" {
					search.minDepth++
				}
			}
			search.maxDepth = searchOpenDepth
			search.pathFilter = "*"
			if open > 0 {
				search.pathFilter = "./" + strings.Join(matched[:open], "/") + "/*"
			}
			if last := matched[len(matched)-1]; last != "**" {
				search.nameFilter = last
			}
		} else {
			search.minDepth, search.maxDepth = len(matched), len(matched)
			search.pathFilter = "./" + strings.Join(matched, "/")
		}
		if search.minDepth < 1 {
			search.minDepth = 1
		}
		search.pathFilter = posixBrackets(search.pathFilter)
		search.nameFilter = posixBrackets(search.nameFilter)
		searches = append(searches, search)
	}
	return searches, nil
}

// posixBrackets writes path.Match's negated bracket "[^" as "[!", the form
// POSIX find(1) reads.
func posixBrackets(pattern string) string {
	var builder strings.Builder
	for index := 0; index < len(pattern); index++ {
		c := pattern[index]
		builder.WriteByte(c)
		switch {
		case c == '\\' && index+1 < len(pattern):
			index++
			builder.WriteByte(pattern[index])
		case c == '[' && index+1 < len(pattern) && pattern[index+1] == '^':
			builder.WriteByte('!')
			index++
		}
	}
	return builder.String()
}

// readSearchListing reads the files the job's wrapper found for its output
// searches at path: the paths, and the indexes of the patterns one of whose
// searches found more than state.WrittenLimit files and was cut there. ok
// is false when there is no listing.
func readSearchListing(listing string) (paths []string, cut map[int]bool, ok bool, err error) {
	if err := state.ValidateStatePath(listing); err != nil {
		return nil, nil, false, err
	}
	file, err := os.Open(listing)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	cut = make(map[int]bool)
	current, count := -1, 0
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
		case strings.HasPrefix(line, ">"):
			index, parseErr := strconv.Atoi(line[1:])
			if parseErr != nil {
				return nil, nil, false, fmt.Errorf("%s: bad search header %q", listing, line)
			}
			current, count = index, 0
		case current < 0:
			return nil, nil, false, fmt.Errorf("%s: a path before the first search header", listing)
		default:
			count++
			if count > state.WrittenLimit {
				cut[current] = true
				continue
			}
			paths = append(paths, filepath.Clean(line))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, false, err
	}
	return paths, cut, true, nil
}
