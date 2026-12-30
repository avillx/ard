// Package skillsfs created to embed skills in compiled binary
package skillsfs

import (
	"embed"
	"io/fs"
)

//go:embed sources/**
var skills embed.FS

func MustSkills() fs.FS {
	embedFS, err := fs.Sub(skills, "sources")
	if err != nil {
		panic("skill sources dir is not found")
	}
	return embedFS
}
