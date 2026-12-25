.PHONY: test vet build catalog

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/appimage .

catalog:
	go run ./cmd/catalog build -apps apps -out dist/index.json
