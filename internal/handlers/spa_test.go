package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
)

func TestSPA(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":    {Data: []byte("<html>app shell</html>")},
		"assets/app.js": {Data: []byte("console.log('hi');")},
	}
	e := echo.New()
	RegisterSPA(e, fsys)

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "root serves index", path: "/", want: "app shell"},
		{name: "existing asset served", path: "/assets/app.js", want: "console.log"},
		{name: "client route falls back to index", path: "/songs/42", want: "app shell"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if body := rec.Body.String(); !strings.Contains(body, tt.want) {
				t.Fatalf("body = %q, want it to contain %q", body, tt.want)
			}
		})
	}
}

func TestSPAAnswersHead(t *testing.T) {
	e := echo.New()
	RegisterSPA(e, fstest.MapFS{"index.html": {Data: []byte("<html>app shell</html>")}})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(method, "/some/spa/route", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s /some/spa/route status = %d, want 200", method, rec.Code)
		}
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMETextHTML) {
			t.Fatalf("%s /some/spa/route Content-Type = %q, want HTML", method, ct)
		}
	}
}

func TestSPALeavesUnknownAPIPathsAs404(t *testing.T) {
	e := echo.New()
	RegisterSPA(e, fstest.MapFS{"index.html": {Data: []byte("<html>app shell</html>")}})

	for _, path := range []string{"/api", "/api/x", "/api/x/y"} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404", path, rec.Code)
		}
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationJSON) {
			t.Fatalf("GET %s Content-Type = %q, want JSON", path, ct)
		}
	}
}
