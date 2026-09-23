.PHONY: build build-dev build-release build-linux build-windows build-darwin build-all clean frontend test test-backend test-frontend test-release-facts test-coverage test-all lint-api-boundaries release-preflight perf-check perf-baseline-update run

VERSION ?= $(shell powershell -NoProfile -Command "$$m = Select-String -Path 'api/system_about.go' -Pattern 'Version\s+=' | Select-Object -First 1; if ($$m) { ($$m.Line -split '\"')[1] }")
BUILD_DATE := $(shell powershell -NoProfile -Command "Get-Date -Format yyyy-MM-dd")
BUILD_NUMBER := $(shell powershell -NoProfile -Command "Get-Date -Format yyyyMMdd").dev
GIT_COMMIT := $(shell powershell -NoProfile -Command "try { git rev-parse --short HEAD 2>$$null } catch { 'unknown' }")
DIST_DIR := dist

frontend:
	cd frontend && npm run build

build-dev: frontend
	go build -ldflags "-X hexlm/api.Version=$(VERSION)-dev -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm-dev .

build-release: frontend
	go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION) -X hexlm/api.BuildDate=$(BUILD_DATE) -X hexlm/api.BuildNumber=$(BUILD_NUMBER).$(GIT_COMMIT)" -o $(DIST_DIR)/hexlm .

build-linux: frontend
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION)" -o $(DIST_DIR)/hexlm-$(VERSION)-linux-amd64 .

build-windows: frontend
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION)" -o $(DIST_DIR)/hexlm-$(VERSION)-windows-amd64.exe .

build-darwin: frontend
	GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w -X hexlm/api.Version=$(VERSION)" -o $(DIST_DIR)/hexlm-$(VERSION)-darwin-amd64 .

build-all: build-linux build-windows build-darwin

build: build-dev

run: frontend
	go run .

test-backend: frontend
	go test ./...

test-frontend:
	cd frontend && npm run test -- --run --maxWorkers=1 --no-file-parallelism

test-release-facts:
	go test ./api -run TestReleaseFactsStayInSync -count=1

test: test-backend

lint-api-boundaries:
	golangci-lint run --enable-only depguard ./api/...

test-coverage: frontend
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

test-all: test-backend test-frontend

release-preflight:
	$(MAKE) test-backend
	$(MAKE) test-frontend
	$(MAKE) test-release-facts
	$(MAKE) lint-api-boundaries
	$(MAKE) perf-check
	git diff --check

# perf-check 跑分配类指标回归检查。默认警告不阻塞（见 perf-baseline.json tolerance）。
# 严重回归（>2x）会让测试 fail，从而阻断 release-preflight。
perf-check:
	go test ./internal/services/ -run TestPerfBaselineRegression -count=1

# perf-baseline-update 在有意优化性能后刷新基线。需人工复核 diff 后提交。
# 用法: make perf-baseline-update BENCHTIME=2s COUNT=3
perf-baseline-update:
	go test ./internal/services/ -bench "BenchmarkSessionServiceProcessHeartbeatSQLite|BenchmarkSessionServiceBuildSessionAuthContextSQLite|BenchmarkClientAuthServiceCheckAccountLoginSQLite" -benchmem -run "^$" -count=$(or $(COUNT),3) -benchtime=$(or $(BENCHTIME),2s) | tee perf-baseline-latest.txt
	@echo "=== 新结果已写入 perf-baseline-latest.txt，请人工对比 internal/services/perf-baseline.json 后更新基线值 ==="

clean:
	rm -rf $(DIST_DIR) coverage.out coverage.html frontend/dist
	rm -rf coverage coverage-debug coverage-debug2.out __debug_server.exe
