.PHONY: setup lint build clean

BINARY_NAME=resume-matcher
GOLANGCI_LINT_VERSION=v2.1.6

setup:
	@echo "Installing tools..."
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	go mod download
	@echo "Setup complete."

lint:
	golangci-lint run ./...

build:
	CGO_ENABLED=0 go build -o $(BINARY_NAME) ./cmd/server

clean:
	rm -f $(BINARY_NAME)
