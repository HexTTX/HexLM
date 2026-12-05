// Issue Bot Post-Release Notification and Cleanup Tool
import { sendImNotification } from "./reporter.mjs";
import { createGitClient } from "./adapter.mjs";
import fs from "node:fs";

const GIT_TOKEN = process.env.GIT_TOKEN;
const FORGEJO_URL = process.env.FORGEJO_URL;
const IM_WEBHOOK_URL = process.env.IM_WEBHOOK_URL;
const IM_TYPE = process.env.IM_TYPE || "raw";

/**
 * Parses the release notes or changelogs to find closed/resolved issues and posts comments on them.
 * This runs after a new release is successfully packaged.
 *
 * @param {Object} params
 * @param {string} params.version - The new release version (e.g. 3.6.8)
 * @param {string} params.repo - Repository (e.g. HexTTX/HexLM)
 * @param {string} params.platform - 'github' | 'forgejo'
 */
export async function notifyIssuesOnRelease({ version, repo, platform }, dependencies = {}) {
	const token = dependencies.token ?? process.env.GIT_TOKEN ?? GIT_TOKEN;
	const forgejoUrl = dependencies.forgejoUrl ?? process.env.FORGEJO_URL ?? FORGEJO_URL;
	const imWebhookUrl = dependencies.imWebhookUrl ?? process.env.IM_WEBHOOK_URL ?? IM_WEBHOOK_URL;
	const imType = dependencies.imType ?? process.env.IM_TYPE ?? IM_TYPE ?? "raw";
	const fileSystem = dependencies.fileSystem ?? fs;
	const changelogPath = dependencies.changelogPath ?? "assets/changelogs.json";
	const gitClientFactory = dependencies.createGitClient ?? createGitClient;
	const notify = dependencies.sendImNotification ?? sendImNotification;

	if (!token) {
		console.error(
			"[Release Notifier] GIT_TOKEN is not configured. Skipping issue post-release notification.",
		);
		return;
	}

	if (!fileSystem.existsSync(changelogPath)) {
		console.warn(`[Release Notifier] ${changelogPath} not found. Skipping.`);
		return;
	}

	try {
		const entries = JSON.parse(fileSystem.readFileSync(changelogPath, "utf8"));
		const release = entries.find(
			(entry) => entry.version === version || entry.id === version,
		);
		if (!release?.changes) {
			console.log(
				`[Release Notifier] No recorded changes for version ${version} in changelogs.`,
			);
			return;
		}

		// Scan for issue numbers in change descriptions (e.g., "Fix auth bypass (#42)")
		const issueNumbers = [];
		const issuePattern = /#(\d+)/g;

		for (const change of release.changes) {
			const desc = change.desc ?? change.description ?? "";
			let match;
			// Reset regex index
			issuePattern.lastIndex = 0;
			while ((match = issuePattern.exec(desc)) !== null) {
				const num = Number.parseInt(match[1], 10);
				if (!issueNumbers.includes(num)) {
					issueNumbers.push(num);
				}
			}
		}

		if (issueNumbers.length === 0) {
			console.log(
				`[Release Notifier] No referenced issues found in release ${version} change log.`,
			);
			return;
		}

		console.log(
			`[Release Notifier] Found ${issueNumbers.length} resolved issues in release ${version}: ${issueNumbers.join(", ")}`,
		);

		for (const issueNumber of issueNumbers) {
			try {
				const gitClient = gitClientFactory({
					platform,
					repo,
					issueNumber,
					token: token,
					forgejoUrl: forgejoUrl,
				});

				const commentBody = `🎉 **Release Notification / 版本发布通知**

Hello! We have successfully released **v${version}**, which contains the fix/improvement for this issue.
Please upgrade to **v${version}** to verify and enjoy the update!

---
*🌐 中文翻译：*
你好！我们已经成功发布了 **v${version}** 版本，其中包含了对本 Issue 的修复/优化。欢迎升级至 **v${version}** 体验与验证！`;

				await gitClient.postComment(commentBody);
				console.log(
					`[Release Notifier] Successfully posted release comment to issue #${issueNumber}`,
				);
			} catch (err) {
				console.error(
					`[Release Notifier] Failed to notify issue #${issueNumber}:`,
					err.message,
				);
			}
		}

		// Send IM Broadcast Group Notification
		if (imWebhookUrl) {
			const title = `🚀 [HexLM Release] Version v${version} Shipped!`;
			const resolvedIssues = issueNumbers
				.map((number) => `#${number}`)
				.join(", ");
			const highlights = release.changes
				.slice(0, 5)
				.map(
					(change) =>
						`- [${change.type.toUpperCase()}] ${change.desc ?? change.description ?? ""}`,
				);
			const markdownContent = [
				`**Version**: v${version}`,
				`**Resolved Issues**: ${resolvedIssues}`,
				`**Highlights**:`,
				...highlights,
			].join("\n\n");

			await notify({
				webhookUrl: imWebhookUrl,
				type: imType,
				title,
				markdownContent,
			});
			console.log("[Release Notifier] Sent IM release broadcast notification.");
		}
	} catch (error) {
		console.error(
			"[Release Notifier] Error during post-release notifications:",
			error,
		);
	}
}

// Support running directly via CLI
if (process.argv[1]?.endsWith("release-notifier.mjs")) {
	const version = process.argv[2] || process.env.VERSION;
	const repo = process.env.REPO || "HexTTX/HexLM";
	const platform = process.env.PLATFORM || "forgejo";

	if (!version) {
		console.error(
			"Usage: node scripts/issue-bot/release-notifier.mjs <version>",
		);
		process.exit(1);
	}

	try {
		await notifyIssuesOnRelease({ version, repo, platform });
		console.log("[Release Notifier] Finished.");
	} catch (error) {
		console.error(error);
		process.exit(1);
	}
}
