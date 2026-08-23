// Universal Git Provider API Client for GitHub and Forgejo

/**
 * Sends API requests to GitHub or Forgejo.
 *
 * @param {Object} params
 * @param {string} params.platform - 'github' or 'forgejo'
 * @param {string} params.repo - Repo path (e.g. HexTTX/HexLM)
 * @param {number} params.issueNumber - Issue number
 * @param {string} params.token - Auth token
 * @param {string} [params.forgejoUrl] - Forgejo base URL (e.g. https://forgejo.example.com, or FORGEJO_URL env)
 * @returns {Object} Helper methods to comment, label, and close
 */
export function createGitClient({
	platform,
	repo,
	issueNumber,
	token,
	forgejoUrl,
}) {
	const isGitHub = platform.toLowerCase() === "github";

	// Resolve base URL
	let baseUrl = "https://api.github.com";
	if (!isGitHub) {
		if (!forgejoUrl) {
			throw new Error("forgejoUrl is required when platform is 'forgejo'");
		}
		baseUrl = `${forgejoUrl.replace(/\/$/, "")}/api/v1`;
	}

	// Resolve headers
	const headers = {
		"Content-Type": "application/json",
		"User-Agent": "hexlm-issue-bot",
	};

	if (isGitHub) {
		headers["Authorization"] = `Bearer ${token}`;
		headers["Accept"] = "application/vnd.github+json";
	} else {
		// Forgejo accepts both 'token <token>' and 'Bearer <token>'
		headers["Authorization"] = `token ${token}`;
		headers["Accept"] = "application/json";
	}

	const issueUrl = `${baseUrl}/repos/${repo}/issues/${issueNumber}`;

	return {
		/**
		 * Posts a comment on the issue.
		 */
		async postComment(body) {
			const response = await fetch(`${issueUrl}/comments`, {
				method: "POST",
				headers,
				body: JSON.stringify({ body }),
			});
			if (!response.ok) {
				const errText = await response.text();
				throw new Error(
					`Failed to post comment. Status: ${response.status}. Details: ${errText}`,
				);
			}
			return response.json();
		},

		/**
		 * Edits the issue description (e.g. to sanitize content).
		 */
		async updateBody(newBody) {
			const response = await fetch(issueUrl, {
				method: "PATCH",
				headers,
				body: JSON.stringify({ body: newBody }),
			});
			if (!response.ok) {
				const errText = await response.text();
				throw new Error(
					`Failed to update issue body. Status: ${response.status}. Details: ${errText}`,
				);
			}
			return response.json();
		},

		/**
		 * Adds labels to the issue.
		 * @param {string[]} labels
		 */
		async addLabels(labels) {
			if (!labels || labels.length === 0) return;
			const response = await fetch(`${issueUrl}/labels`, {
				method: "POST",
				headers,
				body: JSON.stringify({ labels }),
			});
			if (!response.ok) {
				const errText = await response.text();
				throw new Error(
					`Failed to add labels. Status: ${response.status}. Details: ${errText}`,
				);
			}
			return response.json();
		},

		/**
		 * Closes the issue.
		 */
		async closeIssue() {
			const response = await fetch(issueUrl, {
				method: "PATCH",
				headers,
				body: JSON.stringify({ state: "closed" }),
			});
			if (!response.ok) {
				const errText = await response.text();
				throw new Error(
					`Failed to close issue. Status: ${response.status}. Details: ${errText}`,
				);
			}
			return response.json();
		},
	};
}

/**
 * Parses incoming webhook payload from GitHub or Forgejo into a unified format.
 *
 * @param {Object} body - Webhook request body JSON
 * @param {Object} headers - HTTP request headers
 * @returns {Object|null} Unified payload or null if not a new issue event
 */
export function parseWebhook(body, headers) {
	// 1. Detect platform based on request headers
	const isGitHub = headers["x-github-event"] !== undefined;
	const isForgejo =
		headers["x-gitea-event"] !== undefined ||
		headers["x-forgejo-event"] !== undefined;

	if (!isGitHub && !isForgejo) {
		return null; // Unsupported webhook source
	}

	const eventName =
		headers["x-github-event"] ||
		headers["x-gitea-event"] ||
		headers["x-forgejo-event"];

	// We only care about issue creation
	if (eventName !== "issues") {
		return null;
	}

	// Gitea / Forgejo and GitHub both send "opened" action for new issues
	const action = body.action;
	if (action !== "opened") {
		return null;
	}

	const issue = body.issue;
	const repository = body.repository;

	if (!issue || !repository) {
		return null;
	}

	return {
		platform: isGitHub ? "github" : "forgejo",
		repo: repository.full_name,
		issueNumber: issue.number,
		title: issue.title,
		body: issue.body,
		user: issue.user?.login || "anonymous",
	};
}
