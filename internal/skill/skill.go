// Package skill ships the agent skill as an embedded file, so `knfg skill`
// prints exactly what this release documents.
package skill

import _ "embed"

// Name is the skill's name, and the directory name agents expect it in.
const Name = "knfg"

//go:embed knfg/SKILL.md
var markdown string

// Markdown returns the skill file.
func Markdown() string { return markdown }
