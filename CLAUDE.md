# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

Alsun Yearbook (alsun.omareloui.com): the yearbook of Ain Shams' Alsun, Spanish department, class of 2017/2021. Students and professors get a page; signed-in users browse it, mark close friends and leave (optionally anonymous, markdown) messages; moderators and above manage users in the dashboard. Single Go binary: stdlib `net/http`, templ + htmx, SQLite (`modernc.org/sqlite`, no cgo). It was a Nuxt 3 + MongoDB + Cloudinary app; `cmd/import-mongo` moved the data.

## Commands

```bash
make dev        # templ watch + go run, server on :3100 (PORT), live-reload proxy on :7332
make generate   # templ generate (run after editing *.templ; *_templ.go files are committed)
make build      # bin/alsun
make test       # go test ./...
make css        # web/styles → web/static/css/app.css (committed output; needs npx)
make import     # cmd/import-mongo: MONGO_URI → DB_PATH + IMAGES_DIR
```

The templ CLI and the `github.com/a-h/templ` module version must match (pinned to v0.3.1020).

## Architecture

- `cmd/alsun`: wiring and graceful shutdown. Asset cache-busting version = hash of embedded static files.
- `internal/config`: env (`JWT_SECRET`, `DB_PATH`, `IMAGES_DIR`, `TOKEN_EXPIRES_IN`, `PORT`/`ADDR`, `APP_ENV`, `GA_ID`, `TRUSTED_ORIGINS`), fails fast.
- `internal/store`: SQLite tables `users`, `messages`, `close_friends`, `actions` + `action_fields` (the dashboard log). Ids are 24-hex strings (the Mongo ObjectIds of imported rows; `NewID` makes ObjectId-shaped ones). Social handles, usernames and fb ids are unique case-insensitively. Migrations are embedded `migrations/NNNN_*.sql` tracked by `PRAGMA user_version`: add a file, never edit old ones. Writes that the dashboard logs (`CreateUser`, `UpdateUser`, `SetShown`, `ResetCredentials`) take the `Action` and write it in the same transaction.
- `internal/auth`: bcrypt (imported hashes are node's `$2b$`, cost 14; new ones cost 12), session JWT in the httpOnly `session` cookie with `pv` = hash of the password hash, so a password change or a dashboard reset signs out. The middleware loads the user from the DB on every request (`auth.UserFrom(ctx)`), so role changes apply at once.
- `internal/perm`: roles and authority rules (ports of the old composables). Powers USER 10, MODERATOR 20, ASSISTANT_TO_ADMIN 30, ASSISTANT_ADMIN 40, ADMIN 100. In the yearbook = STUDENT or PROFESSOR. Dashboard = MODERATOR+, actions page = ASSISTANT_TO_ADMIN+. `CanSetAuthority`, `Search`, `FullName`, `Capitalize`.
- `internal/social`: Facebook/Instagram/Twitter/YouTube link → handle, tests pinned to the TS outputs. Users are addressed by their Facebook handle in URLs (`/yearbook/{fb}`, `/dashboard/users/{fb}`).
- `internal/images`: uploads → `<random>.jpg` (≤1600px) + `<random>_thumb.jpg` (≤500px) in `IMAGES_DIR`, EXIF orientation applied. Served by `GET /images/{name}` to signed-in users only.
- `internal/markdown`: goldmark + bluemonday for message bodies.
- `internal/server`: all routes in `server.go#Handler`. Middleware: `noStore` (+ flash cookie → toast on the next page), `http.CrossOriginProtection`, auth. Access wrappers `guest`, `signedIn`, `inYearbook`, `authority(min)`. Forms post with htmx and `hx-select` the part they replace, so handlers render full pages (and plain form posts work too); validation errors re-render with the field error and an `HX-Trigger` `toast`. `redirect` uses `HX-Redirect` for htmx. Never change state on GET. `server_test.go` covers access, anonymity, authority escalation, resets, CSRF.
- `web/templates`: templ pages. Each port of a Vue component puts `s-<name>` on its root element.
- `web/styles`: the old SCSS. `app.scss` wraps each `components/_<name>.scss` (the old Vue scoped styles) in `@scope (.s-<name>)`; `tools/scopecss` rewrites those into `.s-<name> .x, .x.s-<name>` rules (CSS `@scope` doesn't match the root itself). Port-specific rules are appended at the end of a partial under a `// Go port:` comment. Light theme only (dark tokens exist, the toggle was already off). Gotcha: `base/index.scss` sets `font-family`, `font-size` and `line-height` on `*`, so nothing inherits them: every new text element sets its own font (`font: inherit` on inner spans). The rojo y gualda building blocks (panel, Anton heading, label, press, form fields) are mixins in `mixins/poster.scss`.
- `web/static/js/app.js`: toasts (`#notifications`, `toast` htmx event, `#flash`), image skeletons, navbar menu, message `<dialog>`, arrow-key prev/next (`[data-nav-prev]`/`[data-nav-next]`), scroll-up, the user form (role toggles `[data-yearbook-only]`, image preview and drop area). `statistics.js` draws the Chart.js 3 doughnuts. `/sw.js` is a kill switch for the old Nuxt service worker.

## Deployment

Shared pantheon ECS host (repo `omareloui/pantheon`; its Caddy routes `alsun.omareloui.com` to `127.0.0.1:3100`). `aws/infra/` holds the task definition and `up.sh`; `.github/workflows/deploy.yml` deploys `main` and waits for `GET /health` to serve the new commit. Data at `/srv/pantheon/alsun/data` (`alsun.db`, `images/`), image runs as uid 1001. Secret in SSM `/alsun/JWT_SECRET`. Details: `aws/README.md`.
