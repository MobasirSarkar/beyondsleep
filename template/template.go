// Package template holds the files beyond init writes into a new base repo.
package template

import "embed"

//go:embed .gitignore beyond.yaml all:knowledge all:missions all:packs
var Files embed.FS
