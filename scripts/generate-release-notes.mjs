import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const repo =
	process.env.RELEASE_REPOSITORY ||
	process.env.GITHUB_REPOSITORY ||
	"HexTTX/HexLM";
const releaseHostUrl = normalizeBaseUrl(
	process.env.RELEASE_HOST_URL ||
		process.env.GITHUB_SERVER_URL ||
		"https://github.com",
);
const gitExecutable = resolveGitExecutable();
// The Gitea release ships the server only; it sets RELEASE_INCLUDE_SDKS=false.
const includeSdks = process.env.RELEASE_INCLUDE_SDKS !== "false";
const sdkLanguages = [
	["go", "Go"],
	["cpp", "C++"],
	["csharp", "C#"],
	["python", "Python"],
];

function main() {
	const version = normalizeVersion(
		process.argv[2] || process.env.VERSION || process.env.GITHUB_REF_NAME || "",
	);
	const tag = process.env.RELEASE_TAG || `v${version}`;
	const releaseCommit =
		process.env.RELEASE_COMMIT || process.env.GITHUB_SHA || resolveGitSha();
	const previousTag =
		process.env.RELEASE_PREVIOUS_TAG || resolvePreviousTag(tag);
	const outputPath =
		process.env.RELEASE_NOTES_OUTPUT || path.join("dist", "RELEASE_NOTES.md");

	if (!version) {
		fail("Usage: node scripts/generate-release-notes.mjs <X.Y.Z>");
	}

	const release = findRelease(version);
	const curated = readCuratedReleaseNotes(version);
	if (!curated) {
		console.warn(
			`Warning: docs/releases/v${version}.md not found. Falling back to assets/changelogs.json; official releases should include an English release draft.`,
		);
	}
	const body = [
		`# HexLM v${version}`,
		"",
		buildSummary(release),
		"",
		buildReleaseMetadata(version, tag, releaseCommit, previousTag),
		"",
		buildDownloadSection(version, tag, includeSdks ? readSdkVersion() : ""),
		"",
		buildHighlights(curated, release),
		"",
		buildWhatsChanged(curated, release),
		"",
		buildUpgradeNotes(curated),
		"",
		buildVerifySection(version),
		"",
	].join("\n");

	fs.mkdirSync(path.dirname(outputPath), { recursive: true });
	fs.writeFileSync(outputPath, body, "utf8");
	console.log(`Generated ${outputPath}`);
}

if (
	process.argv[1] &&
	path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
	main();
}

