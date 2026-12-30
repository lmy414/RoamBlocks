import assert from "node:assert/strict";
import { existsSync, realpathSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { active, execute, json, network } from "./local.mjs";

export function idle(home) {
	const db = new DatabaseSync(join(home, "tasks.sqlite"), { readOnly: true });
	try {
		const book = JSON.parse(
			db.prepare("SELECT data FROM book WHERE id=1").get().data,
		);
		return (
			!book.turns.length &&
			!book.tasks.some((t) =>
				["queued", "running", "pending"].includes(t.state),
			)
		);
	} finally {
		db.close();
	}
}
export function publication(paths) {
	const { home, dir, releases, data, project } = paths;
	const { sync, api, git } = network(paths);
	const state = () => json(join(releases, "state.json"));
	const manifest = (v) => json(join(releases, v, "manifest.json"));
	const confirm = async (job) => {
		assert.equal(await sync(), job.merge);
		assert.equal(
			(await git(["show", "-s", "--format=%P", job.merge])).trim(),
			job.base + " " + job.head,
		);
		assert.equal(
			(await git(["diff", "--name-only", job.merge, job.head])).trim(),
			"",
		);
		const runs = await api(
			"actions/runs?event=push&head_sha=" + job.merge + "&per_page=100",
		);
		const ci = runs.workflow_runs.find(
			(r) =>
				r.head_sha === job.merge &&
				r.head_branch === "main" &&
				r.path === ".github/workflows/ci.yml",
		);
		if (!ci || ci.status !== "completed") return false;
		assert.equal(ci.conclusion, "success", "主线 CI 未通过");
		return true;
	};
	function ready(job, s) {
		const receipt = json(join(releases, "ready.json"));
		assert.equal(s.current, job.version);
		assert(!s.problem && !s.installing && s.activation);
		assert.equal(receipt.version, job.version);
		assert.equal(receipt.activation, s.activation);
		assert.equal(manifest(job.version).source, job.merge);
		assert.equal(
			realpathSync(join(data, "plugins", "roamblocks-home")),
			join(releases, job.version, "plugins", "roamblocks-home"),
		);
	}
	return {
		// Read-only delivery verification. It must never stage or activate a release.
		async confirmDelivery(job) {
			if (!(await confirm(job))) return false;
			if (job.version) ready(job, state());
			else
				assert(
					job.paths.every((p) => p.endsWith(".md") || p.endsWith(".test.ts")),
				);
			return true;
		},
		async verifyMerge(job) {
			if (!(await confirm(job))) return null;
			if (job.paths.every((p) => p.endsWith(".md") || p.endsWith(".test.ts")))
				return {};
			const version = JSON.parse(
				await git(["show", job.merge + ":plugins/roamblocks-home/plugin.json"]),
			).version;
			assert(/^\d+\.\d+\.\d+$/.test(version));
			const installed = state();
			const current = installed.current;
			if (current === version) {
				ready({ ...job, version }, installed);
				return { version, installed: true };
			}
			const [x, y, z] = current.split(".").map(Number);
			if (version !== [x, y, z + 1].join("."))
				return { reason: "正式版与主线版本不连续" };
			return { version, previousVersion: current };
		},
		async stage(job) {
			if (!idle(home)) return false;
			if (!(await confirm(job))) return false;
			const s = state();
			assert(!s.installing && !s.problem && s.current === job.previousVersion);
			if (!s.next) {
				const folder = join(dir, "stage-" + job.merge);
				// Detached, clean, never switch a person's checkout. Preserve interrupted stages for recovery.
				if (!existsSync(folder))
					await git(["worktree", "add", "--detach", folder, job.merge]);
				assert(realpathSync(folder) === folder);
				const local = (...args) => git(["-C", folder, ...args]);
				assert.equal((await local("rev-parse", "HEAD")).trim(), job.merge);
				assert.equal(
					(await local("status", "--porcelain", "--ignored")).trim(),
					"",
				);
				active(paths);
				await execute(
					folder,
					process.execPath,
					["scripts/release.mjs", "stage", "--stage-for", project],
					240000,
				);
				await git(["worktree", "remove", "--", folder]);
			}
			assert(
				state().next === job.version &&
					manifest(job.version).source === job.merge,
			);
			return true;
		},
		async activate(job) {
			const s = state();
			if (s.installing || existsSync(join(releases, "switch.lock")))
				return "waiting";
			if (s.problem) return "failed";
			// 55e24491 scripts/release.mjs owns activation and rollback after the owner's
			// upgrade action. A merge, a staged package or an old launch count grants no install.
			if (s.current !== job.version) return "waiting";
			if (!(await confirm(job))) return "waiting";
			active(paths);
			ready(job, state());
			return "ready";
		},
	};
}
