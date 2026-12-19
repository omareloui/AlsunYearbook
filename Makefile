SASS ?= npx --yes sass@1.83.0

.PHONY: generate css build run dev test vet import

generate:
	templ generate

# Recompile web/styles -> web/static/css/app.css (output is committed; only needed after SCSS edits).
# Sass writes each component's styles in @scope (.s-<name>); tools/scopecss turns those into
# prefixed rules (Vue's scoped styles).
css:
	$(SASS) --no-source-map --style=compressed --quiet web/styles/app.scss bin/app.scoped.css
	go run ./tools/scopecss bin/app.scoped.css web/static/css/app.css

build: generate
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/alsun ./cmd/alsun

run: build
	set -a; [ -f .env ] && . ./.env; set +a; ./bin/alsun

# Regenerates templates on change and restarts the server; browser reloads via templ's proxy on :7332.
dev:
	set -a; [ -f .env ] && . ./.env; set +a; \
	templ generate --watch --proxy="http://localhost:$${PORT:-3100}" --proxyport=7332 --cmd="go run ./cmd/alsun"

test:
	go test ./...

vet:
	go vet ./...

# Copies the MongoDB data (MONGO_URI in .env) into DB_PATH and the images into IMAGES_DIR.
import:
	set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/import-mongo $(ARGS)
