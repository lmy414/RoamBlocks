import { execFileSync } from "node:child_process";
import { appendFileSync, readFileSync } from "node:fs";
import { docsOnly } from "../github-loop/checks.mjs";

// actions/checkout@v4 checks out the synthetic merge for pull_request and
// the pushed tip for push. Bind the exemption to that exact checkout.
export async function ciDocsOnly(git, eventName, event, sha) {
	if (!/^[a-f0-9]{40}$/.test(sha)) return false;
	if (git("rev-parse", "--is-shallow-repository").trim() !== "false" ||
		git("rev-parse", "HEAD").trim() !== sha) return false;
	if (eventName === "push") {
		return event.ref === "refs/heads/main" && event.after === sha && docsOnly(git, event.before, sha);
	}
	if (eventName !== "pull_request") return false;
	const { base, head } = event.pull_request;
	if (git("rev-list", "--parents", "-1", sha).trim() !== `${sha} ${base.sha} ${head.sha}`) return false;
	// Check both the PR's three-dot diff and the tree that CI actually tests.
	const common = git("merge-base", "--all", base.sha, head.sha).trim();
	return await docsOnly(git, common, head.sha) && docsOnly(git, base.sha, sha);
}

if (import.meta.main) {
	const git = (...args) => execFileSync("git", ["--no-replace-objects", "--no-lazy-fetch", ...args], {
		encoding: "utf8", stdio: "pipe", windowsHide: true,
	});
	const { GITHUB_EVENT_NAME, GITHUB_EVENT_PATH, GITHUB_SHA, GITHUB_OUTPUT } = process.env;
	let docs = false;
	try {
		const event = JSON.parse(readFileSync(GITHUB_EVENT_PATH, "utf8"));
		docs = await ciDocsOnly(git, GITHUB_EVENT_NAME, event, GITHUB_SHA);
	} catch {
		console.log("无法核对完整提交差异，执行全套检查");
	}
	appendFileSync(GITHUB_OUTPUT, `docs-only=${docs}\n`);
}
