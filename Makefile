.PHONY: build build-dev build-release build-linux build-windows build-darwin build-all clean frontend test test-backend test-frontend test-scripts test-release-facts test-coverage test-all lint-api-boundaries release-preflight run proto

VERSION ?= $(shell powershell -NoProfile -Command "$$m = Select-String -Path 'api/system_about.go' -Pattern 'Version\s+=' | Select-Object -First 1; if ($$m) { ($$m.Line -split '\"')[1] }")
BUILD_DATE := $(shell powershell -NoProfile -Command "Get-Date -Format yyyy-MM-dd")
BUILD_NUMBER := $(shell powershell -NoProfile -Command "Get-Date -Format yyyyMMdd").dev
GIT_COMMIT := $(shell powershell -NoProfile -Command "try { git rev-parse --short HEAD 2>$$null } catch { 'unknown' }")
DIST_DIR := dist

frontend:
	cd frontend && npm run build

build-dev: frontend
	go build -ldflags "-X hexlm/api.Version=$(VERSION)-dev -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-dev .
	go build -o $(DIST_DIR)/dbmigrate-dev ./internal/tools/dbmigrate
	go build -o $(DIST_DIR)/hexlm-codesign-dev ./cmd/hexlm-codesign

build-release: frontend
	go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm .
	go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/dbmigrate ./internal/tools/dbmigrate
	go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/hexlm-codesign ./cmd/hexlm-codesign

build-linux: frontend
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-$(VERSION)-linux-amd64 .
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/dbmigrate-$(VERSION)-linux-amd64 ./internal/tools/dbmigrate
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/hexlm-codesign-$(VERSION)-linux-amd64 ./cmd/hexlm-codesign
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-$(VERSION)-linux-arm64 .
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/dbmigrate-$(VERSION)-linux-arm64 ./internal/tools/dbmigrate
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/hexlm-codesign-$(VERSION)-linux-arm64 ./cmd/hexlm-codesign

build-windows: frontend
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-$(VERSION)-windows-amd64.exe .
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/dbmigrate-$(VERSION)-windows-amd64.exe ./internal/tools/dbmigrate
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/hexlm-codesign-$(VERSION)-windows-amd64.exe ./cmd/hexlm-codesign

build-darwin: frontend
	GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-$(VERSION)-darwin-amd64 .
	GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/dbmigrate-$(VERSION)-darwin-amd64 ./internal/tools/dbmigrate
	GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/hexlm-codesign-$(VERSION)-darwin-amd64 ./cmd/hexlm-codesign
	GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-$(VERSION)-darwin-arm64 .
	GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/dbmigrate-$(VERSION)-darwin-arm64 ./internal/tools/dbmigrate
	GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(DIST_DIR)/hexlm-codesign-$(VERSION)-darwin-arm64 ./cmd/hexlm-codesign

build-all: build-linux build-windows build-darwin

build: build-dev

run: frontend
	go run .

test-backend: frontend
	go test ./...
	cd sdk/go && go test ./...

test-frontend:
	cd frontend && npm run test -- --run --maxWorkers=1 --no-file-parallelism

test-scripts:
	node --test scripts/generate-release-notes.test.mjs scripts/issue-bot/*.test.mjs

test-release-facts:
	go test ./api -run TestReleaseFactsStayInSync -count=1

test: test-backend

lint-api-boundaries:
	golangci-lint run --enable-only depguard ./api/...

# Regenerates the terminal payload code, Go first and the C++, C# and Python from it; needs
# protoc and protoc-gen-go on PATH.
proto:
	protoc --proto_path=proto --go_out=sdk/go --go_opt=module=github.com/HexTTX/HexLM/sdk/go proto/hexlm/term/v1/term.proto
	go run ./sdk/cpp/gen
	go run ./sdk/csharp/gen
	go run ./sdk/python/gen

test-coverage: frontend
	mkdir -p tmp
	go test -coverprofile=tmp/coverage.out ./...
	go tool cover -html=tmp/coverage.out -o tmp/coverage.html

test-all: test-backend test-frontend test-scripts

release-preflight:
	$(MAKE) test-backend
	$(MAKE) test-frontend
	$(MAKE) test-scripts
	$(MAKE) test-release-facts
	$(MAKE) lint-api-boundaries
	git diff --check

clean:
	rm -rf $(DIST_DIR) coverage.out coverage.html frontend/dist
	rm -rf coverage coverage-debug coverage-debug2.out __debug_server.exe
