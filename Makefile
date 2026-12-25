CATALOG_KEY ?= .keys/catalog.key

.PHONY: test vet build catalog

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/appimage ./cmd/appimage

catalog:
	@test -f "$(CATALOG_KEY)" || (echo "missing catalog key: $(CATALOG_KEY) (set CATALOG_KEY=...)" >&2; exit 1)
	go run ./cmd/catalog build -apps apps -out dist/index.json -key "$(CATALOG_KEY)"
