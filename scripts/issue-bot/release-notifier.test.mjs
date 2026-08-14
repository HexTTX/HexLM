import assert from "node:assert";
import fs from "node:fs";
import test from "node:test";
import { notifyIssuesOnRelease } from "./release-notifier.mjs";

const originalFetch = global.fetch;

async function testReleaseNotifier() {
	console.log("=== Testing Release Notifier ===");

	// Create a mock changelogs.json
	const mockChangelogs = [
		{
			version: "3.6.8",
			changes: [
				{ type: "fix", description: "Resolved licensing error (#42)" },
				{ type: "feature", description: "Added avatars (#9)" },
				{ type: "fix", description: "General bugfixes" },
			],
		},
	];

	// Back up existing changelogs if it exists
	const changelogPath = "assets/changelogs.json";
	const hasOriginal = fs.existsSync(changelogPath);
	const originalContent = hasOriginal
		? fs.readFileSync(changelogPath, "utf8")
		: null;

	fs.writeFileSync(
		changelogPath,
		JSON.stringify(mockChangelogs, null, 2),
		"utf8",
	);

	const requestedUrls = [];
	const requestBodies = [];

	global.fetch = async (url, options) => {
		requestedUrls.push(url);
		let requestBody = null;
		if (options.body) {
			try {
				requestBody = JSON.parse(options.body);
			} catch (error) {
				throw new Error(
					`Mock request body was not valid JSON: ${error.message}`,
				);
			}
		}
		requestBodies.push(requestBody);
		return {
			ok: true,
			json: async () => ({ success: true }),
			text: async () => JSON.stringify({ success: true }),
		};
	};

	const oldGitToken = process.env.GIT_TOKEN;
	const oldImWebhook = process.env.IM_WEBHOOK_URL;
	process.env.GIT_TOKEN = "test-token";
	process.env.IM_WEBHOOK_URL = "https://im.example.com";
	process.env.IM_TYPE = "wecom";

	await notifyIssuesOnRelease({
		version: "3.6.8",
		repo: "HexTTX/HexLM",
		platform: "github",
	});

	// Verify that comments were posted on issues #42 and #9
	assert.ok(
		requestedUrls.includes(
			"https://github.com/api/v1/repos/HexTTX/HexLM/issues/42/comments",
		) ||
			requestedUrls.some((url) =>
				url.includes("/repos/HexTTX/HexLM/issues/42/comments"),
			),
	);
	assert.ok(
		requestedUrls.some((url) =>
			url.includes("/repos/HexTTX/HexLM/issues/9/comments"),
		),
	);

	// Verify IM notification was sent
	assert.ok(requestedUrls.some((url) => url.includes("im.example.com")));
	const imRequest = requestBodies.at(-1);
	assert.strictEqual(imRequest.msgtype, "markdown");
	assert.ok(imRequest.markdown.content.includes("Version v3.6.8"));

	// Restore env & cleanup
	process.env.GIT_TOKEN = oldGitToken;
	process.env.IM_WEBHOOK_URL = oldImWebhook;
	if (hasOriginal) {
		fs.writeFileSync(changelogPath, originalContent, "utf8");
	} else {
		fs.unlinkSync(changelogPath);
	}
	global.fetch = originalFetch;

	console.log("✓ Release Notifier Tests Passed");
}

test("notifies resolved issues for a release", async () => {
	await testReleaseNotifier();
});

test("handles release notification guard and recovery paths", async () => {
	const changelogPath = "assets/changelogs.json";
	const log = console.log;
	const warn = console.warn;
	const error = console.error;
	console.log = () => {};
	console.warn = () => {};
	console.error = () => {};
	try {
		let readAttempted = false;
		await notifyIssuesOnRelease({ version: "1.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "", fileSystem: { existsSync: () => true, readFileSync: () => { readAttempted = true; } },
		});
		assert.strictEqual(readAttempted, false);

		const unavailable = {
			existsSync: () => false,
			readFileSync: () => { throw new Error("must not read"); },
		};
		await notifyIssuesOnRelease({ version: "1.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "token", fileSystem: unavailable,
		});

		const noChanges = {
			existsSync: (path) => path === changelogPath,
			readFileSync: () => JSON.stringify([{ version: "1.0.0" }]),
		};
		await notifyIssuesOnRelease({ version: "1.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "token", fileSystem: noChanges,
		});

		const noIssues = {
			existsSync: () => true,
			readFileSync: () => JSON.stringify([{ version: "1.0.0", changes: [{ description: "No issue reference" }] }]),
		};
		await notifyIssuesOnRelease({ version: "1.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "token", fileSystem: noIssues,
		});

		const comments = [];
		const notifications = [];
		const changes = [{ type: "fix", description: "Fix duplicate #7 and #7" }, { type: "feature", description: "Add option #8" }];
		await notifyIssuesOnRelease({ version: "2.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "token",
			imWebhookUrl: "https://im.example.test/release",
			fileSystem: { existsSync: () => true, readFileSync: () => JSON.stringify([{ id: "2.0.0", changes }]) },
			createGitClient: ({ issueNumber }) => ({
				postComment: async () => {
					comments.push(issueNumber);
					if (issueNumber === 7) throw new Error("comment failed");
				},
			}),
			sendImNotification: async (notification) => notifications.push(notification),
		});
		assert.deepStrictEqual(comments, [7, 8]);
		assert.strictEqual(notifications.length, 1);
		assert.match(notifications[0].markdownContent, /#7, #8/);

		await notifyIssuesOnRelease({ version: "2.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "token",
			imWebhookUrl: "https://im.example.test/release",
			fileSystem: { existsSync: () => true, readFileSync: () => JSON.stringify([{ version: "2.0.0", changes }]) },
			createGitClient: () => ({ postComment: async () => {} }),
			sendImNotification: async () => { throw new Error("notification failed"); },
		});

		await notifyIssuesOnRelease({ version: "2.0.0", repo: "HexTTX/HexLM", platform: "forgejo" }, {
			token: "token",
			fileSystem: { existsSync: () => true, readFileSync: () => "invalid-json" },
		});
	} finally {
		console.log = log;
		console.warn = warn;
		console.error = error;
	}
});
