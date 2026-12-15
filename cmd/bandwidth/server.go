package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/spf13/viper"

	"github.com/jwhumphries/bandwidth/internal/handlers"
	"github.com/jwhumphries/bandwidth/internal/mail"
	appmw "github.com/jwhumphries/bandwidth/internal/middleware"
	"github.com/jwhumphries/bandwidth/internal/repository"
	"github.com/jwhumphries/bandwidth/internal/static"
	"github.com/jwhumphries/bandwidth/version"
)

func runServer() error {
	logger := newLogger(viper.GetString("log_level"))

	repo, err := repository.Open(viper.GetString("db_path"))
	if err != nil {
		return err
	}
	defer func() {
		if err := repo.Close(); err != nil {
			logger.Error("closing database", "error", err)
		}
	}()
	mailer := mail.New(mail.Config{
		Host: viper.GetString("smtp_host"),
		Port: viper.GetInt("smtp_port"),
		User: viper.GetString("smtp_user"),
		Pass: viper.GetString("smtp_pass"),
		From: viper.GetString("smtp_from"),
	})
	if mailer.Enabled() {
		logger.Info("smtp configured, password reset enabled")
	}
	api := &handlers.API{
		Repo:          repo,
		Mailer:        mailer,
		Logger:        logger,
		BaseURL:       viper.GetString("base_url"),
		SecureCookies: viper.GetBool("secure_cookies"),
		AdminEmails:   parseAdminEmails(viper.GetString("admin_emails")),
	}

	e, err := newEcho(logger, api)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              viper.GetString("port"),
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Expired sessions, reset tokens, and dead invites accumulate otherwise;
	// purge at startup and daily while the (always-on) machine runs.
	purge := func() {
		if err := repo.PurgeExpired(); err != nil {
			logger.Warn("purging expired rows", "error", err)
		}
	}
	go func() {
		purge()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				purge()
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting server", "addr", srv.Addr, "version", version.Version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// maxBodyBytes caps request bodies well above the largest legitimate
// payload (10k-char notes) so oversized JSON can't exhaust memory.
const maxBodyBytes = 64 * 1024

func newEcho(logger *slog.Logger, api *handlers.API) (*echo.Echo, error) {
	e := echo.New()
	e.HTTPErrorHandler = handlers.ErrorHandler(logger, redactPath)
	// fly.io's edge proxy appends the real client IP to X-Forwarded-For;
	// the default legacy extractor trusts the leftmost (spoofable) entry.
	e.IPExtractor = echo.ExtractIPFromXFFHeader()
	e.Use(middleware.Recover())
	e.Use(requestLogger(logger))
	e.Use(middleware.BodyLimit(maxBodyBytes))
	secureCfg := middleware.DefaultSecureConfig
	if api.SecureCookies {
		// Only advertise HSTS when actually serving behind TLS.
		secureCfg.HSTSMaxAge = int((365 * 24 * time.Hour).Seconds())
	}
	secureMW, err := secureCfg.ToMiddleware()
	if err != nil {
		return nil, err
	}
	e.Use(secureMW)

	e.GET("/healthz", handlers.Healthz)

	csrfMW, err := middleware.CSRFConfig{
		CookiePath:     "/",
		CookieSameSite: http.SameSiteLaxMode,
		CookieSecure:   api.SecureCookies,
	}.ToMiddleware()
	if err != nil {
		return nil, err
	}

	apiGroup := e.Group("/api", csrfMW)

	// One shared store across signup/login/reset: a NAT'd office burns the
	// burst faster, but the 1 rps refill keeps the window short.
	authLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStoreWithConfig(
		middleware.RateLimiterMemoryStoreConfig{Rate: 1, Burst: 5, ExpiresIn: 3 * time.Minute},
	))
	authGroup := apiGroup.Group("/auth")
	authGroup.POST("/signup", api.Signup, authLimiter)
	authGroup.POST("/login", api.Login, authLimiter)
	authGroup.POST("/logout", api.Logout)
	authGroup.GET("/features", api.Features)
	authGroup.POST("/password-reset", api.RequestPasswordReset, authLimiter)
	authGroup.POST("/password-reset/confirm", api.ConfirmPasswordReset, authLimiter)

	twofa := apiGroup.Group("/auth/2fa", appmw.RequireAuth(api.Repo))
	twofa.POST("/setup", api.TwoFactorSetup)
	twofa.POST("/verify", api.TwoFactorVerify)
	twofa.POST("/disable", api.TwoFactorDisable)

	me := apiGroup.Group("/me", appmw.RequireAuth(api.Repo))
	me.GET("", api.Me)
	me.PATCH("", api.UpdateMe)
	me.PUT("/password", api.ChangePassword)

	songs := apiGroup.Group("/songs", appmw.RequireAuth(api.Repo))
	songs.GET("", api.Songs)
	songs.POST("", api.CreateSong)
	songs.GET("/:id", api.Song)
	songs.PATCH("/:id", api.UpdateSong)
	songs.DELETE("/:id", api.DeleteSong)
	songs.PUT("/:id/practice", api.LogPractice)
	songs.DELETE("/:id/practice/:date", api.DeletePractice)
	songs.POST("/:id/resources", api.CreateResource)
	songs.PATCH("/:id/resources/:resourceId", api.UpdateResource)
	songs.DELETE("/:id/resources/:resourceId", api.DeleteResource)

	folders := apiGroup.Group("/folders", appmw.RequireAuth(api.Repo))
	folders.GET("", api.Folders)
	folders.POST("", api.CreateFolder)
	folders.PUT("/order", api.ReorderFolders)
	folders.PATCH("/:id", api.UpdateFolder)
	folders.DELETE("/:id", api.DeleteFolder)
	folders.PUT("/:id/entries", api.SetFolderEntries)

	bands := apiGroup.Group("/bands", appmw.RequireAuth(api.Repo))
	bands.GET("", api.Bands)
	bands.POST("", api.CreateBand)
	bands.GET("/:id", api.Band)
	bands.PATCH("/:id", api.RenameBand)
	bands.DELETE("/:id", api.DeleteBand)
	bands.PATCH("/:id/members/:userId", api.SetMemberRole)
	bands.DELETE("/:id/members/:userId", api.RemoveMember)
	bands.GET("/:id/invites", api.BandInvites)
	bands.POST("/:id/invites", api.CreateInvite)
	bands.DELETE("/:id/invites/:inviteId", api.RevokeInvite)
	bands.GET("/:id/songs", api.BandSongs)
	bands.POST("/:id/songs", api.CreateBandSong)
	bands.GET("/:id/songs/:songId", api.BandSong)
	bands.PATCH("/:id/songs/:songId", api.UpdateBandSong)
	bands.DELETE("/:id/songs/:songId", api.DeleteBandSong)
	bands.PUT("/:id/songs/:songId/rehearsal", api.LogBandRehearsal)
	bands.DELETE("/:id/songs/:songId/rehearsal/:date", api.DeleteBandRehearsal)
	bands.POST("/:id/songs/:songId/resources", api.CreateBandResource)
	bands.PATCH("/:id/songs/:songId/resources/:resourceId", api.UpdateBandResource)
	bands.DELETE("/:id/songs/:songId/resources/:resourceId", api.DeleteBandResource)
	bands.GET("/:id/folders", api.BandFolders)
	bands.POST("/:id/folders", api.CreateBandFolder)
	bands.PUT("/:id/folders/order", api.ReorderBandFolders)
	bands.PATCH("/:id/folders/:folderId", api.UpdateBandFolder)
	bands.DELETE("/:id/folders/:folderId", api.DeleteBandFolder)
	bands.PUT("/:id/folders/:folderId/entries", api.SetBandFolderEntries)

	invites := apiGroup.Group("/invites", appmw.RequireAuth(api.Repo))
	invites.GET("", api.MyInvites)
	invites.POST("/:id/accept", api.AcceptInvite)
	invites.POST("/:id/decline", api.DeclineInvite)
	invites.POST("/link", api.JoinByLink)

	// Public: name the band behind an invite token so /join can show it
	// before the visitor authenticates. Gets its own per-IP budget so the
	// pre-auth /join preview doesn't burn the signup/login/reset allowance
	// on a shared IP. Carries a raw token in the path — see
	// sensitivePathPrefixes, which must list this prefix too.
	previewLimiter := middleware.RateLimiter(middleware.NewRateLimiterMemoryStoreWithConfig(
		middleware.RateLimiterMemoryStoreConfig{Rate: 1, Burst: 5, ExpiresIn: 3 * time.Minute},
	))
	apiGroup.GET("/invites/link/:token", api.PreviewInviteLink, previewLimiter)

	admin := apiGroup.Group("/admin", appmw.RequireAuth(api.Repo), appmw.RequireAdmin(api.IsAdminEmail))
	admin.GET("/users", api.AdminUsers)
	admin.DELETE("/users/:id", api.AdminDeleteUser)
	admin.GET("/bands", api.AdminBands)
	admin.DELETE("/bands/:id", api.AdminDeleteBand)
	admin.GET("/access-policy", api.AdminGetAccessPolicy)
	admin.PUT("/access-policy", api.AdminSetAccessPolicy)
	admin.POST("/access-policy/emails", api.AdminAddAllowedEmail)
	admin.DELETE("/access-policy/emails/:id", api.AdminRemoveAllowedEmail)
	apiGroup.RouteNotFound("/*", func(*echo.Context) error { return echo.ErrNotFound })

	dist, err := fs.Sub(static.Dist, "dist")
	if err != nil {
		return nil, err
	}
	handlers.RegisterSPA(e, dist)
	return e, nil
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

// sensitivePathPrefixes carries a raw secret (an invite token) in the URL
// itself. Declared next to the routes that register them (see
// PreviewInviteLink's registration and App.tsx's /join/:token route) so a
// new token-bearing route is harder to add without also marking it here.
var sensitivePathPrefixes = []string{"/api/invites/link/", "/join/"}

// parseAdminEmails splits a comma-separated BANDWIDTH_ADMIN_EMAILS value into
// a lowercase, trimmed lookup set.
func parseAdminEmails(raw string) map[string]bool {
	emails := map[string]bool{}
	for _, e := range strings.Split(raw, ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e != "" {
			emails[e] = true
		}
	}
	return emails
}

// redactPath hides secrets that travel in URL paths (invite tokens are
// stored only as hashes; logging the raw path would defeat that).
func redactPath(path string) string {
	for _, prefix := range sensitivePathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return prefix + "[redacted]"
		}
	}
	return path
}

func requestLogger(logger *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			// Snapshot method/path before next: the SPA handler rewrites
			// req.URL.Path to "/" on fallback.
			req := c.Request()
			method := req.Method
			path := redactPath(req.URL.Path)
			start := time.Now()
			err := next(c)
			_, status := echo.ResolveResponseStatus(c.Response(), err)
			attrs := []any{
				"method", method,
				"path", path,
				"status", status,
				"duration", time.Since(start).String(),
			}
			if err != nil {
				attrs = append(attrs, "error", err)
			}
			logger.Info("request", attrs...)
			return err
		}
	}
}
