import { createHash } from "node:crypto";
import { lstatSync, realpathSync, mkdirSync, existsSync } from "node:fs";
import { resolve, join, relative, isAbsolute } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { TaskTrees, git } from "../../../plugins/roamblocks-bunny/worktree.ts";
import { mioTrailer } from "../../../coordinator/attribution.ts";
import { taskPaths } from "../task-paths.mjs";

export function failure(code = "FORBIDDEN") {
	throw Object.assign(Error("原生运行时未通过授权或状态校验"), { code });
}
export function ensure(value, code) {
	if (!value) failure(code);
}
const digest = (value) => createHash("sha256").update(JSON.stringify(value)).digest("hex");
const id = (value) =>
	typeof value === "string" && value.length > 0 && value.length <= 200 && !/[\x00-\x1f]/.test(value);
const identity = (path) => {
	ensure(
		typeof path === "string" &&
			isAbsolute(path) &&
			resolve(path) === path &&
			realpathSync.native(path) === path,
	);
	const stat = lstatSync(path, { bigint: true });
	ensure(stat.isDirectory() && !stat.isSymbolicLink());
	return [path, String(stat.dev), String(stat.ino)];
};
function overlaps(a, b) {
	const part = relative(a, b);
	return (
		!isAbsolute(part) && part !== ".." && !part.startsWith(".." + (process.platform === "win32" ? "\\" : "/"))
	);
}
function policy(options, job, readonly) {
	ensure(
		["chat", "plan", "dispatch", "watch", "execute", "review"].includes(job.kind) &&
			id(job.id) &&
			id(job.requestId) &&
			id(job.sessionId) &&
			job.grant &&
			Array.isArray(job.grant.roots) &&
			Array.isArray(job.grant.permissions) &&
			Number.isSafeInteger(job.round) &&
			job.round >= 0,
	);
	if (job.kind === "review") {
		ensure(
			job.role === "reviewer" &&
				id(job.reviewerSessionId) &&
				job.reviewerSessionId !== job.sessionId &&
				!job.grant.write &&
				!job.history?.length &&
				!job.memories?.length &&
				!job.attachments?.length,
		);
		if (!readonly) ensure(!job.nativeSessionId, "CONFLICT");
	}
	if (job.kind === "execute") ensure(job.role === "executor");
	if (job.projectId === null) {
		ensure(
			job.botId === null &&
				job.taskId === null &&
				job.role === "private" &&
				["chat", "plan"].includes(job.kind) &&
				!job.grant.roots.length &&
				!job.grant.write,
		);
		return {};
	}
	ensure(id(job.projectId) && id(job.botId));
	const pinned = Object.hasOwn(options.projects, job.projectId);
	let config;
	if (pinned) {
		config = options.projects[job.projectId];
		ensure(!job.taskId || job.grant.roots.includes(config.root));
	} else {
		ensure(typeof options.desktopScope === "function");
		if (job.taskId) {
			const roots = options.desktopScope(job.projectId, job.taskId);
			ensure(JSON.stringify(roots) === JSON.stringify(job.grant.roots));
			const root = roots[0];
			const paths = job.grant.paths;
			if (paths !== undefined || job.grant.write) ensure(roots.length === 1);
			if (!readonly && paths !== undefined) taskPaths(root, paths);
			config = { root, paths, write: !!paths?.length, desktop: true };
		} else config = {};
	}
	if (config.root)
		ensure(!overlaps(config.root, options.dir) && !overlaps(options.dir, config.root));
	if (["review", "execute"].includes(job.kind)) {
		ensure(id(job.taskId) && job.round > 0 && (readonly || job.grant.permissions.includes(job.kind)));
	} else
		ensure(
			job.taskId === null &&
				!job.grant.write &&
				["listener", "main", "planner", "reviewer"].includes(job.role),
		);
	if (job.grant.write)
		ensure(
			job.kind === "execute" &&
				config.write === true &&
				job.grant.permissions.includes("write") &&
				config.paths?.length,
		);
	return config;
}

