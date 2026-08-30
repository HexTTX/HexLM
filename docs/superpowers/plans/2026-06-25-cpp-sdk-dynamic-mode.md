# C++ SDK Dynamic Mode Implementation Plan

> **状态：已实施**（`dynamic` 加密模式已通过 `sdk/cpp/src/dynamic_crypto.cpp` 落地并被 `client.cpp` 引用；协议语义见 `docs/CLIENT_SDK_PROTOCOL.md`「Dynamic 加密模式」节）。本文件为历史实施计划存档，checkbox 保留原状供审计追溯。

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `dynamic` encryption mode to the C++ SDK, with request/session lifecycle control, backend vector coverage, and updated protocol docs.

**Architecture:** Extend the existing C++ client transport instead of adding a parallel stack. Keep the C ABI stable, add one explicit lifecycle switch for `dynamic`, reuse the existing public client config path for the consult key, and align backend tests/docs with the same request/session semantics the middleware already understands.

**Tech Stack:** C++17 SDK, Go backend tests, WinHTTP, OpenSpec docs, existing client config API, existing dynamic middleware helpers.

---

### Task 1: Add failing SDK coverage for dynamic request/session behavior

**Files:**
- Modify: `sdk/cpp/tests/sdk_tests.cpp`
- Reference: `sdk/cpp/include/hexmlm/hexmlm_sdk.h`
- Reference: `sdk/cpp/src/client.cpp`

- [ ] **Step 1: Write the failing tests**

```cpp
void test_dynamic_request_lifecycle_parses_encrypted_login_response();
void test_dynamic_session_lifecycle_emits_session_header();
void test_dynamic_client_config_uses_public_config_consult_key();
```

These tests should assert:
- `encryption_mode = "dynamic"` can decrypt an encrypted login response before JSON parsing.
- explicit session mode sends `X-Key-Lifecycle: session`.
- consult key input for dynamic mode can come from the same public client config payload used by the backend.

- [ ] **Step 2: Run the focused SDK test binary to confirm the new tests fail**

Run: `ctest --test-dir sdk/cpp/build -C Debug --output-on-failure -R sdk_tests`
Expected: the new dynamic tests fail or are not yet compiled because the SDK lacks dynamic support.

- [ ] **Step 3: Implement the minimal SDK test scaffolding**

Add helper vectors and test fixtures in `sdk/cpp/tests/sdk_tests.cpp` so the new assertions can target a stable encrypted payload and the public config shape.

- [ ] **Step 4: Re-run the SDK tests**

Run: `ctest --test-dir sdk/cpp/build -C Debug --output-on-failure -R sdk_tests`
Expected: the new tests still fail until the transport code is implemented, but the file compiles cleanly.

- [ ] **Step 5: Commit**

```bash
git add sdk/cpp/tests/sdk_tests.cpp
git commit -m "test(sdk): add dynamic mode coverage"
```

### Task 2: Implement dynamic transport in the C++ SDK

**Files:**
- Modify: `sdk/cpp/include/hexmlm/hexmlm_sdk.h`
- Modify: `sdk/cpp/src/client.hpp`
- Modify: `sdk/cpp/src/client.cpp`
- Modify: `sdk/cpp/src/hexmlm_sdk.cpp`
- Modify: `sdk/cpp/src/static_support.cpp` or a new dynamic helper file if the shared-secret logic is easier to isolate there

- [ ] **Step 1: Add the public lifecycle switch**

```c
typedef enum HexLM_KeyLifecycle {
    HEXLM_KEY_LIFECYCLE_REQUEST = 0,
    HEXLM_KEY_LIFECYCLE_SESSION = 1
} HexLM_KeyLifecycle;
```

Add a setter or config field that lets callers opt into session reuse without changing existing call sites.

- [ ] **Step 2: Implement request lifecycle encryption/decryption**

Mirror the backend dynamic layout for request-scoped requests:
- generate ephemeral X25519 material per request
- encrypt request bodies with the dynamic scheme
- attach `X-Key-Lifecycle: request`
- decrypt encrypted responses before JSON parsing

- [ ] **Step 3: Implement session lifecycle reuse**

Reuse the cached shared secret only when the caller opted in:
- send `X-Key-Lifecycle: session`
- clear cached crypto state on logout, `HexLM_ClearSession`, and client destruction
- preserve plain/lightweight/static behavior untouched

- [ ] **Step 4: Update header validation and error paths**

Keep the existing config validation strict:
- dynamic mode should require the consult key path used by the public config
- invalid or missing lifecycle settings should fall back to request mode
- error messages should distinguish config problems from crypto failures

