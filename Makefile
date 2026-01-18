.PHONY: build run run-old clean install-deps

# Build the conversa system (both services)
build:
	@echo "Building Conversa system..."
	PKG_CONFIG_PATH="/opt/homebrew/lib/pkgconfig:/opt/homebrew/opt/opencv/lib/pkgconfig" \
	CGO_CPPFLAGS="-I/opt/homebrew/include" \
	CGO_LDFLAGS="-L/opt/homebrew/lib" \
	/opt/homebrew/bin/go build -o bin/conversa ./cmd/conversa
	@echo "Building legacy action service..."
	PKG_CONFIG_PATH="/opt/homebrew/lib/pkgconfig:/opt/homebrew/opt/opencv/lib/pkgconfig" \
	CGO_CPPFLAGS="-I/opt/homebrew/include" \
	CGO_LDFLAGS="-L/opt/homebrew/lib" \
	/opt/homebrew/bin/go build -o bin/action-service ./cmd/action-service

# Run the conversa system
run: build
	@echo "Starting Conversa system..."
	@mkdir -p output
	./bin/conversa

# Run the old action service
run-old: build
	@echo "Starting legacy action service..."
	@mkdir -p output
	./bin/action-service

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf bin/
	rm -rf output/

# Install dependencies
install-deps:
	@echo "Installing Go dependencies..."
	/opt/homebrew/bin/go mod download
	@echo "Done!"

# Test the ring buffer
test:
	PKG_CONFIG_PATH="/opt/homebrew/lib/pkgconfig:/opt/homebrew/opt/opencv/lib/pkgconfig" \
	CGO_CPPFLAGS="-I/opt/homebrew/include" \
	CGO_LDFLAGS="-L/opt/homebrew/lib" \
	/opt/homebrew/bin/go test ./action/...