function normalizeVersion(value) {
	return String(value || "")
		.trim()
		.replace(/^refs\/tags\//, "")
		.replace(/^v/, "");
}

function fail(message) {
	console.error(message);
	process.exit(1);
}

function resolveGitSha() {
	try {
		return execFileSync(gitExecutable, ["rev-parse", "HEAD"], {
			encoding: "utf8",
			stdio: ["ignore", "pipe", "ignore"],
		}).trim();
	} catch {
		return "";
	}
}

function resolvePreviousTag(releaseTag) {
	try {
		return execFileSync(
			gitExecutable,
			["describe", "--tags", "--abbrev=0", `${releaseTag}^`],
			{
				encoding: "utf8",
				stdio: ["ignore", "pipe", "ignore"],
			},
		).trim();
	} catch {
		return "";
	}
}

export function resolveGitExecutable() {
	const configured = process.env.GIT_EXECUTABLE;
	if (configured && path.isAbsolute(configured)) {
		return configured;
	}
	const binaryName = process.platform === "win32" ? "git.exe" : "git";
	const pathDirs = (process.env.PATH || "").split(path.delimiter).filter(Boolean);
	const pathCandidates = pathDirs.map((dir) => path.join(dir, binaryName));
	const defaults =
		process.platform === "win32"
			? [
					...[process.env.ProgramW6432, process.env.ProgramFiles]
						.filter(Boolean)
						.map((dir) => path.join(dir, "Git", "cmd", "git.exe")),
					String.raw`C:\Program Files\Git\cmd\git.exe`,
				]
			: ["/usr/bin/git", "/usr/local/bin/git"];
	const found = [...pathCandidates, ...defaults].find((candidate) =>
		fs.existsSync(candidate),
	);
	return found || defaults[defaults.length - 1];
}

function findRelease(targetVersion) {
	const changelogPath = "assets/changelogs.json";
	if (!fs.existsSync(changelogPath)) {
		return null;
	}
	try {
		const entries = JSON.parse(fs.readFileSync(changelogPath, "utf8"));
		return (
			entries.find(
				(entry) =>
					entry.version === targetVersion || entry.id === targetVersion,
			) || null
		);
	} catch {
		return null;
	}
}

function readCuratedReleaseNotes(targetVersion) {
	const filePath = path.join("docs", "releases", `v${targetVersion}.md`);
	if (!fs.existsSync(filePath)) {
		return null;
	}
	return fs.readFileSync(filePath, "utf8").trim();
}

function buildSummary(release) {
	if (!release?.changes?.length) {
		return "HexLM release package with server binaries, default configuration template, bundled assets, and checksum verification.";
	}

	const types = new Set(release.changes.map((item) => item.type));
	const focus = [];
	if (types.has("feature")) focus.push("new user-facing capabilities");
	if (types.has("security")) focus.push("security hardening");
	if (types.has("fix")) focus.push("reliability fixes");
	if (types.has("improve")) focus.push("operational polish");
	if (types.has("breaking")) focus.push("upgrade-sensitive changes");

	return `This release focuses on ${joinEnglishList(focus.slice(0, 4)) || "HexLM stability and deployment readiness"}.`;
}

function buildReleaseMetadata(
	targetVersion,
	releaseTag,
	commitSha,
	previousReleaseTag,
) {
	const baseReleaseUrl = `${releaseHostUrl}/${repo}/releases/download/${releaseTag}`;
	const normalizedSha = normalizeCommitSha(commitSha);
	const shortSha = normalizedSha ? normalizedSha.slice(0, 7) : "";
	const commitValue = normalizedSha
		? `[\`${shortSha}\`](${releaseHostUrl}/${repo}/commit/${normalizedSha})`
		: "Provided by the GitHub release target";
	const changelogValue = previousReleaseTag
		? `[${previousReleaseTag}...${releaseTag}](${releaseHostUrl}/${repo}/compare/${previousReleaseTag}...${releaseTag})`
		: "GitHub appends generated commit notes below when available";

	return [
		"## 📋 Release Metadata",
		"",
		"| Item | Link |",
		"| :--- | :--- |",
		`| Release tag | [${releaseTag}](${releaseHostUrl}/${repo}/releases/tag/${releaseTag}) |`,
		`| Release commit | ${commitValue} |`,
		`| Full changelog | ${changelogValue} |`,
		`| Checksums | [SHA256SUMS.txt](${baseReleaseUrl}/SHA256SUMS.txt) |`,
		`| Windows package | [hexlm_${targetVersion}_windows_amd64.zip](${baseReleaseUrl}/hexlm_${targetVersion}_windows_amd64.zip) |`,
	].join("\n");
}

function normalizeCommitSha(value) {
	const trimmed = String(value || "").trim();
	return /^[0-9a-f]{7,40}$/i.test(trimmed) ? trimmed : "";
}

export function normalizeBaseUrl(value) {
	let normalized = String(value || "https://github.com").trim();
	while (normalized.endsWith("/")) {
		normalized = normalized.slice(0, -1);
	}
	return normalized;
}

// The four SDKs share one version (sdk/package.py refuses to pack otherwise); the Go SDK's
// declaration stands for all of them.
function readSdkVersion() {
	const source = path.join("sdk", "go", "hexlm", "config.go");
	let text;
	try {
		text = fs.readFileSync(source, "utf8");
	} catch {
		fail(`${source} not found; set RELEASE_INCLUDE_SDKS=false for a release without SDKs`);
	}
	const match = text.match(/^const Version = "([^"]+)"$/m);
	if (!match) {
		fail(`${source} declares no SDK version`);
	}
	return match[1];
}

function buildDownloadSection(targetVersion, releaseTag, sdkVersion) {
	const baseUrl = `${releaseHostUrl}/${repo}/releases/download/${releaseTag}`;
	const assets = {
		windows: `hexlm_${targetVersion}_windows_amd64.zip`,
		linuxAmd64: `hexlm_${targetVersion}_linux_amd64.tar.gz`,
		linuxArm64: `hexlm_${targetVersion}_linux_arm64.tar.gz`,
		macAmd64: `hexlm_${targetVersion}_darwin_amd64.tar.gz`,
		macArm64: `hexlm_${targetVersion}_darwin_arm64.tar.gz`,
		sums: "SHA256SUMS.txt",
	};

	const windowsBadge = badge(
		"ZIP x64",
		"0078D6",
		"windows",
		`${baseUrl}/${assets.windows}`,
	);
	const linuxAmd64Badge = badge(
		"tar.gz x64",
		"FCC624",
		"linux",
		`${baseUrl}/${assets.linuxAmd64}`,
	);
	const linuxArm64Badge = badge(
		"tar.gz arm64",
		"FCC624",
		"linux",
		`${baseUrl}/${assets.linuxArm64}`,
	);
	const macAmd64Badge = badge(
		"tar.gz Intel",
		"000000",
		"apple",
		`${baseUrl}/${assets.macAmd64}`,
	);
	const macArm64Badge = badge(
		"tar.gz Apple Silicon",
		"000000",
		"apple",
		`${baseUrl}/${assets.macArm64}`,
	);

	return [
		"## 📦 Download based on your OS",
		"",
		"| OS | Download |",
		"| :--- | :--- |",
		`| **Windows** | ${windowsBadge} |`,
		`| **Linux** | ${linuxAmd64Badge} ${linuxArm64Badge} |`,
		`| **macOS** | ${macAmd64Badge} ${macArm64Badge} |`,
		`| **Checksums** | [SHA256SUMS.txt](${baseUrl}/${assets.sums}) |`,
		...(sdkVersion
			? [
					`| **SDKs ${sdkVersion}** | ${sdkLanguages
						.map(
							([id, name]) =>
								`[${name}](${baseUrl}/hexlm-sdk-${id}-${sdkVersion}.zip)`,
						)
						.join(" · ")} |`,
				]
			: []),
	].join("\n");
}

