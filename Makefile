.PHONY: build run clean test install

# Binary name
BINARY_NAME=watchdog

# Build directory
BUILD_DIR=build

# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod

# Build the application
build:
	$(GOBUILD) -o $(BINARY_NAME) ./cmd/watchdog

# Build for all platforms
build-all: build-windows build-linux build-darwin

build-windows:
	GOOS=windows GOARCH=amd64 $(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-windows-amd64.exe ./cmd/watchdog

build-linux:
	GOOS=linux GOARCH=amd64 $(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 ./cmd/watchdog

build-darwin:
	GOOS=darwin GOARCH=amd64 $(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-amd64 ./cmd/watchdog
	GOOS=darwin GOARCH=arm64 $(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64 ./cmd/watchdog

# Run the application
run:
	$(GOBUILD) -o $(BINARY_NAME) ./cmd/watchdog
	./$(BINARY_NAME)

# Run in headless mode
run-headless:
	$(GOBUILD) -o $(BINARY_NAME) ./cmd/watchdog
	./$(BINARY_NAME) --no-dashboard

# Initialize config
init:
	$(GOBUILD) -o $(BINARY_NAME) ./cmd/watchdog
	./$(BINARY_NAME) --init

# Clean build artifacts
clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_NAME).exe
	rm -rf $(BUILD_DIR)

# Run tests
test:
	$(GOTEST) -v ./...

# Download dependencies
deps:
	$(GOMOD) download
	$(GOMOD) tidy

# Install the application
install:
	$(GOCMD) install ./cmd/watchdog