- [ ] **Step 5: Re-run the SDK build and tests**

Run: `cmake --build sdk/cpp/build --config Debug`
Run: `ctest --test-dir sdk/cpp/build -C Debug --output-on-failure`
Expected: all SDK tests pass, including the new dynamic cases.

- [ ] **Step 6: Commit**

```bash
git add sdk/cpp/include/hexmlm/hexmlm_sdk.h sdk/cpp/src/client.hpp sdk/cpp/src/client.cpp sdk/cpp/src/hexmlm_sdk.cpp sdk/cpp/src/static_support.cpp
git commit -m "feat(sdk): add dynamic transport mode"
```

### Task 3: Add backend vector coverage and config contract checks

**Files:**
- Modify: `api/client_config.go`
- Modify: `api/client_config_i18n_test.go`
- Modify: `database/core/client_config_cache_test.go`
- Modify: `internal/middleware/client_test.go` if it exists, otherwise create it alongside the middleware package tests
- Modify: `api/manual_reset_test.go` only if you need an existing response-encryption harness for a request/session vector

- [ ] **Step 1: Write backend tests for dynamic request and session vectors**

Add tests that prove `ResponseEncryption` produces the expected dynamic response shape for both request and session lifecycle, and that `DynamicDecrypt` accepts the request payload shape the SDK will emit.

- [ ] **Step 2: Write a public-config contract test**

Add or extend a test around `GET /public/client/config` so `consult_key` remains present for dynamic-capable apps and the response still matches the signed config contract.

- [ ] **Step 3: Run the backend tests and watch them fail on missing vectors**

Run: `go test ./api ./database/core ./internal/middleware`
Expected: the new dynamic assertions fail until vector fixtures and/or helper coverage are added.

- [ ] **Step 4: Add the missing vector fixtures**

Keep the fixtures close to the tests that use them so the request/session contract stays easy to inspect.

- [ ] **Step 5: Re-run the backend tests**

Run: `go test ./api ./database/core ./internal/middleware`
Expected: the new dynamic coverage passes and `/public/client/config` still returns the consult key.

- [ ] **Step 6: Commit**

```bash
git add api/client_config.go api/client_config_i18n_test.go database/core/client_config_cache_test.go internal/middleware/client_test.go api/manual_reset_test.go
git commit -m "test(backend): cover dynamic client vectors"
```

### Task 4: Update protocol and SDK docs

**Files:**
- Modify: `docs/CLIENT_SDK_PROTOCOL.md`
- Modify: `docs/CLIENT_SDK_IMPLEMENTATION_ROADMAP.md`
- Modify: `sdk/cpp/README.md`
- Modify: `docs/CLIENT_SDK_ENTITLEMENT_MODEL.md` only if you need to mention the new lifecycle switch in the client transport section

- [ ] **Step 1: Document dynamic request/session semantics**

Describe:
- request payload layout
- response encryption layout
- default request lifecycle
- explicit session reuse
- what gets cleared on logout and destroy

- [ ] **Step 2: Update the roadmap status**

Move dynamic mode out of the future-only bucket and into active SDK implementation coverage.

- [ ] **Step 3: Update the C++ README**

Add the exact config shape for dynamic mode, the lifecycle default, and the restriction that session reuse is opt-in.

- [ ] **Step 4: Review the docs for consistency against the tests**

Make sure the docs use the same names the code and tests use: `request`, `session`, `consult_key`, `X-Key-Lifecycle`.

- [ ] **Step 5: Commit**

```bash
git add docs/CLIENT_SDK_PROTOCOL.md docs/CLIENT_SDK_IMPLEMENTATION_ROADMAP.md sdk/cpp/README.md docs/CLIENT_SDK_ENTITLEMENT_MODEL.md
git commit -m "docs: document dynamic sdk mode"
```

### Task 5: Final validation and cleanup

**Files:**
- None new

- [ ] **Step 1: Run the full SDK and focused backend checks again**

Run: `cmake --build sdk/cpp/build --config Debug`
Run: `ctest --test-dir sdk/cpp/build -C Debug --output-on-failure`
Run: `go test ./api ./database/core ./internal/middleware`

- [ ] **Step 2: Check the diff for accidental churn**

Run: `git -c safe.directory=D:/Develop/HexLM diff --check -- sdk/cpp api database/core internal/middleware docs`
Expected: no whitespace or patch-format errors.

- [ ] **Step 3: Commit the finished change set**

```bash
git add sdk/cpp api database/core internal/middleware docs
git commit -m "feat: add dynamic cpp sdk transport"
```
