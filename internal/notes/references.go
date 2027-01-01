package notes

import (
	"fmt"
	"html"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

const (
	// referenceScanBytes is how much of a page is searched for references.
	referenceScanBytes = 2 << 20
	// maxReferenceWarnings is how many references are named; the rest are
	// counted.
	maxReferenceWarnings = 10
)

var (
	htmlTag       = regexp.MustCompile(`(?is)<(a|audio|embed|iframe|img|link|script|source|video)\s([^>]*)>`)
	htmlAttribute = regexp.MustCompile(`(?is)([a-z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	// htmlText is what holds no markup of the page itself.
	htmlText = regexp.MustCompile(`(?is)<!--.*?-->|(<script\b[^>]*>).*?</script>|(<style\b[^>]*>).*?</style>`)

	markdownCode = regexp.MustCompile("(?ms)^\\s*```.*?^\\s*```|`[^`\n]*`")
	markdownLink = regexp.MustCompile(`(!?)\[[^\]]*\]\(\s*<?([^\s)>]+)>?[^)]*\)`)
)

type reference struct {
	target string
	// loads is set for what the page shows or runs, which is then loaded with
	// it, and not for a link to follow.
	loads bool
}

func isHTML(name string) bool {
	extension := strings.ToLower(path.Ext(name))
	return extension == ".html" || extension == ".htm"
}

func isMarkdown(name string) bool {
	extension := strings.ToLower(path.Ext(name))
	return extension == ".md" || extension == ".markdown"
}

func htmlReferences(text string) []reference {
	var found []reference
	for _, tag := range htmlTag.FindAllStringSubmatch(htmlText.ReplaceAllString(text, "$1$2"), -1) {
		name, attributes := strings.ToLower(tag[1]), map[string]string{}
		for _, attribute := range htmlAttribute.FindAllStringSubmatch(tag[2], -1) {
			attributes[strings.ToLower(attribute[1])] = html.UnescapeString(attribute[2] + attribute[3])
		}
		target := attributes["src"]
		switch name {
		case "a":
			target = attributes["href"]
		case "link":
			if !slices.Contains(strings.Fields(strings.ToLower(attributes["rel"])), "stylesheet") {
				continue
			}
			target = attributes["href"]
		}
		found = append(found, reference{target: target, loads: name != "a"})
	}
	return found
}

func markdownReferences(text string) []reference {
	var found []reference
	for _, link := range markdownLink.FindAllStringSubmatch(markdownCode.ReplaceAllString(text, ""), -1) {
		found = append(found, reference{target: link[2], loads: link[1] == "!"})
	}
	return found
}

// Warnings says what of the document will not show in the Web UI: files its
// pages name that are not in it, and what they would load from elsewhere,
// which a note may not. It also says when hidden files were left out. It reads
// the pages as text, so it can miss a reference, such as one a script makes.
func (source *Source) Warnings() ([]string, error) {
	has := map[string]bool{".": slices.ContainsFunc(documentEntries, func(entry string) bool { return source.has(entry) })}
	for _, file := range source.files {
		has[file.path] = true
		for dir := path.Dir(file.path); dir != "."; dir = path.Dir(dir) {
			has[dir] = true
		}
	}
	var warnings []string
	if source.leftOut > 0 {
		warnings = append(warnings, fmt.Sprintf("left out %d hidden files or directories", source.leftOut))
	}
	named, more := map[string]bool{}, 0
	for _, file := range source.files {
		var references func(string) []reference
		switch {
		case file.path == "404.html":
			// Site generators write it for a server's every address, so it names
			// files from the top of the site, and no page links to it.
			continue
		case isHTML(file.path):
			references = htmlReferences
		case isMarkdown(file.path):
			references = markdownReferences
		default:
			continue
		}
		text, err := file.read(referenceScanBytes)
		if err != nil {
			return nil, err
		}
		for _, found := range references(text) {
			problem := referenceProblem(file.path, found, has)
			if problem == "" || named[problem] {
				continue
			}
			named[problem] = true
			if len(named) > maxReferenceWarnings {
				more++
				continue
			}
			warnings = append(warnings, file.path+" "+problem)
		}
	}
	if more > 0 {
		warnings = append(warnings, fmt.Sprintf("and %d more references like these", more))
	}
	return warnings, nil
}

func (source *Source) has(name string) bool {
	return slices.ContainsFunc(source.files, func(file sourceFile) bool { return file.path == name })
}

func (file sourceFile) read(limit int64) (string, error) {
	opened, err := file.open()
	if err != nil {
		return "", err
	}
	defer opened.Close()
	data, err := io.ReadAll(io.LimitReader(opened, limit))
	return string(data), err
}

// referenceProblem says why a reference of the page at from does not work in
// a note, or nothing. has holds the document's files and directories.
func referenceProblem(from string, found reference, has map[string]bool) string {
	target, err := url.Parse(strings.TrimSpace(found.target))
	if err != nil || strings.ContainsAny(found.target, "{}$") {
		return "" // Not an address, such as a template a script fills in.
	}
	if target.Scheme != "" && target.Scheme != "http" && target.Scheme != "https" {
		return ""
	}
	if target.Host != "" {
		if found.loads {
			return "loads " + found.target + ", but a note loads nothing from the network; copy it into the document"
		}
		return ""
	}
	if target.Path == "" {
		return ""
	}
	if strings.HasPrefix(target.Path, "/") {
		return "names " + found.target + " from the top of the site, which a note is not; use a relative path"
	}
	if !has[path.Join(path.Dir(from), target.Path)] {
		return "names " + found.target + ", which is not in the note"
	}
	return ""
}
