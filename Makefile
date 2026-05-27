.PHONY: build build-dev build-release build-linux build-windows build-darwin build-all clean frontend test test-backend test-frontend test-coverage test-all run

VERSION ?= 1.0.0
BUILD_TIME := $(shell date +%Y%m%d-%H%M%S)
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DIST_DIR := dist

frontend:
	cd frontend && npm run build

build-dev: frontend
	go build -ldflags "-X main.Version=$(VERSION)-dev -X main.BuildMode=dev -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)" -o $(DIST_DIR)/hexmlm-dev .

build-release: frontend
	go build -trimpath -ldflags "-s -w -X main.Version=$(VERSION) -X main.BuildMode=release -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)" -o $(DIST_DIR)/hexmlm .

build-linux: frontend
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.Version=$(VERSION)" -o $(DIST_DIR)/hexmlm-$(VERSION)-linux-amd64 .

build-windows: frontend
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.Version=$(VERSION)" -o $(DIST_DIR)/hexmlm-$(VERSION)-windows-amd64.exe .

build-darwin: frontend
	GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.Version=$(VERSION)" -o $(DIST_DIR)/hexmlm-$(VERSION)-darwin-amd64 .

build-all: build-linux build-windows build-darwin

build: build-dev

run: frontend
	go run .

test-backend: frontend
	go test ./...

test-frontend:
	cd frontend && npm run test -- --run

test: test-backend

test-coverage: frontend
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

test-all: test-backend test-frontend

clean:
	rm -rf $(DIST_DIR) coverage.out coverage.html frontend/dist
