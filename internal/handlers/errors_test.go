package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/bandwidth/internal/repository"
)

func TestErrorHandler(t *testing.T) {
	cause := errors.New("disk on fire")
	tests := []struct {
		name       string
		method     string
		err        error
		wantStatus int
		wantBody   string
		wantLogged bool
	}{
		{name: "plain error is a generic 500", method: http.MethodGet, err: fmt.Errorf("loading song: %w", cause), wantStatus: http.StatusInternalServerError, wantBody: `{"message":"Internal Server Error"}`, wantLogged: true},
		{name: "4xx passes through", method: http.MethodGet, err: echo.NewHTTPError(http.StatusConflict, "username or email already taken"), wantStatus: http.StatusConflict, wantBody: `{"message":"username or email already taken"}`},
		{name: "4xx without message uses status text", method: http.MethodGet, err: echo.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"message":"Not Found"}`},
		{name: "5xx HTTPError keeps its message", method: http.MethodGet, err: echo.NewHTTPError(http.StatusInternalServerError, "user not in context"), wantStatus: http.StatusInternalServerError, wantBody: `{"message":"user not in context"}`, wantLogged: true},
		{name: "repository not found is a 404", method: http.MethodGet, err: fmt.Errorf("loading song: %w", repository.ErrNotFound), wantStatus: http.StatusNotFound, wantBody: `{"message":"Not Found"}`},
		{name: "HEAD gets no body", method: http.MethodHead, err: cause, wantStatus: http.StatusInternalServerError, wantLogged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := &bytes.Buffer{}
			e := echo.New()
			e.HTTPErrorHandler = ErrorHandler(slog.New(slog.NewJSONHandler(logs, nil)), func(p string) string { return p })
			e.Match([]string{http.MethodGet, http.MethodHead}, "/boom", func(*echo.Context) error { return tt.err })

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(tt.method, "/boom", nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if body := strings.TrimSpace(rec.Body.String()); body != tt.wantBody {
				t.Fatalf("body = %q, want %q", body, tt.wantBody)
			}
			logged := strings.Contains(logs.String(), `"msg":"request failed"`)
			if logged != tt.wantLogged {
				t.Fatalf("logged = %v, want %v; logs: %s", logged, tt.wantLogged, logs)
			}
			if logged && !strings.Contains(logs.String(), tt.err.Error()) {
				t.Fatalf("logs = %s, want the cause %q", logs, tt.err.Error())
			}
		})
	}
}

func TestErrorHandlerSkipsCommittedResponse(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(slog.New(slog.DiscardHandler), func(p string) string { return p })
	e.GET("/partial", func(c *echo.Context) error {
		if err := c.String(http.StatusOK, "partial"); err != nil {
			return err
		}
		return errors.New("late failure")
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/partial", nil))

	if rec.Code != http.StatusOK || rec.Body.String() != "partial" {
		t.Fatalf("got %d %q, want the committed 200 partial", rec.Code, rec.Body)
	}
}
