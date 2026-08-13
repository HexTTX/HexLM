import assert from "node:assert/strict";
import test from "node:test";

import {
	normalizeBaseUrl,
	resolveGitExecutable,
} from "./generate-release-notes.mjs";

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

test("resolveGitExecutable accepts only an absolute configured executable", () => {
	const previous = process.env.GIT_EXECUTABLE;
	process.env.GIT_EXECUTABLE = "/opt/git/bin/git";
	assert.equal(resolveGitExecutable(), "/opt/git/bin/git");
	process.env.GIT_EXECUTABLE = "git";
	assert.notEqual(resolveGitExecutable(), "git");
	if (previous === undefined) delete process.env.GIT_EXECUTABLE;
	else process.env.GIT_EXECUTABLE = previous;
});
