// Notification and Scheduled Summary Reporter for Issue Bot

/**
 * Sends a notification message to an IM webhook (WeCom, DingTalk, Feishu, etc.).
 *
 * @param {Object} params
 * @param {string} params.webhookUrl - The full webhook URL (e.g. from WeCom/Feishu)
 * @param {string} params.type - Webhook type: 'wecom' | 'dingtalk' | 'feishu' | 'raw'
 * @param {string} params.title - Title of the message
 * @param {string} params.markdownContent - Markdown body of the message
 */
export async function sendImNotification({
	webhookUrl,
	type = "raw",
	title,
	markdownContent,
}) {
	if (!webhookUrl) {
		console.warn("IM webhook url not provided. Skipping notification.");
		return;
	}

	let body = {};
	const lowerType = type.toLowerCase();

	if (lowerType === "wecom") {
		body = {
			msgtype: "markdown",
			markdown: {
				content: `### ${title}\n\n${markdownContent}`,
			},
		};
	} else if (lowerType === "dingtalk") {
		body = {
			msgtype: "markdown",
			markdown: {
				title: title,
				text: `### ${title}\n\n${markdownContent}`,
			},
		};
	} else if (lowerType === "feishu") {
		body = {
			msg_type: "interactive",
			card: {
				header: {
					title: {
						tag: "plain_text",
						content: title,
					},
					template: "red",
				},
				elements: [
					{
						tag: "markdown",
						content: markdownContent,
					},
				],
			},
		};
	} else {
		// Raw plain text or generic markdown structure
		body = {
			title,
			content: markdownContent,
		};
	}

	try {
		const response = await fetch(webhookUrl, {
			method: "POST",
			headers: {
				"Content-Type": "application/json",
			},
			body: JSON.stringify(body),
		});

		if (!response.ok) {
			const errText = await response.text();
			console.error(
				`IM Webhook returned status ${response.status}: ${errText}`,
			);
		}
	} catch (error) {
		console.error("Failed to send IM webhook notification:", error);
	}
}

/**
 * Generates a compiled markdown requirements and bug summary report from a list of triaged issues.
 *
 * @param {Object[]} issues - Array of issue objects: { number, title, category, summary, user, url }
 * @param {string} cpaApiKey - CPA/OpenAI API key
 * @param {string} [cpaBaseUrl] - CPA base URL
 * @param {string} [cpaModel] - CPA model name
 * @returns {Promise<string>} Markdown report
 */
export async function generateDigestReport(
	issues,
	cpaApiKey,
	cpaBaseUrl = process.env.CPA_BASE_URL ?? "",
	cpaModel = "gemini-3.5-flash-extra-low",
) {
	if (!issues || issues.length === 0) {
		return "### 📋 HexLM Daily Issue Digest\n\nNo new issues reported in this period. Great job! 🚀";
	}

	if (!cpaBaseUrl) {
		throw new Error(
			"Missing CPA base URL. Please set CPA_BASE_URL environment variable or pass cpaBaseUrl.",
		);
	}

	const issuesListText = issues
		.map((issue) => {
			const issueURL = issue.url || `#${issue.number}`;
			const summary = issue.summary || "No summary available.";
			return `- [#${issue.number}](${issueURL}) by @${issue.user}: [${issue.category}] ${issue.title}\n  Summary: ${summary}`;
		})
		.join("\n");

	const prompt = `
You are a Lead Product Manager and Technical Director.
Below is a list of newly triaged issues for the "HexLM" project.
Please analyze them and compile a highly structured, readable, and actionable Markdown Digest Report.

### Guidelines:
1. Group issues into categories:
   - 🚨 Critical Alarms / Security Risks (High Priority)
   - 🐛 Bug Fix Tasks
   - 💡 Feature Proposals & Improvements
2. For each category:
   - Summarize the issues collectively.
   - For each issue, list its number, title, author, and suggest a clear next-step task or requirement breakdown.
3. Recommend a priority order for the developer to work on next.
4. Keep the tone professional, concise, and developer-friendly. Avoid fluff.

---
Incoming Issues:
${issuesListText}
`;

	try {
		const response = await fetch(
			`${cpaBaseUrl.replace(/\/$/, "")}/chat/completions`,
			{
				method: "POST",
				headers: {
					"Content-Type": "application/json",
					Authorization: `Bearer ${cpaApiKey}`,
				},
				body: JSON.stringify({
					model: cpaModel,
					messages: [
						{
							role: "system",
							content:
								"You compile developers' issue digests into structured project task backlogs.",
						},
						{ role: "user", content: prompt },
					],
					temperature: 0.2,
				}),
			},
		);

		if (!response.ok) {
			const errText = await response.text();
			throw new Error(`CPA API returned status ${response.status}: ${errText}`);
		}

		const data = await response.json();
		const digestContent = data.choices?.[0]?.message?.content;
		if (!digestContent) {
			throw new Error("Empty content returned for digest report.");
		}
		return digestContent.trim();
	} catch (error) {
		console.error("Failed to generate AI digest report:", error);
		// Fallback simple markdown generation
		return [
			"### 📋 HexLM Daily Issue Digest (Fallback Report)",
			"An error occurred while compiling the AI digest, here is the raw issue list:",
			"",
			...issues.map(
				(i) => `- [#${i.number}] ${i.title} (${i.category}) - ${i.summary}`,
			),
		].join("\n");
	}
}