function badge(label, color, logo, href) {
	const encodedLabel = encodeURIComponent(label).replaceAll("%20", "_");
	return `[![${label}](https://img.shields.io/badge/${encodedLabel}-${color}?style=flat-square&logo=${logo})](${href})`;
}

function buildHighlights(curated, release) {
	const curatedHighlights = extractSection(curated, "Release Highlights");
	if (curatedHighlights) {
		return `## ✨ Release Highlights\n\n${curatedHighlights}`;
	}

	const changes = release?.changes || [];
	const highlights = changes.slice(0, 6).map((item) => {
		const title = highlightTitle(item);
		return `### ${title}\n\n${item.desc}`;
	});

	if (highlights.length === 0) {
		return [
			"## ✨ Release Highlights",
			"",
			"### Release package refresh",
			"",
			"This release publishes updated HexLM server packages for supported platforms.",
		].join("\n");
	}

	return ["## ✨ Release Highlights", "", highlights.join("\n\n")].join("\n");
}

function highlightTitle(item) {
	return (
		{
			feature: "New capability",
			fix: "Reliability fix",
			improve: "Operational improvement",
			security: "Security hardening",
			breaking: "Breaking change",
		}[item.type] || "Release update"
	);
}

function buildWhatsChanged(curated, release) {
	const curatedChanges = extractSection(curated, "What's Changed");
	if (curatedChanges) {
		return `## 🛠️ What's Changed\n\n${curatedChanges}`;
	}

	const groups = [
		["feature", "Features"],
		["fix", "Fixes"],
		["improve", "Improvements"],
		["security", "Security"],
		["breaking", "Breaking Changes"],
	];

	const changes = release?.changes || [];
	const sections = groups
		.map(([type, title]) => {
			const items = changes.filter((item) => item.type === type);
			if (items.length === 0) {
				return "";
			}
			return [
				`### ${title}`,
				"",
				...items.map((item) => `- ${item.desc}`),
			].join("\n");
		})
		.filter(Boolean);

	if (sections.length === 0) {
		return "## 🛠️ What's Changed\n\n- See the automatically generated changelog below for commit-level changes.";
	}

	return ["## 🛠️ What's Changed", "", sections.join("\n\n")].join("\n");
}

function buildUpgradeNotes(curated) {
	const curatedUpgradeNotes = extractSection(curated, "Upgrade Notes");
	if (curatedUpgradeNotes) {
		return `## ⚙️ Upgrade Notes\n\n${curatedUpgradeNotes}`;
	}

	return [
		"## ⚙️ Upgrade Notes",
		"",
		"- Back up your database before upgrading.",
		"- Review `config.example.yaml` for new configuration keys before replacing your existing config.",
		"- Run the bundled `dbmigrate` binary (or Docker Compose `--profile migration run --rm dbmigrate`) before starting the updated server when `DB_AUTO_MIGRATE=false`.",
		"- Replace the `hexlm`, `dbmigrate`, and `hexlm-codesign` binaries from the archive matching your platform, then restart the service.",
	].join("\n");
}

function buildVerifySection(targetVersion) {
	return [
		"## 🔍 Verify Downloads",
		"",
		"Linux and macOS:",
		"",
		"```bash",
		"sha256sum -c SHA256SUMS.txt",
		"```",
		"",
		"Windows PowerShell:",
		"",
		"```powershell",
		String.raw`Get-FileHash -Algorithm SHA256 .\hexlm_${targetVersion}_windows_amd64.zip`,
		"```",
	].join("\n");
}

function extractSection(markdown, heading) {
	if (!markdown) {
		return "";
	}
	const pattern = new RegExp(
		String.raw`^##\s*[^a-zA-Z0-9]*${escapeRegExp(heading)}\s*$`,
		"m",
	);
	const match = markdown.match(pattern);
	if (match?.index === undefined) {
		return "";
	}
	const start = match.index + match[0].length;
	const rest = markdown.slice(start);
	const next = rest.search(/^## /m);
	return (next === -1 ? rest : rest.slice(0, next)).trim();
}

export function escapeRegExp(value) {
	return value.replace(/[.*+?^${}()|[\]\\]/g, String.raw`\$&`);
}

function joinEnglishList(items) {
	if (items.length <= 1) {
		return items[0] || "";
	}
	if (items.length === 2) {
		return `${items[0]} and ${items[1]}`;
	}
	return `${items.slice(0, -1).join(", ")}, and ${items.at(-1)}`;
}
