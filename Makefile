.PHONY: build run clean test deps help

# Build the voice server binary
build:
	go build -o voice-server

# Run the voice server
run:
	go run main.go

# Run with config file
run-config:
	go run main.go -config config.yaml

# Clean build artifacts
clean:
	rm -f voice-server

# Run tests
test:
	go test ./...

# Download dependencies
deps:
	go mod tidy
	go mod download

# Format code
fmt:
	go fmt ./...

# Run linter
lint:
	go vet ./...

# Build for production (optimized)
build-prod:
	CGO_ENABLED=0 go build -ldflags="-s -w" -o voice-server

# Show help
help:
	@echo "Available targets:"
	@echo "  build       - Build the voice server binary"
	@echo "  run         - Run the voice server"
	@echo "  run-config  - Run with config.yaml"
	@echo "  clean       - Remove build artifacts"
	@echo "  test        - Run tests"
	@echo "  deps        - Download dependencies"
	@echo "  fmt         - Format code"
	@echo "  lint        - Run linter"
	@echo "  build-prod  - Build optimized production binary"
	@echo "  help        - Show this help message"