export function storage(options) {
	const dir = options.dir;
	if (!existsSync(dir)) mkdirSync(dir, { mode: 0o700 });
	identity(dir);
	const db = new DatabaseSync(join(dir, "bindings.sqlite"));
	db.exec(
		"PRAGMA synchronous=FULL; CREATE TABLE IF NOT EXISTS bindings(session TEXT PRIMARY KEY,native TEXT UNIQUE,scope TEXT NOT NULL,agent TEXT NOT NULL); CREATE TABLE IF NOT EXISTS requests(request TEXT PRIMARY KEY,session TEXT NOT NULL,scope TEXT NOT NULL,choice TEXT NOT NULL,base TEXT,head TEXT)",
	);
	const trees = new TaskTrees(db);
	function check(job, readonly) {
		const config = policy(options, job, readonly);
		const scope = digest([
			options.piIdentity,
			options.owner,
			job.sessionId,
			job.role,
			job.projectId,
			job.botId,
			job.taskId,
			job.reviewerSessionId,
			job.kind === "review" ? job.round : null,
			config.root ? identity(config.root) : null,
		]);
		const row = db.prepare("SELECT * FROM bindings WHERE session=?").get(job.sessionId);
		if (row) {
			const first =
				!readonly &&
				job.nativeSessionId === null &&
				!db.prepare("SELECT 1 FROM requests WHERE session=?").get(job.sessionId);
			ensure(row.scope === scope && (row.native === job.nativeSessionId || first), "CONFLICT");
		} else ensure(!job.nativeSessionId && !readonly, "FORBIDDEN");
		const request = db.prepare("SELECT * FROM requests WHERE request=?").get(job.requestId);
		if (request) {
			ensure(
				readonly &&
					request.session === job.sessionId &&
					request.scope === digest([scope, job.id, job.kind, job.round, job.model]),
				"CONFLICT",
			);
		} else ensure(!readonly, "NOT_FOUND");
		return { config, scope, row, request };
	}
	async function prepare(job, readonly) {
		const { scope, config, row, request } = check(job, readonly);
		let folder = job.taskId ? config.root : undefined;
		let checkout;
		const treeId = JSON.stringify([job.projectId, job.botId, job.taskId]);
		const requiresTree = job.grant.write || job.tree || job.branch || job.head || request?.base;
		if (requiresTree) {
			ensure(job.taskId && ["review", "execute"].includes(job.kind));
			if (!readonly && job.grant.write && !trees.get(treeId))
				await trees.prepare(treeId, config.root, config.desktop ? "HEAD" : "refs/heads/main");
			checkout = await trees.inspect(treeId);
			ensure(checkout.repo === config.root && !checkout.dirty, "CONFLICT");
			if (job.tree || job.branch || job.kind === "review" || (readonly && job.kind === "execute"))
				ensure(job.tree === checkout.folder && job.branch === checkout.branch, "CONFLICT");
			if (job.head)
				ensure(checkout.head === job.head || (readonly && request?.head === checkout.head), "CONFLICT");
			if (job.kind === "review") ensure(job.head === checkout.head, "CONFLICT");
			if (readonly)
				ensure(
					checkout.head === (request.head ?? request.base) &&
						(!job.head || job.head === request.base || job.head === request.head),
					"CONFLICT",
				);
			folder = checkout.folder;
		}
		if (!folder) {
			folder = join(dir, "chat-" + scope);
			if (!existsSync(folder) && !readonly) mkdirSync(folder, { mode: 0o700 });
		}
		identity(folder);
		if (config.desktop) {
			check(job, readonly);
			if (!readonly && config.paths) taskPaths(folder, config.paths);
		}
		const binding = {
			folder,
			scope,
			config,
			checkout,
			treeId,
			request,
			native: row?.native,
			agent: row?.agent,
		};
		return binding;
	}
	function bind(job, scope, session, agent) {
		db.prepare("INSERT INTO bindings VALUES(?,?,?,?)").run(job.sessionId, session, scope, agent);
	}
	function reserve(job, binding, choice) {
		db.prepare("INSERT INTO requests VALUES(?,?,?,?,?,NULL)").run(
			job.requestId,
			job.sessionId,
			digest([binding.scope, job.id, job.kind, job.round, job.model]),
			JSON.stringify(choice),
			binding.checkout?.head ?? null,
		);
	}
	async function commit(job, binding, changed) {
		const { treeId, checkout, config } = binding;
		if (config.desktop) ensure(policy(options, job, false).root === config.root);
		const tree = await trees.inspect(treeId);
		ensure(
			tree.head === checkout.head &&
				tree.branch === checkout.branch &&
				tree.folder === checkout.folder &&
				changed.length > 0 &&
				changed.every((path) => config.paths.includes(path)) &&
				tree.changes.length === changed.length &&
				tree.changes.every((line) => line.startsWith(" M ") && changed.includes(line.slice(3))),
			"CONFLICT",
		);
		await git(tree.folder, "diff", "--no-ext-diff", "--no-textconv", "--check", "--", ...changed);
		await git(tree.folder, "add", "--", ...changed);
		await git(
			tree.folder,
			"-c",
			"user.name=Mio",
			"-c",
			"user.email=95522234+lmy414@users.noreply.github.com",
			"commit",
			"-m",
			"fix(project): 完成本轮授权修改",
			"-m",
			mioTrailer,
			"--only",
			"--",
			...changed,
		);
		const result = await trees.inspect(treeId);
		ensure(
			!result.dirty &&
				result.head !== checkout.head &&
				(await git(tree.folder, "rev-parse", "HEAD^")).trim() === checkout.head,
			"CONFLICT",
		);
		db.prepare("UPDATE requests SET head=? WHERE request=? AND head IS NULL").run(result.head, job.requestId);
		return result.head;
	}
	return { prepare, bind, reserve, commit, close: () => db.close() };
}
