import { SYSTEM_RULES } from "./rules.mjs";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const DEFAULT_MODEL = "gemini-3.5-flash-extra-low"; // or gpt-4o-mini

function resolveGitExecutable() {
	const configured = process.env.GIT_EXECUTABLE;
	if (configured && path.isAbsolute(configured)) {
		return configured;
	}

	const binaryName = process.platform === "win32" ? "git.exe" : "git";
	const pathDirs = (process.env.PATH || "").split(path.delimiter).filter(Boolean);
	const pathCandidates = pathDirs.map((dir) => path.join(dir, binaryName));
	const platformDefaults =
		process.platform === "win32"
			? [process.env.ProgramW6432, process.env.ProgramFiles]
					.filter(Boolean)
					.map((directory) => path.join(directory, "Git", "cmd", "git.exe"))
			: ["/usr/bin/git", "/usr/local/bin/git"];
	const executable = [...pathCandidates, ...platformDefaults].find((candidate) =>
		fs.existsSync(candidate),
	);
	if (executable) {
		return executable;
	}
	throw new Error(
		"Git executable is not configured or found on PATH.",
	);
}

/**
 * Gets a clean list of recent git commits to assist the AI model in mapping similarity.
 * @returns {string} Recent git commits string
 */
function getRecentCommits() {
	try {
		// Return the last 15 commits with format "hash - message"
		const stdout = execFileSync(
			resolveGitExecutable(),
			["log", "-n", "15", "--oneline"],
			{
				encoding: "utf8",
			},
		);
		return stdout.trim();
	} catch (error) {
		console.warn("Could not retrieve git log context:", error.message);
		return "No recent commit history available.";
	}
}

/**
 * Triages an incoming issue from GitHub or Forgejo.
 *
 * @param {Object} params
 * @param {string} params.title - The issue title
 * @param {string} params.body - The issue body description
 * @param {string} params.user - The username of the issue creator
 * @param {string} params.repo - The repository full name (e.g. HexTTX/HexLM)
 * @param {string} params.platform - The platform: 'github' or 'forgejo'
 * @returns {Promise<Object>} The parsed LLM response following the JSON schema
 */
export async function triageIssue(
	{ title, body, user, repo, platform },
	dependencies = {},
) {
	const apiKey = dependencies.apiKey ?? process.env.CPA_API_KEY ?? process.env.OPENAI_API_KEY;
	const baseUrl = dependencies.baseUrl ?? process.env.CPA_BASE_URL ?? process.env.OPENAI_BASE_URL;
	const model = dependencies.model ?? process.env.CPA_MODEL ?? process.env.OPENAI_MODEL ?? DEFAULT_MODEL;
	const fetchFn = dependencies.fetch ?? fetch;
	const recentCommits = dependencies.getRecentCommits ?? getRecentCommits;

	if (!apiKey) {
		throw new Error(
			"Missing API Key. Please set CPA_API_KEY or OPENAI_API_KEY environment variable.",
		);
	}

	if (!baseUrl) {
		throw new Error(
			"Missing CPA base URL. Please set CPA_BASE_URL or OPENAI_BASE_URL environment variable.",
		);
	}

	const commitsContext = recentCommits();

	const issuePrompt = `
Recent Git Commits for reference (hash - message):
"""
${commitsContext}
"""

Incoming Issue Details:
- Platform: ${platform}
- Repository: ${repo}
- Author: ${user}
- Title: ${title}
- Body:
"""
${body || ""}
"""
`;

	try {
		const response = await fetchFn(
			`${baseUrl.replace(/\/$/, "")}/chat/completions`,
			{
				method: "POST",
				headers: {
					"Content-Type": "application/json",
					Authorization: `Bearer ${apiKey}`,
				},
				body: JSON.stringify({
					model: model,
					messages: [
						{ role: "system", content: SYSTEM_RULES },
						{ role: "user", content: issuePrompt },
					],
					temperature: 0.1,
					response_format: { type: "json_object" },
				}),
			},
		);

		if (!response.ok) {
			const errorText = await response.text();
			throw new Error(
				`CPA API returned status ${response.status}: ${errorText}`,
			);
		}

		const data = await response.json();
		const messageContent = data.choices?.[0]?.message?.content;
		if (!messageContent) {
			throw new Error("Empty message content returned from CPA API.");
		}

		// Parse the JSON object from the model
		try {
			const result = JSON.parse(messageContent.trim());
			return result;
		} catch (parseError) {
			console.error("Failed to parse JSON response from LLM:", messageContent);
			throw new Error(`LLM output was not valid JSON: ${parseError.message}`);
		}
	} catch (error) {
		console.error("Error during issue triage:", error);
		// Return a fallback object indicating triage failure so that the caller can handle gracefully
		return {
			category: "NORMAL",
			labels: ["needs-triage"],
			reply:
				"Hello! Thank you for the feedback. Our automated assistant encountered a temporary processing error. The maintainer team will review your report shortly.",
			should_close: false,
			confidence: 0.0,
			summary: `Failed to process issue "${title}" due to API error: ${error.message}`,
			reproduction_draft: "",
			related_commits: [],
		};
	}
}
