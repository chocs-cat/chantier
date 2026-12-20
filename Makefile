.PHONY: check fmt lint test build

# Everything CI checks. Run it before every push.
check: lint test
	GOOS=darwin go vet ./...

# Rewrite files with gofumpt and goimports.
fmt:
	go tool golangci-lint fmt

lint:
	go tool golangci-lint run

test:
	go test -race ./...

build:
	go build ./cmd/chantier
