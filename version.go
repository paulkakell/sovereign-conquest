// Package sovereignconquest embeds the repository release number for the public site.
package sovereignconquest

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed VERSION
var release string

// Version returns the validated release number used in headers and HTML.
func Version() string {
	v := strings.TrimSpace(release)
	if !regexp.MustCompile(`^[0-9]{2}\.[0-9]{2}\.[0-9]{2}$`).MatchString(v) {
		panic("invalid VERSION, expected xx.xx.xx")
	}
	return v
}
