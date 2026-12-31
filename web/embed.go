// Package web embeds the built PWA (web/dist/app, written by `npm run build`) into the binary.
package web

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// App returns the built PWA. Before the first frontend build it is an empty directory, and the
// server answers with a "not built" page instead.
func App() (fs.FS, error) {
	app, err := fs.Sub(dist, "dist/app")
	if err != nil {
		return nil, fmt.Errorf("embedded web app: %w", err)
	}
	return app, nil
}
