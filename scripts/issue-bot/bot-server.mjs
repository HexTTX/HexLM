// Light-weight Microservice for handling GitHub/Forgejo Webhooks with zero dependencies.
import crypto from "node:crypto";
import http from "node:http";
import { parseWebhook, createGitClient } from "./adapter.mjs";
import { triageIssue } from "./triage.mjs";
import { sendImNotification } from "./reporter.mjs";

const PORT = process.env.BOT_PORT || 3000;
const GIT_TOKEN = process.env.GIT_TOKEN; // GitHub token or Forgejo token
const FORGEJO_URL = process.env.FORGEJO_URL; // Required if platform is Forgejo
const IM_WEBHOOK_URL = process.env.IM_WEBHOOK_URL; // Webhook URL for instant alert (WeCom/Feishu/DingTalk)
const IM_TYPE = process.env.IM_TYPE || "raw"; // wecom | feishu | dingtalk | raw
const WEBHOOK_SECRET = process.env.WEBHOOK_SECRET; // Optional HMAC-SHA256 secret for webhook verification
const DEFAULT_MAX_BODY_BYTES = 1024 * 1024; // 1 MiB

function writeJSON(res, status, body) {
	res.writeHead(status, { "Content-Type": "application/json" });
	res.end(JSON.stringify(body));
}

function buildIssueComment(triageResult) {
	const sections = [triageResult.reply];
	if (triageResult.reproduction_draft?.trim()) {
		sections.push(
			`### 🛠️ AI-Generated Reproduction Draft / 自动生成的复现草稿\n${triageResult.reproduction_draft}`,
		);
	}
	if (triageResult.related_commits?.length) {
		const commits = triageResult.related_commits.map(
			(commit) => `- \`${commit}\``,
		);
		sections.push(
			`### 🔗 Possibly Related Historic Commits / 可能相关的历史提交\n${commits.join("\n")}`,
		);
	}
	return sections.join("\n\n---\n\n");
}

async function applyTriageResult(eventPayload, triageResult, dependencies) {
	const gitClient = dependencies.createGitClient({
		platform: eventPayload.platform,
		repo: eventPayload.repo,
		issueNumber: eventPayload.issueNumber,
		token: dependencies.gitToken,
		forgejoUrl: FORGEJO_URL,
	});
	if (
		typeof triageResult.sanitized_body === "string" &&
		triageResult.sanitized_body.length > 0 &&
		triageResult.sanitized_body !== (eventPayload.body ?? "") &&
		typeof gitClient.updateBody === "function"
	) {
		await gitClient.updateBody(triageResult.sanitized_body);
		console.log(
			`[Issue Bot] Redacted sensitive data in issue #${eventPayload.issueNumber}`,
		);
	}
	if (triageResult.reply) {
		await gitClient.postComment(buildIssueComment(triageResult));
		console.log(
			`[Issue Bot] Comment posted to issue #${eventPayload.issueNumber}`,
		);
	}
	if (triageResult.labels?.length) {
		await gitClient.addLabels(triageResult.labels);
		console.log(
			`[Issue Bot] Applied labels: ${JSON.stringify(triageResult.labels)}`,
		);
	}
	if (triageResult.should_close) {
		await gitClient.closeIssue();
		console.log(
			`[Issue Bot] Issue #${eventPayload.issueNumber} has been closed automatically.`,
		);
	}
}

async function notifyCriticalIssue(eventPayload, triageResult, dependencies) {
	if (triageResult.category !== "CRITICAL" || !dependencies.imWebhookUrl) {
		return;
	}
	const title = `🚨 [HexLM Critical Alert] New Urgent Issue #${eventPayload.issueNumber}`;
	const bodyExcerpt =
		(typeof triageResult.sanitized_body === "string" && triageResult.sanitized_body.length > 0
			? triageResult.sanitized_body
			: eventPayload.body)?.slice(0, 300) || "No description";
	const markdownContent = [
		`**Repo**: ${eventPayload.repo}`,
		`**Author**: @${eventPayload.user}`,
		`**Title**: ${eventPayload.title}`,
		`**Summary**: ${triageResult.summary}`,
		"**DescriptionExcerpt**:",
		`> ${bodyExcerpt}`,
	].join("\n\n");
	await dependencies.sendImNotification({
		webhookUrl: dependencies.imWebhookUrl,
		type: dependencies.imType,
		title,
		markdownContent,
	});
	console.log("[Issue Bot] Instant IM alert dispatched for critical issue.");
}

