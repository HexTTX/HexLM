import assert from "node:assert";
import crypto from "node:crypto";
import http from "node:http";
import test from "node:test";
import { createWebhookServer } from "./bot-server.mjs";

async function withWebhookServer(callback, dependencies) {
	const server = createWebhookServer(dependencies);
	await new Promise((resolve, reject) => {
		server.once("error", reject);
		server.listen(0, "127.0.0.1", resolve);
	});
	try {
		const { port } = server.address();
		await callback(port);
	} finally {
		await new Promise((resolve, reject) => {
			server.close((error) => (error ? reject(error) : resolve()));
		});
	}
}

function request(port, { method = "POST", headers = {}, body = "" } = {}) {
	return new Promise((resolve, reject) => {
		const req = http.request(
			{
				host: "127.0.0.1",
				port,
				path: "/",
				method,
				headers,
			},
			(res) => {
				let responseBody = "";
				res.setEncoding("utf8");
				res.on("data", (chunk) => {
					responseBody += chunk;
				});
				res.on("end", () => {
					try {
						resolve({ status: res.statusCode, body: JSON.parse(responseBody) });
					} catch (error) {
						reject(new Error(`Webhook response was not valid JSON: ${error.message}`));
					}
				});
			},
		);
		req.once("error", reject);
		req.end(body);
	});
}

test("rejects non-POST webhook requests", async () => {
	await withWebhookServer(async (port) => {
		const response = await request(port, { method: "GET" });
		assert.deepStrictEqual(response, {
			status: 405,
			body: { error: "Method Not Allowed. Use POST." },
		});
	});
});

test("rejects invalid JSON webhook requests", async () => {
	await withWebhookServer(async (port) => {
		const response = await request(port, { body: "not-json" });
		assert.deepStrictEqual(response, {
			status: 400,
			body: { error: "Invalid JSON body" },
		});
	});
});

test("ignores webhook events that are not newly opened issues", async () => {
	await withWebhookServer(async (port) => {
		const response = await request(port, {
			headers: { "x-github-event": "issues" },
			body: JSON.stringify({ action: "edited", issue: {}, repository: {} }),
		});
		assert.deepStrictEqual(response, {
			status: 200,
			body: { message: "Ignored: Not a new issue event." },
		});
	});
});

test("processes triage results and dispatches critical notifications", async () => {
	const calls = { comments: [], labels: [], closed: 0, notifications: [] };
	const payload = {
		platform: "forgejo", repo: "HexTTX/HexLM", issueNumber: 7, user: "tester",
		title: "Critical regression", body: "The checkout path is failing.",
	};
	const result = {
		category: "CRITICAL", summary: "Checkout cannot complete", reply: "Investigating.",
		reproduction_draft: "Open checkout and submit.", related_commits: ["abc123"],
		labels: ["bug", "critical"], should_close: true,
	};
	const dependencies = {
		gitToken: "test-token",
		imWebhookUrl: "https://im.example.test/webhook",
		imType: "raw",
		parseWebhook: () => payload,
		triageIssue: async () => result,
		createGitClient: () => ({
			postComment: async (comment) => calls.comments.push(comment),
			addLabels: async (labels) => calls.labels.push(labels),
			closeIssue: async () => { calls.closed += 1; },
		}),
		sendImNotification: async (notification) => calls.notifications.push(notification),
	};
	await withWebhookServer(async (port) => {
		const response = await request(port, { body: "{}" });
		assert.deepStrictEqual(response, { status: 200, body: { success: true, triage: result } });
	}, dependencies);
	assert.match(calls.comments[0], /Investigating/);
	assert.match(calls.comments[0], /abc123/);
	assert.deepStrictEqual(calls.labels, [["bug", "critical"]]);
	assert.strictEqual(calls.closed, 1);
	assert.deepStrictEqual(calls.notifications, [{
		webhookUrl: "https://im.example.test/webhook",
		type: "raw",
		title: "🚨 [HexLM Critical Alert] New Urgent Issue #7",
		markdownContent: "**Repo**: HexTTX/HexLM\n\n**Author**: @tester\n\n**Title**: Critical regression\n\n**Summary**: Checkout cannot complete\n\n**DescriptionExcerpt**:\n\n> The checkout path is failing.",
	}]);
});

test("returns 500 when triage processing throws", async () => {
	await withWebhookServer(async (port) => {
		const response = await request(port, { body: "{}" });
		assert.deepStrictEqual(response, {
			status: 500,
			body: { error: "Internal processing error", message: "triage failed" },
		});
	}, {
		gitToken: "test-token",
		parseWebhook: () => ({ platform: "forgejo", repo: "HexTTX/HexLM", issueNumber: 8 }),
		triageIssue: async () => { throw new Error("triage failed"); },
	});
});

test("fails closed when an issue event arrives without a Git token", async () => {
	assert.strictEqual(process.env.GIT_TOKEN, undefined);
	await withWebhookServer(async (port) => {
		const response = await request(port, {
			headers: { "x-github-event": "issues" },
			body: JSON.stringify({
				action: "opened",
				issue: { number: 1, title: "Missing token", user: { login: "tester" } },
				repository: { full_name: "HexTTX/HexLM" },
			}),
		});
		assert.deepStrictEqual(response, {
			status: 500,
			body: { error: "GIT_TOKEN environment variable not set on bot server." },
		});
	});
});

test("updates issue body when triage redacts sensitive content and verifies HMAC signatures", async () => {
	const updatedBodies = [];
	const secret = "webhook-test-secret";
	const rawBody = JSON.stringify({ action: "opened" });
	const validSig = `sha256=${crypto.createHmac("sha256", secret).update(rawBody, "utf8").digest("hex")}`;
	const dependencies = {
		gitToken: "test-token",
		webhookSecret: secret,
		parseWebhook: () => ({
			platform: "github",
			repo: "HexTTX/HexLM",
			issueNumber: 12,
			user: "reporter",
			title: "Leak",
			body: "jwt_secret=super-secret-value",
		}),
		triageIssue: async () => ({
			category: "NORMAL",
			labels: ["triage:bug-confirmed"],
			reply: "Redacted credentials.",
			should_close: false,
			summary: "Leaked secret in logs",
			sanitized_body: "jwt_secret=[REDACTED]",
		}),
		createGitClient: () => ({
			updateBody: async (nextBody) => updatedBodies.push(nextBody),
			postComment: async () => {},
			addLabels: async () => {},
			closeIssue: async () => {},
		}),
	};

	await withWebhookServer(async (port) => {
		const rejected = await request(port, {
			headers: { "x-hub-signature-256": "sha256=0000" },
			body: rawBody,
		});
		assert.deepStrictEqual(rejected, {
			status: 401,
			body: { error: "Invalid webhook signature" },
		});

		const accepted = await request(port, {
			headers: { "x-hub-signature-256": validSig },
			body: rawBody,
		});
		assert.strictEqual(accepted.status, 200);
		assert.deepStrictEqual(updatedBodies, ["jwt_secret=[REDACTED]"]);
	}, dependencies);
});

test("rejects oversized webhook payloads with 413", async () => {
	await withWebhookServer(
		async (port) => {
			const response = await request(port, { body: "x".repeat(128) });
			assert.deepStrictEqual(response, {
				status: 413,
				body: { error: "Request body too large" },
			});
		},
		{ maxBodyBytes: 64 },
	);
});
