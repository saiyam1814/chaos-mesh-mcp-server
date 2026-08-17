BINARY := bin/chaos-mesh-mcp

.PHONY: build test check

build:
	go build -o $(BINARY) ./cmd/chaos-mesh-mcp

test:
	go test ./...

check:
	go test ./...
	go vet ./...
