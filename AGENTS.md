# BandWidth

Practice tracking for musicians and bands. Go (Echo v5, cobra, viper, slog,
GORM + SQLite) JSON API serving a React 19 SPA (Vite, react-router, TanStack
Query, Tailwind 4, DaisyUI 5). Built from the app-base `spa/` template.

The design and per-feature plans live in `docs/superpowers/specs/` and
`docs/superpowers/plans/`; read the relevant spec before adding a feature.

## Commands

- `task dev` / `task dev:logs` / `task dev:stop`: the dev stack on :8080.
- `task check`: every check through Dagger. Run it before pushing.
- `task lint`, `task test`, `task fmt`, `task generate`, `task build`, `task release`.
- `task release:tag TAG=vX.Y.Z` cuts a release; `task deploy:fly` and `task deploy:helm` deploy a published digest or chart. Never put secrets in `fly.toml`, `chart/values.yaml` or the Taskfile.
- Do not run bun or node on the host; use the containers or Dagger.

## Conventions

This app follows the app-base stack docs; read them before changing
structure, tooling or CI:

- [stack.md](https://github.com/jwhumphries/app-base/blob/main/docs/stack.md): versions, where each is pinned, how the pieces fit
- [conventions.md](https://github.com/jwhumphries/app-base/blob/main/docs/conventions.md): Go, React/TS and templ rules, and which lint rule enforces each
- [ci.md](https://github.com/jwhumphries/app-base/blob/main/docs/ci.md): the pre-push attestation and the reusable workflows
- [deploy-fly.md](https://github.com/jwhumphries/app-base/blob/main/docs/deploy-fly.md), [deploy-helm.md](https://github.com/jwhumphries/app-base/blob/main/docs/deploy-helm.md): releases and deploys

The lint configs (`.golangci.yml`, `frontend/eslint.config.js`) enforce most of them.

## Deviations from app-base

- **fly is always on.** `auto_stop_machines = false`,
  `min_machines_running = 1`, region `ord`, because the purge job below
  runs in the app process. Keep one machine: SQLite on the `/data` volume
  is single-writer. One-time setup: `docs/deploy-checklist.md`.
- **Stricter config validation.** Besides the template's checks,
  `internal/config` rejects a `base_url` that is not an absolute http(s) URL,
  `smtp_host` without `smtp_from` (or the reverse), and `smtp_port` outside
  1-65535. The listen address key is `port` (`BANDWIDTH_PORT=":8080"`), not
  the template's `addr`.
- **Background purge.** `runServer` deletes expired sessions, used or
  expired password resets and dead band invites at startup and every 24 h
  (`repository.PurgeExpired`).
- **HTTP hardening** in `newEcho`: client IP via
  `echo.ExtractIPFromXFFHeader` (fly's proxy appends it), 64 KiB body limit,
  HSTS only with secure cookies, per-IP rate limits (1 rps, burst 5) on
  signup, login and password reset plus a separate one on the invite-link
  preview, and request logs that redact invite tokens. A new route with a
  token in its path must be added to `sensitivePathPrefixes`.
- **PWA.** `vite-plugin-pwa` with `registerType: 'prompt'`; `/api` is
  NetworkOnly; `UpdateToast` shows the reload prompt for a new version.
- **Compose** writes the dev image digest inline in both services instead of
  a YAML anchor, so Renovate can update it.

## Configuration

`BANDWIDTH_*` env vars (or `bandwidth.yaml` / `--config`), defaults in
`internal/config/config.go`: `PORT` (`:8080`), `LOG_LEVEL` (`info`),
`DB_PATH` (`data/bandwidth.db`), `SECURE_COOKIES` (`false`), `BASE_URL`
(`http://localhost:8080`), `ADMIN_EMAILS` (comma-separated), `SMTP_HOST`,
`SMTP_PORT` (587), `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM`.

- `BASE_URL` builds password-reset links; production must set it (`fly.toml`
  has `https://bandwidth.jwhlabs.dev`).
- Mail is optional and only sends password resets. Without `SMTP_HOST` and
  `SMTP_FROM` the mailer is off, the reset endpoints return 404 and
  `/api/auth/features` reports `passwordReset: false`, so the SPA hides the
  link. SMTP credentials are fly secrets.

## Auth

- Passwords are argon2id; login takes a username or an email.
- Sessions are 30-day random tokens, stored SHA-256-hashed in the database,
  carried in an HttpOnly Lax cookie; `middleware.RequireAuth` loads the user.
- Optional TOTP 2FA (`/api/auth/2fa/*`). Verifying enrolment issues 10
  one-time backup codes, stored hashed. Login answers 401 with
  `totpRequired: true` until a TOTP or backup code is sent.
- Password reset tokens are single-use, hashed, valid for one hour.
- Site admins are the emails in `BANDWIDTH_ADMIN_EMAILS`, never stored in
  the database. `/api/admin/*` (`RequireAdmin`) lists and deletes users and
  bands (not the admin's own account) and edits the signup access policy: a
  singleton row that, when enabled, allows signup only for emails on the
  allow-list. Admin emails always bypass it.

## Domain model

Songs are identity only (title, artist, owner). All metadata (status
`not_learned|learning|learned|nailed`, notes, resources, practice events)
lives in rows keyed by a subject, a user XOR a band (`subj` in
`internal/repository/subject.go`); metadata methods are written once against
it. A missing annotation reads as not_learned/empty and is created on first
edit. Practice events are unique per (song, subject, date) with `YYYY-MM-DD`
dates from the client's local day. Folders are playlist-style (a song may be
in many), owner-keyed through `subj.ownerScope()`, with integer positions;
deleting a folder never deletes songs.

Bands have admin/editor/viewer roles. The creator is a permanent admin: they
cannot be demoted, removed or leave, only delete the band. Invites default
to editor. `MemberRole(bandID, userID)` is the authorization primitive;
non-members get 404s. Direct invites are single-use (14 days), share links
multi-use until revoked (7 days); tokens are stored hashed.

Band songs (`owner_band_id`) carry a band layer (status, notes, resources,
rehearsal log) that editors and admins edit from the band view. They also
appear in each member's library with the member's own personal layer plus a
read-only band section. When a member loses access (leaves, is removed, or
the song or band is deleted), their personal rows and personal folder
entries move to a new personal copy of the song in the same transaction
(`internal/repository/bandsongs.go`); the band layer is not copied. Band
folders hold band songs: viewers read them, editors and admins change them.

## Testing

Handler tests in `internal/handlers` register routes on a bare `echo.New()`
without CSRF (helpers in `auth_test.go`). `cmd/bandwidth/server_test.go`
covers the full middleware stack, so its mutating requests set
`Sec-Fetch-Site: same-origin`.
