# Variables
BINARY_NAME = messmaid
BUILD_DIR = bin
SRC_DIR = pkg/cmd

# Default target
all: build

# Build the binary
build:
	go build -o $(BUILD_DIR)/$(BINARY_NAME) $(SRC_DIR)/*.go

# Clean the build directory
clean:
	rm -rf $(BUILD_DIR)

# Run tests
test:
	go test ./...

# Install dependencies
deps:
	go mod tidy
	go mod download

# Run the application
run: build
	./$(BUILD_DIR)/$(BINARY_NAME)

# Format the code
fmt:
	go fmt ./...

# Lint the code
lint:
	golangci-lint run

# Generate documentation
docs:
	godoc -http=:6060

# Show help
help:
	@echo "Usage:"
	@echo "  make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  all        Build the binary (default)"
	@echo "  build      Build the binary"
	@echo "  clean      Clean the build directory"
	@echo "  test       Run tests"
	@echo "  deps       Install dependencies"
	@echo "  run        Run the application"
	@echo "  fmt        Format the code"
	@echo "  lint       Lint the code"
	@echo "  docs       Generate documentation"
	@echo "  help       Show this help message"

.PHONY: all build clean test deps run fmt lint docs help
