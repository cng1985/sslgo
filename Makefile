GO ?= go
BIN ?= sslplatform

.PHONY: web test build run install

web:
	cd web && npm ci && npm test && npm run build

web/dist/index.html:
	$(MAKE) web

test: web/dist/index.html
	$(GO) test ./...

build: web
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-X sslplatform/internal/appinfo.Commit=$$(git rev-parse HEAD) -X sslplatform/internal/appinfo.BuildTime=$$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o $(BIN) ./cmd/server

run: build
	./$(BIN)

install:
	./scripts/install-linux.sh
