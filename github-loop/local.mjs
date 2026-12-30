import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync, realpathSync, renameSync, writeFileSync } from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import { promisify } from "node:util";
import { repoName } from "./journal.mjs";

const run = promisify(execFile);
export const remote = "https://github.com/" + repoName + ".git";
export const json = (path) => JSON.parse(readFileSync(path, "utf8"));
export function atomic(file, obj) {
	const tmp = file + "." + randomUUID();
	writeFileSync(tmp, JSON.stringify(obj), { mode: 0o600, flag: "wx" });
	renameSync(tmp, file);
}
export function layout(data) {
	const home = join(data, "roamblocks"),
		dir = join(home, "github-loop");
	const releases = join(dirname(data), "rb-releases");
	const project = json(join(home, "config.json")).project;
	assert.equal(project, realpathSync(project));
	assert.equal(data, join(project, ".local", "pi-roam"));
	return {
		home,
		dir,
		data,
		releases,
		project,
		config: join(dir, "config.json"),
		file: join(dir, "events.sqlite"),
	};
}
export function target(paths, binding) {
	const owner = json(join(paths.home, "owner.json")).owner;
	const contacts = json(join(paths.home, "contacts.json"));
	assert(
		owner &&
			owner === contacts.owner &&
			binding.owner === owner &&
			binding.repository === repoName,
	);
	const matches = contacts.bots.filter(
		(b) =>
			b.id === binding.botId &&
			b.face &&
			b.projects?.length === 1 &&
			b.projects[0].folder === paths.project &&
			b.projects[0].id === binding.projectId,
	);
	assert(matches.length === 1 && matches[0].name);
	return {
		id: binding.projectId,
		name: basename(paths.project),
		bot: { id: binding.botId, name: matches[0].name },
	};
}
export function installed(paths, diagnostic = false) {
	const state = json(join(paths.releases, "state.json"));
	assert(
		!state.installing &&
			(diagnostic || !state.problem) &&
			resolve(import.meta.dirname, "..") ===
				join(paths.releases, state.current),
	);
	return state;
}
// A monitor may have an outstanding charged model call. Stop admitting new work
// immediately, including after a rapid pause/resume, and close only after settlement.
export function monitorLifetime(paths, close) {
	let pending = 0;
	let closed = false;
	function drain() {
		if (!closed && paths.stopped && !pending) {
			closed = true;
			close();
		}
	}
	function stop() {
		paths.stopped = true;
		drain();
	}
	paths.onBindingChange = stop;
	return {
		stop,
		async run(operation) {
			if (paths.stopped) return;
			pending++;
			try {
				return await operation();
			} finally {
				pending--;
				drain();
			}
		},
	};
}

export function active(paths, diagnostic = false) {
	assert(!paths.stopped, "监听授权已变化");
	const binding = json(paths.config);
	if (
		paths.binding &&
		(["owner", "botId", "projectId", "repository", "pauseId"].some(
			(key) => paths.binding[key] !== binding[key],
		) ||
			JSON.stringify(paths.binding.planner) !== JSON.stringify(binding.planner))
	) {
		// Stop a monitor immediately, before the job runner can count this as a retryable failure.
		paths.onBindingChange?.();
		throw Error("监听授权已变化");
	}
	if (binding.enabled !== true) paths.onBindingChange?.();
	assert(binding.enabled === true);
	const state = installed(paths, diagnostic);
	return { binding, contact: target(paths, binding), problem: state.problem };
}

export async function execute(cwd, file, args, timeout = 45000) {
	const guard = file === process.execPath && args[0] === "scripts/guard.mjs";
	const { stdout } = await run(file, args, {
		cwd,
		timeout,
		windowsHide: true,
		maxBuffer: 24 * 1024 * 1024,
		env: guard
			? {
					PATH: process.env.PATH,
					SystemRoot: process.env.SystemRoot,
					GIT_CONFIG_NOSYSTEM: "1",
					GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
					GIT_TERMINAL_PROMPT: "0",
				}
			: {
					...process.env,
					GH_HOST: "github.com",
					GH_PROMPT_DISABLED: "1",
					GH_NO_UPDATE_NOTIFIER: "1",
					GIT_TERMINAL_PROMPT: "0",
				},
	});
	return stdout;
}
export function network(paths, folder = paths.project) {
	const gh = (args) => {
		active(paths);
		return execute(paths.project, "gh", args);
	};
	const git = (args) => {
		active(paths);
		return execute(paths.project, "git", ["-C", folder, ...args]);
	};
	const api = async (path) => {
		assert(
			/^[a-zA-Z0-9._/?&=%:+-]+$/.test(path) &&
				!path.startsWith("/") &&
				(!path.includes("..") ||
					/^compare\/[0-9a-f]{40}\.\.\.[0-9a-f]{40}\?per_page=100&page=[1-9]\d*$/.test(
						path,
					)),
		);
		return JSON.parse(
			await gh([
				"api",
				"--hostname",
				"github.com",
				"repos/" + repoName + "/" + path,
			]),
		);
	};
	const sync = async () => {
		await git([
			"fetch",
			"--no-tags",
			"--no-recurse-submodules",
			remote,
			"refs/heads/main:refs/remotes/origin/main",
		]);
		const head = (await git(["rev-parse", "refs/remotes/origin/main"])).trim();
		assert.equal(head, (await api("branches/main")).commit.sha);
		return head;
	};
	return { gh, git, api, sync };
}
