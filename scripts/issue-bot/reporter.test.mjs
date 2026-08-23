import assert from "node:assert";
import test from "node:test";
import { sendImNotification, generateDigestReport } from "./reporter.mjs";

// Digest tests call generateDigestReport without an explicit base URL; set a test value.
process.env.CPA_BASE_URL = "https://cpa.example.test/v1/";

const originalFetch = global.fetch;

async function testImNotification() {
	console.log("=== Testing IM Webhook Notifier ===");

	let lastUrl = "";
	let lastBody = null;

	global.fetch = async (url, options) => {
		lastUrl = url;
		try {
			lastBody = JSON.parse(options.body);
		} catch (error) {
			throw new Error(`Mock request body was not valid JSON: ${error.message}`);
		}
		return { ok: true };
	};

	// 1. Test WeCom format
	await sendImNotification({
		webhookUrl: "https://wecom-webhook.example.com",
		type: "wecom",
		title: "Vulnerability Found",
		markdownContent: "Critical bug in authentication.",
	});
	assert.strictEqual(lastUrl, "https://wecom-webhook.example.com");
	assert.strictEqual(lastBody.msgtype, "markdown");
	assert.strictEqual(
		lastBody.markdown.content,
		"### Vulnerability Found\n\nCritical bug in authentication.",
	);
	console.log("✓ WeCom Webhook Output Verified");

	// 2. Test Feishu format
	await sendImNotification({
		webhookUrl: "https://feishu-webhook.example.com",
		type: "feishu",
		title: "Vulnerability Found",
		markdownContent: "Critical bug in authentication.",
	});
	assert.strictEqual(lastUrl, "https://feishu-webhook.example.com");
	assert.strictEqual(lastBody.msg_type, "interactive");
	assert.strictEqual(lastBody.card.header.title.content, "Vulnerability Found");
	console.log("✓ Feishu Webhook Output Verified");

	global.fetch = originalFetch;
}

async function testDigestReport() {
	console.log("\n=== Testing Digest Report Compiler ===");

	const mockApiKey = "mock-key";
	const issues = [
		{
			number: 1,
			title: "Auth bypass in GORM key verification",
			category: "CRITICAL",
			summary: "Critical security issue in kit/crypto.go.",
			user: "user1",
			url: "https://github.com/HexTTX/HexLM/issues/1",
		},
		{
			number: 2,
			title: "Export users button throws undefined",
			category: "NORMAL",
			summary: "Standard Vue UI error on user list toolbar.",
			user: "user2",
			url: "https://github.com/HexTTX/HexLM/issues/2",
		},
	];

	// Test fallback
	global.fetch = async () => {
		return { ok: false, status: 500, text: async () => "Internal error" };
	};
	const fallbackReport = await generateDigestReport(issues, mockApiKey);
	assert.ok(
		fallbackReport.includes("HexLM Daily Issue Digest (Fallback Report)"),
	);
	assert.ok(fallbackReport.includes("Auth bypass in GORM key verification"));
	console.log("✓ Digest Fallback Compilation Verified");

	// Test success mock
	const mockAiOutput =
		"### 📋 HexLM Daily Issue Digest\n- 🚨 Critical: #1 Auth bypass...\n- 🐛 Bug Fixes: #2 Export users...";
	const apiResponse = {
		choices: [
			{
				message: {
					content: mockAiOutput,
				},
			},
		],
	};
	global.fetch = async () => {
		return {
			ok: true,
			json: async () => apiResponse,
			text: async () => JSON.stringify(apiResponse),
		};
	};
	const aiReport = await generateDigestReport(issues, mockApiKey);
	assert.strictEqual(aiReport, mockAiOutput);
	console.log("✓ Digest AI Compilation Verified");

	global.fetch = originalFetch;
}

test("sends IM notifications", async () => {
	await testImNotification();
});

test("generates digest reports", async () => {
	await testDigestReport();
});

test("covers notification failures and remaining output formats", async () => {
	const errors = console.error;
	const warnings = console.warn;
	console.error = () => {};
	console.warn = () => {};
	try {
		await sendImNotification({ title: "Skipped", markdownContent: "No URL" });

		const bodies = [];
		global.fetch = async (_url, options) => {
			bodies.push(JSON.parse(options.body));
			return { ok: false, status: 502, text: async () => "unavailable" };
		};
		await sendImNotification({ webhookUrl: "https://im.example.test", type: "dingtalk", title: "Alert", markdownContent: "Details" });
		await sendImNotification({ webhookUrl: "https://im.example.test", type: "raw", title: "Alert", markdownContent: "Details" });
		assert.deepStrictEqual(bodies[0], {
			msgtype: "markdown",
			markdown: { title: "Alert", text: "### Alert\n\nDetails" },
		});
		assert.deepStrictEqual(bodies[1], { title: "Alert", content: "Details" });

		global.fetch = async () => { throw new Error("network unavailable"); };
		await sendImNotification({ webhookUrl: "https://im.example.test", title: "Alert", markdownContent: "Details" });
	} finally {
		console.error = errors;
		console.warn = warnings;
		global.fetch = originalFetch;
	}
});

test("covers empty and malformed digest responses", async () => {
	const errors = console.error;
	console.error = () => {};
	try {
		const empty = await generateDigestReport([], "test-key");
		assert.match(empty, /No new issues/);
		const issues = [{ number: 1, title: "Failure", category: "NORMAL", summary: "Fallback", user: "tester" }];
		global.fetch = async () => ({ ok: true, json: async () => ({ choices: [] }) });
		const fallback = await generateDigestReport(issues, "test-key");
		assert.match(fallback, /Fallback Report/);
	} finally {
		console.error = errors;
		global.fetch = originalFetch;
	}
});
