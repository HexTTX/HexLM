import assert from "node:assert";
import fs from "node:fs";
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

try {
	await testReleaseNotifier();
	console.log("\n✓ All Release Notifier Unit Tests Passed!");
} catch (error) {
	console.error("Test failed:", error);
	process.exit(1);
}
