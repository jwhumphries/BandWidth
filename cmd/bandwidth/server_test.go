package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/bandwidth/internal/handlers"
	"github.com/jwhumphries/bandwidth/internal/mail"
	"github.com/jwhumphries/bandwidth/internal/repository"
)

func testServer(t *testing.T) *echo.Echo {
	t.Helper()
	repo, err := repository.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("closing test repo: %v", err)
		}
	})
	api := &handlers.API{Repo: repo, Mailer: mail.Disabled{}, BaseURL: "http://test"}
	e, err := newEcho(slog.New(slog.NewTextHandler(io.Discard, nil)), api)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// do issues a request with same-origin fetch metadata (what browsers send).
func do(e *echo.Echo, method, path, body string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestNewEchoServesHealthz(t *testing.T) {
	e := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestSignupLoginMeFlow(t *testing.T) {
	e := testServer(t)

	// Issue a plain GET (no Sec-Fetch-Site) so the CSRF middleware falls
	// through to the legacy token path, which is where it sets the cookie.
	// Browsers that omit Sec-Fetch-Site (direct navigation, curl, non-Fetch
	// requests) receive the _csrf cookie so they can supply the token on
	// subsequent state-changing requests.
	featReq := httptest.NewRequest(http.MethodGet, "/api/auth/features", nil)
	featRec := httptest.NewRecorder()
	e.ServeHTTP(featRec, featReq)

	// The CSRF middleware must issue its cookie to new clients.
	hasCSRF := false
	for _, c := range featRec.Result().Cookies() {
		if c.Name == "_csrf" || c.Name == "csrf" {
			hasCSRF = true
		}
	}
	if !hasCSRF {
		t.Error("no CSRF cookie issued on first response")
	}

	rec := do(e, http.MethodPost, "/api/auth/signup",
		`{"username":"alice","email":"alice@example.com","password":"hunter2hunter2"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()

	mrec := do(e, http.MethodGet, "/api/me", "", cookies)
	if mrec.Code != http.StatusOK || !strings.Contains(mrec.Body.String(), "alice") {
		t.Fatalf("me: %d %s", mrec.Code, mrec.Body.String())
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	e := testServer(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := do(e, method, "/api/x", "", nil)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s /api/x status = %d, want 404", method, rec.Code)
		}
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationJSON) {
			t.Fatalf("%s /api/x Content-Type = %q, want JSON", method, ct)
		}
		if body := strings.TrimSpace(rec.Body.String()); body != `{"message":"Not Found"}` {
			t.Fatalf("%s /api/x body = %s, want {\"message\":\"Not Found\"}", method, body)
		}
	}
}

func TestServerErrorIsLoggedWithCause(t *testing.T) {
	repo, err := repository.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("closing test repo: %v", err)
		}
	})
	logs := &bytes.Buffer{}
	e, err := newEcho(slog.New(slog.NewJSONHandler(logs, nil)), &handlers.API{Repo: repo, Mailer: mail.Disabled{}})
	if err != nil {
		t.Fatal(err)
	}
	e.GET("/boom", func(*echo.Context) error { return errors.New("disk on fire") })

	rec := do(e, http.MethodGet, "/boom", "", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"message":"Internal Server Error"}` {
		t.Fatalf("body = %s, want the generic 500 message", body)
	}
	for _, want := range []string{
		`"msg":"request failed","error":"disk on fire"`,
		`"msg":"request","method":"GET","path":"/boom","status":500`,
		`"error":"disk on fire"}`,
	} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("logs = %s, want them to contain %s", logs, want)
		}
	}
}

func TestCSRFRejectsCrossSite(t *testing.T) {
	e := testServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/signup",
		strings.NewReader(`{"username":"x","email":"x@y.z","password":"hunter2hunter2"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST status = %d, want 403", rec.Code)
	}
}

func TestSecureHeadersSet(t *testing.T) {
	e := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("X-Frame-Options = %q, want SAMEORIGIN", got)
	}
	// SecureCookies is false in tests, so HSTS must NOT be advertised.
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("Strict-Transport-Security = %q, want unset without TLS", got)
	}
}

func TestBodyLimitRejectsOversizedRequests(t *testing.T) {
	e := testServer(t)
	huge := fmt.Sprintf(`{"username":"a","email":"a@b.c","password":%q}`,
		strings.Repeat("x", maxBodyBytes))
	rec := do(e, http.MethodPost, "/api/auth/signup", huge, nil)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestRedactPath(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/api/invites/link/SECRET-TOKEN", "/api/invites/link/[redacted]"},
		{"/join/SECRET-TOKEN", "/join/[redacted]"},
		{"/api/songs/5", "/api/songs/5"},
		{"/", "/"},
	}
	for _, tt := range tests {
		if got := redactPath(tt.in); got != tt.want {
			t.Errorf("redactPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseAdminEmails(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want map[string]bool
	}{
		{"empty", "", map[string]bool{}},
		{"single", "admin@example.com", map[string]bool{"admin@example.com": true}},
		{"commas", "a@example.com,b@example.com", map[string]bool{"a@example.com": true, "b@example.com": true}},
		{"extra spaces", " a@example.com , b@example.com ", map[string]bool{"a@example.com": true, "b@example.com": true}},
		{"mixed case", "Admin@Example.COM", map[string]bool{"admin@example.com": true}},
		{"empty entries", "a@example.com,,  ,b@example.com", map[string]bool{"a@example.com": true, "b@example.com": true}},
		{"duplicates", "a@example.com,A@Example.com", map[string]bool{"a@example.com": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseAdminEmails(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("parseAdminEmails(%q) = %v, want %v", tt.in, got, tt.want)
			}
			for email := range tt.want {
				if !got[email] {
					t.Errorf("parseAdminEmails(%q) missing %q, got %v", tt.in, email, got)
				}
			}
		})
	}
}

func TestMeRequiresAuth(t *testing.T) {
	e := testServer(t)
	rec := do(e, http.MethodGet, "/api/me", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestSongLibraryFlow(t *testing.T) {
	e := testServer(t)

	rec := do(e, http.MethodPost, "/api/auth/signup",
		`{"username":"alice","email":"alice@example.com","password":"hunter2hunter2"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d", rec.Code)
	}
	cookies := rec.Result().Cookies()

	rec = do(e, http.MethodPost, "/api/songs", `{"title":"Wonderwall","artist":"Oasis"}`, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create song: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(e, http.MethodGet, "/api/songs", "", cookies)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Wonderwall") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(e, http.MethodGet, "/api/folders", "", cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("folders: %d", rec.Code)
	}
}

func TestBandLifecycleFlow(t *testing.T) {
	e := testServer(t)

	rec := do(e, http.MethodPost, "/api/auth/signup",
		`{"username":"alice","email":"alice@example.com","password":"hunter2hunter2"}`, nil)
	alice := rec.Result().Cookies()

	rec = do(e, http.MethodPost, "/api/bands", `{"name":"The Quietones"}`, alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create band: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(e, http.MethodGet, "/api/bands", "", alice)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Quietones") {
		t.Fatalf("bands list: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(e, http.MethodGet, "/api/invites", "", alice)
	if rec.Code != http.StatusOK {
		t.Fatalf("my invites: %d", rec.Code)
	}
}

func TestBandSongInterleaveFlow(t *testing.T) {
	e := testServer(t)

	rec := do(e, http.MethodPost, "/api/auth/signup",
		`{"username":"alice","email":"alice@example.com","password":"hunter2hunter2"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body.String())
	}
	alice := rec.Result().Cookies()

	rec = do(e, http.MethodPost, "/api/bands", `{"name":"The Quietones"}`, alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create band: %d %s", rec.Code, rec.Body.String())
	}
	var band struct {
		ID uint `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &band); err != nil {
		t.Fatalf("decode band: %v", err)
	}

	rec = do(e, http.MethodPost, fmt.Sprintf("/api/bands/%d/songs", band.ID),
		`{"title":"Wonderwall","artist":"Oasis"}`, alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create band song: %d %s", rec.Code, rec.Body.String())
	}

	// The band song shows up in alice's personal library.
	rec = do(e, http.MethodGet, "/api/songs", "", alice)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Wonderwall") {
		t.Fatalf("personal library: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "bandId") {
		t.Fatalf("band song not tagged in personal library: %s", rec.Body.String())
	}
}

func TestBandFolderFlow(t *testing.T) {
	e := testServer(t)

	rec := do(e, http.MethodPost, "/api/auth/signup",
		`{"username":"alice","email":"alice@example.com","password":"hunter2hunter2"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body.String())
	}
	alice := rec.Result().Cookies()

	rec = do(e, http.MethodPost, "/api/bands", `{"name":"The Quietones"}`, alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create band: %d %s", rec.Code, rec.Body.String())
	}
	var band struct {
		ID uint `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &band); err != nil {
		t.Fatalf("decode band: %v", err)
	}

	rec = do(e, http.MethodPost, fmt.Sprintf("/api/bands/%d/folders", band.ID),
		`{"name":"Set 1"}`, alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create band folder: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(e, http.MethodGet, fmt.Sprintf("/api/bands/%d/folders", band.ID), "", alice)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Set 1") {
		t.Fatalf("band folders: %d %s", rec.Code, rec.Body.String())
	}
}
