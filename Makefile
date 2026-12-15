VERSION ?= dev
GO_IMAGE ?= golang:1.27-alpine
DOCKER_GO = docker run --rm -v $(CURDIR):/src -w /src -v galley-gomod:/go/pkg/mod -v galley-gocache:/root/.cache/go-build -e CGO_ENABLED=0
GO = $(DOCKER_GO) $(GO_IMAGE) go
# cmd/ and internal/ui embed the built UI: they are checked by `make image`.
PKGS = ./internal/access/... ./internal/activity/... ./internal/config/... ./internal/server/... ./internal/stats/...

.PHONY: ui test lint image up down dev-api dev-web

ui:
	cd web && npm run build

test:
	$(GO) test -cover $(PKGS)

lint:
	$(GO) vet $(PKGS)
	$(DOCKER_GO) $(GO_IMAGE) sh -c 'test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }'
	cd web && npm run check

image:
	docker build --build-arg VERSION=$(VERSION) -t galley:$(VERSION) .

# Runs the image against config.local.json on http://localhost:8120
up: image down
	docker run -d --name galley -p 127.0.0.1:8120:8120 --add-host=host.docker.internal:host-gateway \
		-v $(CURDIR)/config.local.json:/config.json:ro galley:$(VERSION) -listen 0.0.0.0:8120 -config /config.json

down:
	docker rm -f galley >/dev/null 2>&1 || true

dev-api:
	$(DOCKER_GO) -it -p 127.0.0.1:8120:8120 --add-host=host.docker.internal:host-gateway $(GO_IMAGE) \
		go run ./cmd/galley -config config.local.json -listen 0.0.0.0:8120

dev-web:
	cd web && npm run dev
