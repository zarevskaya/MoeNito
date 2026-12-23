package hub

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

// WebFS retourne le système de fichiers compilé du frontend React embarqué dans le binaire.
func WebFS() (fs.FS, error) {
	return fs.Sub(embeddedWeb, "web/dist")
}
