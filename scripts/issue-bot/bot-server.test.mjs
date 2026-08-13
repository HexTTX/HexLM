import assert from "node:assert";
import http from "node:http";
import test from "node:test";
import { createWebhookServer } from "./bot-server.mjs";

async function withWebhookServer(callback) {
	const server = createWebhookServer();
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
					resolve({ status: res.statusCode, body: JSON.parse(responseBody) });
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
