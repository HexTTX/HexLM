// Light-weight Microservice for handling GitHub/Forgejo Webhooks with zero dependencies.
import http from "node:http";
import { parseWebhook, createGitClient } from "./adapter.mjs";
import { triageIssue } from "./triage.mjs";
import { sendImNotification } from "./reporter.mjs";

const PORT = process.env.BOT_PORT || 3000;
const GIT_TOKEN = process.env.GIT_TOKEN; // GitHub token or Forgejo token
const FORGEJO_URL = process.env.FORGEJO_URL; // Required if platform is Forgejo
const IM_WEBHOOK_URL = process.env.IM_WEBHOOK_URL; // Webhook URL for instant alert (WeCom/Feishu/DingTalk)
const IM_TYPE = process.env.IM_TYPE || "raw"; // wecom | feishu | dingtalk | raw

async function handleRequest(req, res) {
	if (req.method !== "POST") {
		res.writeHead(405, { "Content-Type": "application/json" });
		res.end(JSON.stringify({ error: "Method Not Allowed. Use POST." }));
		return;
	}

	let body = "";
	req.on("data", (chunk) => {
		body += chunk;
	});

	req.on("end", async () => {
		try {
			let parsedBody;
			try {
				parsedBody = JSON.parse(body);
			} catch {
				res.writeHead(400, { "Content-Type": "application/json" });
				res.end(JSON.stringify({ error: "Invalid JSON body" }));
				return;
			}

			// Parse and normalize the webhook headers and body
			const eventPayload = parseWebhook(parsedBody, req.headers);
			if (!eventPayload) {
				// Not a new issue event or unsupported source, return 200 OK to prevent webhook retry
				res.writeHead(200, { "Content-Type": "application/json" });
				res.end(JSON.stringify({ message: "Ignored: Not a new issue event." }));
				return;
			}

			console.log(
				`[Issue Bot] Received issue #${eventPayload.issueNumber} on repo ${eventPayload.repo} (${eventPayload.platform})`,
			);

			if (!GIT_TOKEN) {
				console.error(
					"[Issue Bot] GIT_TOKEN is not configured. Cannot proceed with triage execution.",
				);
				res.writeHead(500, { "Content-Type": "application/json" });
				res.end(
					JSON.stringify({
						error: "GIT_TOKEN environment variable not set on bot server.",
					}),
				);
				return;
			}

			// 1. Invoke AI Triage Engine
			const triageResult = await triageIssue(eventPayload);
			console.log(
				`[Issue Bot] Triage completed: Category=${triageResult.category}, ShouldClose=${triageResult.should_close}, Labels=${JSON.stringify(triageResult.labels)}`,
			);

			// 2. Initialize Git Provider Client (GitHub or Forgejo)
			const gitClient = createGitClient({
				platform: eventPayload.platform,
				repo: eventPayload.repo,
				issueNumber: eventPayload.issueNumber,
				token: GIT_TOKEN,
				forgejoUrl: FORGEJO_URL,
			});

			// 3. Post the AI-generated response comment
			if (triageResult.reply) {
				let commentBody = triageResult.reply;

				// Append reproduction draft if available
				if (triageResult.reproduction_draft && triageResult.reproduction_draft.trim().length > 0) {
					commentBody += `\n\n---\n\n### 🛠️ AI-Generated Reproduction Draft / 自动生成的复现草稿\n${triageResult.reproduction_draft}`;
				}

				// Append related commits if available
				if (triageResult.related_commits && triageResult.related_commits.length > 0) {
					commentBody += `\n\n---\n\n### 🔗 Possibly Related Historic Commits / 可能相关的历史提交\n`;
					for (const commit of triageResult.related_commits) {
						commentBody += `- \`${commit}\`\n`;
					}
				}

				await gitClient.postComment(commentBody);
				console.log(
					`[Issue Bot] Comment posted to issue #${eventPayload.issueNumber}`,
				);
			}

			// 4. Set appropriate labels
			if (triageResult.labels && triageResult.labels.length > 0) {
				await gitClient.addLabels(triageResult.labels);
				console.log(
					`[Issue Bot] Applied labels: ${JSON.stringify(triageResult.labels)}`,
				);
			}

			// 5. Close issue if categorized as spam/junk
			if (triageResult.should_close) {
				await gitClient.closeIssue();
				console.log(
					`[Issue Bot] Issue #${eventPayload.issueNumber} has been closed automatically.`,
				);
			}

			// 6. Handle Critical Alerts instantly
			if (triageResult.category === "CRITICAL" && IM_WEBHOOK_URL) {
				const title = `🚨 [HexLM Critical Alert] New Urgent Issue #${eventPayload.issueNumber}`;
				const markdownContent = [
					`**Repo**: ${eventPayload.repo}`,
					`**Author**: @${eventPayload.user}`,
					`**Title**: ${eventPayload.title}`,
					`**Summary**: ${triageResult.summary}`,
					`**DescriptionExcerpt**:`,
					`> ${eventPayload.body ? eventPayload.body.slice(0, 300) : "No description"}`,
				].join("\n\n");

				await sendImNotification({
					webhookUrl: IM_WEBHOOK_URL,
					type: IM_TYPE,
					title,
					markdownContent,
				});
				console.log(
					"[Issue Bot] Instant IM alert dispatched for critical issue.",
				);
			}

			res.writeHead(200, { "Content-Type": "application/json" });
			res.end(JSON.stringify({ success: true, triage: triageResult }));
		} catch (error) {
			console.error("[Issue Bot] Error processing webhook:", error);
			res.writeHead(500, { "Content-Type": "application/json" });
			res.end(
				JSON.stringify({
					error: "Internal processing error",
					message: error.message,
				}),
			);
		}
	});
}

const server = http.createServer(handleRequest);

server.listen(PORT, () => {
	console.log(`====================================================`);
	console.log(`  🤖 HexLM AI Issue Assistant Bot Server is Running`);
	console.log(`  Listening on port: ${PORT}`);
	console.log(`====================================================`);
});
