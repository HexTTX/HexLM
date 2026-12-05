import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
	escapeRegExp,
	normalizeBaseUrl,
	resolveGitExecutable,
} from "./generate-release-notes.mjs";

const scriptPath = fileURLToPath(new URL("./generate-release-notes.mjs", import.meta.url));
const gitExecutable = process.platform === "win32" ? "git.exe" : "/usr/bin/git";

function withReleaseFixture(t, setup) {
	const directory = fs.mkdtempSync(path.join(os.tmpdir(), "hexlm-release-notes-"));
	t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
	setup(directory);
	return directory;
}

function runReleaseNotes(directory, args = ["3.7.0"], extraEnv = {}) {
	return spawnSync(process.execPath, [scriptPath, ...args], {
		cwd: directory,
		encoding: "utf8",
		env: {
			...process.env,
			GIT_EXECUTABLE: gitExecutable,
			...extraEnv,
		},
	});
}

function initializeReleaseRepository(directory) {
	execFileSync(gitExecutable, ["init", "--quiet"], { cwd: directory });
	execFileSync(gitExecutable, ["config", "user.email", "tests@example.invalid"], {
		cwd: directory,
	});
	execFileSync(gitExecutable, ["config", "user.name", "Release Notes Test"], {
		cwd: directory,
	});
	fs.writeFileSync(path.join(directory, "README.md"), "initial\n");
	execFileSync(gitExecutable, ["add", "README.md"], { cwd: directory });
	execFileSync(gitExecutable, ["commit", "--quiet", "-m", "initial release"], {
		cwd: directory,
	});
	execFileSync(gitExecutable, ["tag", "v3.6.9"], { cwd: directory });
}

test("normalizeBaseUrl removes all trailing slashes without changing the host", () => {
	assert.equal(
		normalizeBaseUrl(" https://forgejo.example.test/// "),
		"https://forgejo.example.test",
	);
});

test("normalizeBaseUrl preserves the default host and empty slash-only input behavior", () => {
	assert.equal(normalizeBaseUrl(), "https://github.com");
	assert.equal(normalizeBaseUrl("////"), "");
});

test("escapeRegExp escapes all regular expression metacharacters", () => {
	const special = ".*+?^${}()|[]\\";
	const escaped = escapeRegExp(special);
	assert.equal(escaped, "\\.\\*\\+\\?\\^\\$\\{\\}\\(\\)\\|\\[\\]\\\\");
	const literalPattern = new RegExp(`^${escaped}$`);
	assert.equal(literalPattern.test(special), true);
	assert.equal(literalPattern.test("anything-else"), false);

	const headingPattern = new RegExp(`^${escapeRegExp("v3.8.3 (rc+1) [hotfix]")}$`);
	assert.equal(headingPattern.test("v3.8.3 (rc+1) [hotfix]"), true);
	assert.equal(headingPattern.test("v3X8X3 (rc+1) [hotfix]"), false);
});

test("resolveGitExecutable accepts only an absolute configured executable", () => {
	const previous = process.env.GIT_EXECUTABLE;
	process.env.GIT_EXECUTABLE = "/opt/git/bin/git";
	assert.equal(resolveGitExecutable(), "/opt/git/bin/git");
	process.env.GIT_EXECUTABLE = "git";
	assert.notEqual(resolveGitExecutable(), "git");
	if (previous === undefined) delete process.env.GIT_EXECUTABLE;
	else process.env.GIT_EXECUTABLE = previous;
});

