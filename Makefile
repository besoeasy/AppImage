VERSION ?= 0.1.0
LDFLAGS := -s -w -X github.com/besoeasy/AppImage/internal/buildinfo.Version=$(VERSION)
CATALOG_KEY ?= .keys/catalog.key

.PHONY: test vet build catalog

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/appimage ./cmd/appimage

catalog:
	@test -f "$(CATALOG_KEY)" || (echo "missing catalog key: $(CATALOG_KEY) (set CATALOG_KEY=...)" >&2; exit 1)
	go run ./cmd/catalog build -apps apps -out dist/index.json -key "$(CATALOG_KEY)"
