// Package release embeds the repository release number for the public site.
package release

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed VERSION
var embeddedVersion string

// Version returns the validated release number used in headers and HTML.
func Version() string {
	v := strings.TrimSpace(embeddedVersion)
	if !regexp.MustCompile(`^[0-9]{2}\.[0-9]{2}\.[0-9]{2}$`).MatchString(v) {
		panic("invalid VERSION, expected xx.xx.xx")
	}
	return v
}
