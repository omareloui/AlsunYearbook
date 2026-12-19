# Alsun Yearbook

An online yearbook created for my college, Alsun, Ain Shams. Includes a display
of students and professors, a messaging system, a dashboard to manage the users
and track the data.

![Yearbook Heading](/web/static/images/heading.png)

It's a single Go binary at [alsun.omareloui.com](https://alsun.omareloui.com): stdlib `net/http`, [templ](https://templ.guide) components with [htmx](https://htmx.org), and SQLite ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), no cgo). The users' pictures are stored next to the database.

---

## Set up

You need Go and the templ CLI (`go install github.com/a-h/templ/cmd/templ@v0.3.1020`, the same version as in `go.mod`).

```bash
cp .env.example .env
openssl rand -hex 32      # put the output in JWT_SECRET
make dev                  # http://localhost:3100 (live reload proxy on :7332)
```

The database is created and migrated on first start at `DB_PATH`, and the pictures go to `IMAGES_DIR`.

### Env

- `JWT_SECRET` signs the session cookies (at least 16 characters).
- `DB_PATH` (`./data/alsun.db`) and `IMAGES_DIR` (`./data/images`).
- `TOKEN_EXPIRES_IN` (`30d`), `PORT` (`3100`) or `ADDR`, `APP_ENV` (`development` or `production`).
- `GA_ID`, the Google Analytics id, used in production only.
- `MONGO_URI`, only for `make import`.

## Commands

```bash
make dev        # templ watch + go run
make build      # bin/alsun (static, CGO disabled)
make test       # go test ./...
make css        # web/styles/*.scss -> web/static/css/app.css (needs npx)
make import     # copy the old MongoDB data and the Cloudinary images into ./data
docker build -t alsun .   # data volume at /app/data
```

## Migrating from MongoDB

The app used to run on Nuxt with MongoDB and Cloudinary. `cmd/import-mongo` only reads from MongoDB: it copies the users (their bcrypt passwords keep working), messages, close friends and the dashboard's action log into SQLite, and downloads every picture into `IMAGES_DIR`.

```bash
# MONGO_URI in .env
make import                 # refuses a database that already has users
make import ARGS=-force     # replaces the data
```

Deployment (the pantheon AWS host) is in [`aws/README.md`](aws/README.md).