function verifyWebhookSignature(rawBody, headers, secret) {
	if (!secret) {
		return true;
	}
	const signatureHeader =
		headers["x-hub-signature-256"] ||
		headers["x-gitea-signature"] ||
		headers["x-forgejo-signature"];
	if (typeof signatureHeader !== "string" || !signatureHeader.trim()) {
		return false;
	}
	const providedHex = signatureHeader.trim().replace(/^sha256=/i, "");
	if (!/^[0-9a-f]{64}$/i.test(providedHex)) {
		return false;
	}
	const expectedHex = crypto
		.createHmac("sha256", secret)
		.update(rawBody, "utf8")
		.digest("hex");
	return crypto.timingSafeEqual(
		Buffer.from(providedHex, "hex"),
		Buffer.from(expectedHex, "hex"),
	);
}

async function processWebhook(body, headers, dependencies) {
	if (!verifyWebhookSignature(body, headers, dependencies.webhookSecret)) {
		return { status: 401, body: { error: "Invalid webhook signature" } };
	}
	let parsedBody;
	try {
		parsedBody = JSON.parse(body);
	} catch {
		return { status: 400, body: { error: "Invalid JSON body" } };
	}
	const eventPayload = dependencies.parseWebhook(parsedBody, headers);
	if (!eventPayload) {
		return {
			status: 200,
			body: { message: "Ignored: Not a new issue event." },
		};
	}
	if (!dependencies.gitToken) {
		console.error(
			"[Issue Bot] GIT_TOKEN is not configured. Cannot proceed with triage execution.",
		);
		return {
			status: 500,
			body: { error: "GIT_TOKEN environment variable not set on bot server." },
		};
	}
	console.log(
		`[Issue Bot] Received issue #${eventPayload.issueNumber} on repo ${eventPayload.repo} (${eventPayload.platform})`,
	);
	const triageResult = await dependencies.triageIssue(eventPayload);
	console.log(
		`[Issue Bot] Triage completed: Category=${triageResult.category}, ShouldClose=${triageResult.should_close}, Labels=${JSON.stringify(triageResult.labels)}`,
	);
	await applyTriageResult(eventPayload, triageResult, dependencies);
	await notifyCriticalIssue(eventPayload, triageResult, dependencies);
	return { status: 200, body: { success: true, triage: triageResult } };
}

function defaultDependencies() {
	return {
		createGitClient,
		parseWebhook,
		triageIssue,
		sendImNotification,
		gitToken: GIT_TOKEN,
		imWebhookUrl: IM_WEBHOOK_URL,
		imType: IM_TYPE,
		webhookSecret: WEBHOOK_SECRET,
		maxBodyBytes: DEFAULT_MAX_BODY_BYTES,
	};
}

function handleRequest(req, res, dependencies) {
	if (req.method !== "POST") {
		writeJSON(res, 405, { error: "Method Not Allowed. Use POST." });
		return;
	}
	const maxBodyBytes = dependencies.maxBodyBytes ?? DEFAULT_MAX_BODY_BYTES;
	const chunks = [];
	let totalBytes = 0;
	let tooLarge = false;
	req.on("data", (chunk) => {
		if (tooLarge) {
			return;
		}
		totalBytes += chunk.length;
		if (totalBytes > maxBodyBytes) {
			tooLarge = true;
			writeJSON(res, 413, { error: "Request body too large" });
			req.resume();
			return;
		}
		chunks.push(chunk);
	});
	req.on("end", async () => {
		if (tooLarge) {
			return;
		}
		try {
			const body = Buffer.concat(chunks).toString("utf8");
			const result = await processWebhook(body, req.headers, dependencies);
			writeJSON(res, result.status, result.body);
		} catch (error) {
			console.error("[Issue Bot] Error processing webhook:", error);
			writeJSON(res, 500, {
				error: "Internal processing error",
				message: error.message,
			});
		}
	});
}

export function createWebhookServer(dependencies = {}) {
	const resolvedDependencies = { ...defaultDependencies(), ...dependencies };
	return http.createServer((req, res) => handleRequest(req, res, resolvedDependencies));
}

function isEntrypoint() {
	return process.argv[1]?.endsWith("bot-server.mjs");
}

if (isEntrypoint()) {
	const server = createWebhookServer();
	server.listen(PORT, () => {
		console.log(`====================================================`);
		console.log(`  🤖 HexLM AI Issue Assistant Bot Server is Running`);
		console.log(`  Listening on port: ${PORT}`);
		console.log(`====================================================`);
	});
}
