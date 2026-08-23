import assert from "node:assert";
import test from "node:test";
import { triageIssue } from "./triage.mjs";

// Offline tests use a mock fetch; satisfy the base-url requirement locally.
process.env.OPENAI_BASE_URL = "https://cpa.example.test/v1/";

// Mocking global fetch for offline unit tests
const originalFetch = global.fetch;

function mockFetchResponse(jsonObj, ok = true, status = 200) {
	const apiResponse = {
		choices: [
			{
				message: {
					content: JSON.stringify(jsonObj),
				},
			},
		],
	};
	global.fetch = async () => {
		return {
			ok,
			status,
			json: async () => apiResponse,
			text: async () => JSON.stringify(apiResponse),
		};
	};
}

function restoreFetch() {
	global.fetch = originalFetch;
}

async function runOfflineTests() {
	console.log("=== Running Offline Mock Tests ===");

	// Set mock API key for offline tests
	const oldApiKey = process.env.OPENAI_API_KEY;
	process.env.OPENAI_API_KEY = "mock-key";

	// 1. Mocking a Spam Issue
	mockFetchResponse({
		category: "SPAM",
		labels: ["invalid"],
		reply:
			"Hello! Thank you for the feedback. Your issue is too short. Please edit it. / 你好！你的Issue太短，请编辑补充。",
		should_close: true,
		confidence: 0.95,
		summary: "Chinese spam issue with empty description.",
		reproduction_draft: "",
		related_commits: [],
	});

	const spamResult = await triageIssue({
		title: "怎么跑不起来",
		body: "如题，跑不起来啊，急！",
		user: "user-a",
		repo: "HexTTX/HexLM",
		platform: "github",
	});

	assert.strictEqual(spamResult.category, "SPAM");
	assert.strictEqual(spamResult.should_close, true);
	assert.deepStrictEqual(spamResult.labels, ["invalid"]);
	console.log("✓ Offline Spam Test Passed");

	// 2. Mocking a Critical Vulnerability Issue
	mockFetchResponse({
		category: "CRITICAL",
		labels: ["triage:critical"],
		reply:
			"認証迂回に関する深刻なバグです。 / Critical authentication bypass issue.",
		should_close: false,
		confidence: 0.98,
		summary: "Authentication bypass in login.",
		reproduction_draft: "func TestRepro(t *testing.T) {}",
		related_commits: ["ea53711f"],
	});

	const criticalResult = await triageIssue({
		title: "【脆弱性】認証バイパス",
		body: "特定のログインシーケンスでマスターキーの検証を迂回できます。",
		user: "user-b",
		repo: "HexTTX/HexLM",
		platform: "forgejo",
	});

	assert.strictEqual(criticalResult.category, "CRITICAL");
	assert.strictEqual(criticalResult.should_close, false);
	assert.deepStrictEqual(criticalResult.labels, ["triage:critical"]);
	console.log("✓ Offline Critical Test Passed");

	restoreFetch();
	process.env.OPENAI_API_KEY = oldApiKey;
	console.log("✓ All Offline Unit Tests Passed!\n");
}

async function runLiveTests() {
	if (process.env.RUN_LIVE_TESTS !== "true") {
		console.log(
			"Skipping Live Integration Tests (RUN_LIVE_TESTS is not set to true).",
		);
		return;
	}

	console.log("=== Running Live Integration Tests ===");

	// Set up temporary environment variables for the test run if only DOUBAO_API_KEY is present
	if (
		process.env.DOUBAO_API_KEY &&
		!process.env.OPENAI_API_KEY &&
		!process.env.CPA_API_KEY
	) {
		process.env.OPENAI_API_KEY = process.env.DOUBAO_API_KEY;
		// Doubao (Ark) endpoint
		process.env.OPENAI_BASE_URL =
			"https://api.ark.cn-beijing.volces.com/api/v3";
		// Doubao requires a specific endpoint/model ID. Let's check if they provided a model or we default to a standard model
		// If no model is set, we will skip it or let the user configure it.
		if (!process.env.OPENAI_MODEL) {
			console.log(
				"DOUBAO_API_KEY is present but OPENAI_MODEL (endpoint ID) is not set. Skipping live test.",
			);
			return;
		}
	}

	// Test Case: Chinese Spam
	console.log("Testing live classification for Chinese Spam...");
	const spam = await triageIssue({
		title: "不显示页面",
		body: "如题",
		user: "spammer123",
		repo: "HexTTX/HexLM",
		platform: "github",
	});
	console.log("Live Response:", JSON.stringify(spam, null, 2));
	assert.strictEqual(spam.category, "SPAM");
	assert.strictEqual(spam.should_close, true);

	// Test Case: English Normal Bug
	console.log("\nTesting live classification for English Bug...");
	const normal = await triageIssue({
		title:
			"GORM DB connection pool deadlocks under high concurrency in shop checkout",
		body: "We are observing `database table is locked: database is deadlocked` error during high concurrency checkout testing in `internal/services/shop_service.go` at line 1118. It seems to happen when update product stock is concurrent with order creation. Here is the stack trace...",
		user: "developer-core",
		repo: "HexTTX/HexLM",
		platform: "forgejo",
	});
	console.log("Live Response:", JSON.stringify(normal, null, 2));
	assert.strictEqual(normal.category, "NORMAL");
	assert.strictEqual(normal.should_close, false);

	console.log("\n✓ All Live Integration Tests Passed!");
}