test("generates curated release notes with release metadata and download links", (t) => {
	const directory = withReleaseFixture(t, (fixture) => {
		initializeReleaseRepository(fixture);
		fs.mkdirSync(path.join(fixture, "assets"), { recursive: true });
		fs.mkdirSync(path.join(fixture, "docs", "releases"), { recursive: true });
		fs.writeFileSync(
			path.join(fixture, "assets", "changelogs.json"),
			JSON.stringify([
				{
					version: "3.7.0",
					changes: [{ type: "feature", desc: "Adds guest checkout protection." }],
				},
			]),
		);
		fs.writeFileSync(
			path.join(fixture, "docs", "releases", "v3.7.0.md"),
			["## Release Highlights", "", "- CAPTCHA protection.", "", "## What's Changed", "", "- Safer checkout.", "", "## Upgrade Notes", "", "- Review guest rate limits."].join("\n"),
		);
		fs.mkdirSync(path.join(fixture, "sdk", "go", "hexlm"), { recursive: true });
		fs.writeFileSync(
			path.join(fixture, "sdk", "go", "hexlm", "config.go"),
			'package hexlm\n\nconst Version = "1.2.3"\n',
		);
	});

	const outputPath = path.join(directory, "artifacts", "notes.md");
	const result = runReleaseNotes(directory, ["refs/tags/v3.7.0"], {
		RELEASE_NOTES_OUTPUT: outputPath,
		RELEASE_HOST_URL: "https://forgejo.example.test/",
		RELEASE_REPOSITORY: "example/hexlm",
		RELEASE_COMMIT: "abcdef0123456789",
		RELEASE_PREVIOUS_TAG: "v3.6.9",
	});

	assert.equal(result.status, 0, result.stderr);
	assert.match(result.stdout, /Generated/);
	const output = fs.readFileSync(outputPath, "utf8");
	assert.match(output, /^# HexLM v3\.7\.0/m);
	assert.match(output, /\[v3\.6\.9\.\.\.v3\.7\.0\]\(https:\/\/forgejo\.example\.test\/example\/hexlm\/compare\/v3\.6\.9\.\.\.v3\.7\.0\)/);
	assert.match(output, /\[`abcdef0`\]\(https:\/\/forgejo\.example\.test\/example\/hexlm\/commit\/abcdef0123456789\)/);
	assert.match(output, /CAPTCHA protection\./);
	assert.match(output, /Safer checkout\./);
	assert.match(output, /Review guest rate limits\./);
	assert.match(output, /hexlm_3\.7\.0_windows_amd64\.zip/);
	// The SDK archives carry the SDK version, not the server's, and live in the same release.
	assert.match(output, /\| \*\*SDKs 1\.2\.3\*\* \|/);
	for (const id of ["go", "cpp", "csharp", "python"]) {
		assert.ok(
			output.includes(
				`https://forgejo.example.test/example/hexlm/releases/download/v3.7.0/hexlm-sdk-${id}-1.2.3.zip`,
			),
			`missing the ${id} SDK link`,
		);
	}
});

test("leaves the SDK row out of a server-only release and fails without the SDK version", (t) => {
	const directory = withReleaseFixture(t, (fixture) => {
		initializeReleaseRepository(fixture);
		fs.mkdirSync(path.join(fixture, "assets"), { recursive: true });
		fs.writeFileSync(
			path.join(fixture, "assets", "changelogs.json"),
			JSON.stringify([{ version: "3.7.0", changes: [{ type: "fix", desc: "Fix." }] }]),
		);
	});
	const outputPath = path.join(directory, "notes.md");

	const serverOnly = runReleaseNotes(directory, ["3.7.0"], {
		RELEASE_NOTES_OUTPUT: outputPath,
		RELEASE_INCLUDE_SDKS: "false",
	});
	assert.equal(serverOnly.status, 0, serverOnly.stderr);
	const serverOnlyNotes = fs.readFileSync(outputPath, "utf8");
	assert.doesNotMatch(serverOnlyNotes, /hexlm-sdk-/);
	assert.match(serverOnlyNotes, /dbmigrate/);
	assert.match(serverOnlyNotes, /hexlm-codesign/);

	// A release that should carry SDKs must not publish links it cannot version.
	const withSdks = runReleaseNotes(directory, ["3.7.0"], { RELEASE_NOTES_OUTPUT: outputPath });
	assert.equal(withSdks.status, 1);
	assert.match(withSdks.stderr, /config\.go not found/);
});

test("fails fast when no release version is supplied", (t) => {
	const directory = withReleaseFixture(t, initializeReleaseRepository);
	const result = runReleaseNotes(directory, [], {
		VERSION: "",
		GITHUB_REF_NAME: "",
	});

	assert.equal(result.status, 1);
	assert.match(result.stderr, /Usage: node scripts\/generate-release-notes\.mjs <X\.Y\.Z>/);
	assert.equal(fs.existsSync(path.join(directory, "dist", "RELEASE_NOTES.md")), false);
});
