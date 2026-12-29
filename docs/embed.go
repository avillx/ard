// Package docsfs This package created to embed docs in compiled binary.
package docsfs

import (
	"embed"
)

//go:embed **.md
var docs embed.FS

func Docs() embed.FS {
	return docs
}