test("triages offline issue classifications", async () => {
	await runOfflineTests();
});

test("runs live triage only when explicitly enabled", async () => {
	await runLiveTests();
});

test("builds authenticated triage requests with injected context", async () => {
	let requestUrl;
	let requestOptions;
	const expected = { category: "NORMAL", labels: ["bug"], should_close: false };
	const result = await triageIssue(
		{ title: "Checkout error", body: "Details", user: "tester", repo: "HexTTX/HexLM", platform: "forgejo" },
		{
			apiKey: "test-key",
			baseUrl: "https://cpa.example.test/v1/",
			model: "triage-model",
			getRecentCommits: () => "abc123 fix: checkout",
			fetch: async (url, options) => {
				requestUrl = url;
				requestOptions = options;
				return { ok: true, json: async () => ({ choices: [{ message: { content: JSON.stringify(expected) } }] }) };
			},
		},
	);
	assert.deepStrictEqual(result, expected);
	assert.strictEqual(requestUrl, "https://cpa.example.test/v1/chat/completions");
	assert.strictEqual(requestOptions.headers.Authorization, "Bearer test-key");
	let requestBody;
	try {
		requestBody = JSON.parse(requestOptions.body);
	} catch (error) {
		throw new Error(`Triage request body was not valid JSON: ${error.message}`);
	}
	assert.strictEqual(requestBody.model, "triage-model");
	assert.match(requestBody.messages[1].content, /abc123 fix: checkout/);
});

test("returns fallback results for triage API failures", async () => {
	const errors = console.error;
	console.error = () => {};
	try {
		const issue = { title: "Checkout error", body: "Request failed", user: "tester", repo: "HexTTX/HexLM", platform: "forgejo" };
		const baseDependencies = { apiKey: "test-key", baseUrl: "https://cpa.example.test/v1/", getRecentCommits: () => "abc123 fix: checkout" };
		const cases = [
			{
				name: "non-success response",
				fetch: async () => ({ ok: false, status: 503, text: async () => "unavailable" }),
			},
			{
				name: "empty completion",
				fetch: async () => ({ ok: true, json: async () => ({ choices: [] }) }),
			},
			{
				name: "invalid completion JSON",
				fetch: async () => ({ ok: true, json: async () => ({ choices: [{ message: { content: "not-json" } }] }) }),
			},
			{
				name: "network exception",
				fetch: async () => { throw new Error("network unavailable"); },
			},
		];
		for (const testCase of cases) {
			const result = await triageIssue(issue, { ...baseDependencies, fetch: testCase.fetch });
			assert.strictEqual(result.category, "NORMAL", testCase.name);
			assert.deepStrictEqual(result.labels, ["needs-triage"], testCase.name);
			assert.strictEqual(result.should_close, false, testCase.name);
			assert.match(result.summary, /Checkout error/, testCase.name);
		}
	} finally {
		console.error = errors;
	}
});

test("rejects triage attempts without an API key", async () => {
	await assert.rejects(
		triageIssue(
			{ title: "Missing key", body: "", user: "tester", repo: "HexTTX/HexLM", platform: "forgejo" },
			{ apiKey: "", getRecentCommits: () => "" },
		),
		/Missing API Key/,
	);
});
