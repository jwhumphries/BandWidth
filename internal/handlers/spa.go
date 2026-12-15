package handlers

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// RegisterSPA serves the frontend build from fsys on the catch-all route,
// falling back to index.html for paths that don't exist so client-side
// routing works on hard refresh and deep links. Unknown /api paths are a
// JSON 404, never the app shell.
func RegisterSPA(e *echo.Echo, fsys fs.FS) {
	fileServer := http.FileServerFS(fsys)
	e.Match([]string{http.MethodGet, http.MethodHead}, "/*", func(c *echo.Context) error {
		req := c.Request()
		if req.URL.Path == "/api" || strings.HasPrefix(req.URL.Path, "/api/") {
			return echo.ErrNotFound
		}
		path := strings.TrimPrefix(req.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(fsys, path); err != nil {
				req.URL.Path = "/" // fall back to index.html
			}
		}
		fileServer.ServeHTTP(c.Response(), req)
		return nil
	})
}
