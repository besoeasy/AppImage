.PHONY: test vet build

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/appimage .
