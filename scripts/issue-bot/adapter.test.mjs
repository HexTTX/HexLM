import assert from "node:assert";
import test from "node:test";
import { parseWebhook, createGitClient } from "./adapter.mjs";

function runWebhookParserTests() {
	console.log("=== Running Webhook Parser Tests ===");

	// 1. Valid GitHub Issues Event
	const githubBody = {
		action: "opened",
		issue: {
			number: 42,
			title: "Broken auth key in GORM",
			body: "Cannot authenticate with SQLite database.",
			user: { login: "github-developer" },
		},
		repository: {
			full_name: "HexTTX/HexLM",
		},
	};
	const githubHeaders = {
		"x-github-event": "issues",
	};

	const parsedGitHub = parseWebhook(githubBody, githubHeaders);
	assert.notStrictEqual(parsedGitHub, null);
	assert.strictEqual(parsedGitHub.platform, "github");
	assert.strictEqual(parsedGitHub.repo, "HexTTX/HexLM");
	assert.strictEqual(parsedGitHub.issueNumber, 42);
	assert.strictEqual(parsedGitHub.title, "Broken auth key in GORM");
	assert.strictEqual(
		parsedGitHub.body,
		"Cannot authenticate with SQLite database.",
	);
	assert.strictEqual(parsedGitHub.user, "github-developer");
	console.log("✓ GitHub Webhook Parser Passed");

	// 2. Valid Forgejo Issues Event
	const forgejoBody = {
		action: "opened",
		issue: {
			number: 7,
			title: "无法重置密码",
			body: "邮箱发送失败，验证码未生成。",
			user: { login: "forgejo-user" },
		},
		repository: {
			full_name: "HexTTX/HexLM",
		},
	};
	const forgejoHeaders = {
		"x-forgejo-event": "issues",
	};

	const parsedForgejo = parseWebhook(forgejoBody, forgejoHeaders);
	assert.notStrictEqual(parsedForgejo, null);
	assert.strictEqual(parsedForgejo.platform, "forgejo");
	assert.strictEqual(parsedForgejo.repo, "HexTTX/HexLM");
	assert.strictEqual(parsedForgejo.issueNumber, 7);
	assert.strictEqual(parsedForgejo.title, "无法重置密码");
	assert.strictEqual(parsedForgejo.body, "邮箱发送失败，验证码未生成。");
	assert.strictEqual(parsedForgejo.user, "forgejo-user");
	console.log("✓ Forgejo Webhook Parser Passed");

	// 3. Ignore Non-Opened Action
	const editBody = { action: "edited", issue: {}, repository: {} };
	const parsedEdit = parseWebhook(editBody, githubHeaders);
	assert.strictEqual(parsedEdit, null);
	console.log("✓ Non-Opened Actions Ignored");
}

function runGitClientTests() {
	console.log("\n=== Running Git Client Tests ===");

	// Mocking fetch responses for client
	const originalFetch = global.fetch;
	let lastRequestUrl = "";
	let lastRequestBody = null;
	let lastRequestHeaders = {};

	global.fetch = async (url, options) => {
		lastRequestUrl = url;
		if (options.body) {
			try {
				lastRequestBody = JSON.parse(options.body);
			} catch (error) {
				throw new Error(`Mock request body was not valid JSON: ${error.message}`);
			}
		} else {
			lastRequestBody = null;
		}
		lastRequestHeaders = options.headers;
		return {
			ok: true,
			json: async () => ({ success: true }),
			text: async () => JSON.stringify({ success: true }),
		};
	};

	// Test GitHub Client
	const githubClient = createGitClient({
		platform: "github",
		repo: "HexTTX/HexLM",
		issueNumber: 42,
		token: "gh-secret-token",
	});

	// Test commenting
	githubClient.postComment("Hello GitHub!");
	assert.strictEqual(
		lastRequestUrl,
		"https://api.github.com/repos/HexTTX/HexLM/issues/42/comments",
	);
	assert.deepStrictEqual(lastRequestBody, { body: "Hello GitHub!" });
	assert.strictEqual(
		lastRequestHeaders["Authorization"],
		"Bearer gh-secret-token",
	);
	assert.strictEqual(
		lastRequestHeaders["Accept"],
		"application/vnd.github+json",
	);
	console.log("✓ GitHub Comment API Passed");

	// Test labeling
	githubClient.addLabels(["bug", "high-priority"]);
	assert.strictEqual(
		lastRequestUrl,
		"https://api.github.com/repos/HexTTX/HexLM/issues/42/labels",
	);
	assert.deepStrictEqual(lastRequestBody, { labels: ["bug", "high-priority"] });
	console.log("✓ GitHub Label API Passed");

	// Test closing
	githubClient.closeIssue();
	assert.strictEqual(
		lastRequestUrl,
		"https://api.github.com/repos/HexTTX/HexLM/issues/42",
	);
	assert.deepStrictEqual(lastRequestBody, { state: "closed" });
	console.log("✓ GitHub Close API Passed");

	// Test Forgejo Client
	const forgejoClient = createGitClient({
		platform: "forgejo",
		repo: "HexTTX/HexLM",
		issueNumber: 7,
		token: "fj-secret-token",
		forgejoUrl: "https://forgejo.example.com",
	});

	forgejoClient.postComment("Hello Forgejo!");
	assert.strictEqual(
		lastRequestUrl,
		"https://forgejo.example.com/api/v1/repos/HexTTX/HexLM/issues/7/comments",
	);
	assert.deepStrictEqual(lastRequestBody, { body: "Hello Forgejo!" });
	assert.strictEqual(
		lastRequestHeaders["Authorization"],
		"token fj-secret-token",
	);
	assert.strictEqual(lastRequestHeaders["Accept"], "application/json");
	console.log("✓ Forgejo Comment API Passed");

	global.fetch = originalFetch;
}

test("parses supported webhook events", () => {
	runWebhookParserTests();
});

test("creates Git platform clients", () => {
	runGitClientTests();
});
