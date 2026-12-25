package webui

import (
	"strconv"
	"strings"
)

// idIconOutlines is each kind's shape: a basedir is a rounded square, a
// project a circle, and a run a hexagon.
var idIconOutlines = map[string]string{
	"basedir": `<rect x="0.5" y="0.5" width="17" height="17" rx="3.5"`,
	"project": `<circle cx="9" cy="9" r="8.5"`,
	"run":     `<path d="M9 0.5 16.4 4.75V13.25L9 17.5 1.6 13.25V4.75z"`,
}

// idIconHTML is the identicon the Web UI's script draws before a basedir,
// project, or run's name (idIconHTML in web_app_id_icon.js): a mirrored 5x5
// pattern and a hue, both fixed by a hash of kind and parts. A basedir's parts
// are its key (basedirIconKey); a project's are its basedir's key and its
// name, and a run's those and its ID. Pages the server renders use it so that
// a name has the same icon there.
func idIconHTML(kind string, parts ...string) string {
	hash := uint32(0x811c9dc5)
	for _, char := range kind + "\x00" + strings.Join(parts, "\x00") {
		hash ^= uint32(char)
		hash *= 0x01000193
	}
	hash ^= hash >> 15
	hash *= 0x2c1b3c6d
	hash ^= hash >> 12
	var cells strings.Builder
	for row := 0; row < 5; row++ {
		for col := 0; col < 3; col++ {
			if hash>>(9+row*3+col)&1 == 0 {
				continue
			}
			xs := []int{col, 4 - col}
			if col == 2 {
				xs = []int{2}
			}
			for _, x := range xs {
				cells.WriteString("M" + strconv.Itoa(4+x*2) + " " + strconv.Itoa(4+row*2) + "h2v2h-2z")
			}
		}
	}
	return `<svg class="id-icon id-icon-` + kind + `" style="--id-hue: ` + strconv.Itoa(int(hash%360)) +
		`" viewBox="0 0 18 18" aria-hidden="true">` + idIconOutlines[kind] +
		` fill="currentColor" fill-opacity="0.18" stroke="currentColor"/><path d="` + cells.String() +
		`" fill="currentColor"/></svg>`
}

// basedirIconKey is the part that names a basedir in identicons: its path,
// or its ID when the path is unknown, as in the script.
func basedirIconKey(entry webBaseDir) string {
	if entry.Path != "" {
		return entry.Path
	}
	return entry.ID
}
