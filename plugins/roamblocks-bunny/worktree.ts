import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { lstat, mkdir, readdir, readFile, realpath, writeFile } from "node:fs/promises";
import path from "node:path";
import type { DatabaseSync, SQLOutputValue } from "node:sqlite";
import { promisify } from "node:util";

export type TaskTree = {
	id: string;
	repo: string;
	folder: string;
	branch: string;
	base: string;
	identity?: string;
	status: "creating" | "ready" | "releasing" | "released";
	head?: string;
	ahead?: number;
	dirty?: boolean;
	changes?: string[];
};

const exec = promisify(execFile);
const windows = process.platform === "win32";
const operations = new Map<string, Promise<void>>();

// 同一进程内多个插件实例也按任务串行。跨重启由 SQLite 中的创建和移除意图恢复。
async function serial<T>(id: string, run: () => Promise<T>): Promise<T> {
	if (typeof id !== "string" || !id.trim() || id.includes("\0") || !id.isWellFormed()) {
		throw new Error("任务编号无效");
	}
	const previous = operations.get(id) ?? Promise.resolve();
	const result = previous.then(run);
	const done = result.then(
		() => {},
		() => {},
	);
	operations.set(id, done);
	try {
		return await result;
	} finally {
		if (operations.get(id) === done) operations.delete(id);
	}
}

export async function git(cwd: string, ...args: string[]): Promise<string> {
	// 隔离宿主的 Git 环境，避免重定向索引、工作目录或加载用户级配置。
	const env: NodeJS.ProcessEnv = {
		PATH: process.env.PATH,
		SystemRoot: process.env.SystemRoot,
		GIT_CONFIG_NOSYSTEM: "1",
		GIT_CONFIG_GLOBAL: windows ? "NUL" : "/dev/null",
		GIT_TERMINAL_PROMPT: "0",
		GIT_OPTIONAL_LOCKS: "0",
		GIT_NO_LAZY_FETCH: "1",
		GIT_NO_REPLACE_OBJECTS: "1",
	};
	const options = [
		"--no-pager",
		"--no-optional-locks",
		"--no-lazy-fetch",
		"-c",
		`core.hooksPath=${windows ? "NUL" : "/dev/null"}`,
		"-c",
		"core.fsmonitor=false",
		"-c",
		"core.untrackedCache=false",
		"-c",
		"core.sparseCheckout=false",
		"-c",
		"submodule.recurse=false",
	];
	try {
		// Windows 会优先在进程工作目录查找 git.exe，避免从任务目录启动同名程序。
		const { stdout } = await exec("git", [...options, "-C", cwd, ...args], {
			cwd: path.parse(cwd).root,
			env,
			shell: false,
			windowsHide: true,
			maxBuffer: 8 * 1024 * 1024,
		});
		return stdout;
	} catch {
		throw new Error(`Git ${args[0]} 失败，请检查任务工作树和仓库状态`);
	}
}

function samePath(a: string, b: string): boolean {
	return path.relative(a, b) === "";
}

async function exists(file: string): Promise<boolean> {
	try {
		await lstat(file);
		return true;
	} catch (error) {
		if ((error as NodeJS.ErrnoException).code === "ENOENT") return false;
		throw error;
	}
}

async function checkPath(file: string, directory = true): Promise<void> {
	const info = await lstat(file);
	if (!(directory ? info.isDirectory() : info.isFile()) || !samePath(await realpath(file), file)) {
		throw new Error("工作树路径被替换或包含链接");
	}
}

async function checkConfig(repo: string, file: string): Promise<void> {
	if (!(await exists(file))) return;
	await checkPath(file, false);
	const keys = await git(repo, "config", "--file", file, "--no-includes", "--name-only", "--list");
	if (/^(?:include(?:if)?\.|filter\.|core\.worktree$|extensions\.partialclone$)/im.test(keys)) {
		throw new Error("仓库配置包含外部过滤器、重定向或远程对象");
	}
}

async function repository(input: string): Promise<string> {
	if (!path.isAbsolute(input) || input.split(/[\\/]/).includes("..") || /[\r\n\0]/.test(input) || (windows && !/^[a-z]:[\\/]/i.test(input))) {
		throw new Error("需要本地仓库的绝对路径");
	}
	const repo = await realpath(input);
	if (!samePath(input, repo) || repo === path.parse(repo).root) throw new Error("仓库路径无效");
	const admin = path.join(repo, ".git");
	await checkPath(admin);
	await checkConfig(repo, path.join(admin, "config"));
	await checkConfig(repo, path.join(admin, "config.worktree"));
	const [root, common] = (await git(repo, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir"))
		.trimEnd().split(/\r?\n/);
	if (!samePath(root, repo) || !samePath(common, admin)) throw new Error("需要 Git 仓库根目录");
	return repo;
}

function privateRoot(repo: string) {
	return path.join(repo, ".local", "worktrees");
}

// Never follow a junction to create the next component. Recovery and removal only inspect existing parents.
async function checkParents(repo: string, create = false) {
	const root = privateRoot(repo);
	for (const dir of [path.dirname(root), root]) {
		if (create) {
			try {
				await mkdir(dir, { mode: 0o700 });
			} catch (error) {
				if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
			}
		}
		await checkPath(dir);
	}
	return root;
}

export async function worktreeRoot(repo: string): Promise<string> {
	if ((await repository(repo)) !== repo) throw Error("需要主仓库的真实路径");
	if (await git(repo, "ls-files", "-z", "--", ".local/worktrees")) throw Error("工作树目录含已跟踪文件");
	const root = await checkParents(repo, true);
	// Projects without a root exclusion still need a private workspace. Never overwrite their ignore rules.
	const ignored = () => git(repo, "check-ignore", "--no-index", "-q", "--", ".local/worktrees/private");
	try {
		await ignored();
	} catch {
		try {
			await writeFile(path.join(root, ".gitignore"), "*\n", { flag: "wx", mode: 0o600 });
		} catch (error) {
			if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
		}
		await ignored();
	}
	return root;
}

function location(repo: string, token: string) {
	return { folder: path.join(privateRoot(repo), `bunny-${token}`), branch: `bunny/${token}` };
}

function validate(tree: TaskTree): string {
	const token = tree.branch.slice("bunny/".length);
	if (
		!/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(token) ||
		!/^(?:[0-9a-f]{40}|[0-9a-f]{64})$/.test(tree.base)
	) {
		throw new Error("工作树登记无效");
	}
	const expected = location(tree.repo, token);
	// A pre-migration sibling is valid only for its original binding. Never allocate or remove a sibling.
	const legacy = path.join(path.dirname(tree.repo), path.basename(expected.folder));
	if (tree.branch !== expected.branch || (tree.folder !== expected.folder && (!tree.identity || tree.folder !== legacy)))
		throw new Error("工作树路径与登记不符");
	return path.join(tree.repo, ".git", "worktrees", path.basename(tree.folder));
}

async function pointer(file: string, prefix: string, target: string): Promise<void> {
	await checkPath(file, false);
	const value = (await readFile(file, "utf8")).replace(/\r?\n$/, "");
	const dest = value.slice(prefix.length);
	if (!value.startsWith(prefix) || !path.isAbsolute(dest) || /[\r\n\0]/.test(dest) || !samePath(dest, target)) {
		throw new Error("Git 工作树关联不符");
	}
}

async function identity(folder: string): Promise<string> {
	const info = await lstat(folder, { bigint: true });
	if (!info.isDirectory() || !info.ino) throw new Error("无法核验工作树目录身份");
	return `${info.dev}:${info.ino}`;
}

async function verifyCheckout(repo: string, folder: string, admin: string, branch?: string): Promise<string> {
	await checkPath(folder);
	await checkPath(path.dirname(admin));
	await checkPath(admin);
	await pointer(path.join(folder, ".git"), "gitdir: ", admin);
	await pointer(path.join(admin, "gitdir"), "", path.join(folder, ".git"));
	await checkConfig(repo, path.join(admin, "config.worktree"));
	await checkPath(path.join(admin, "HEAD"), false);
	await checkPath(path.join(admin, "commondir"), false);
	const ref = branch ? `branch refs/heads/${branch}` : "detached";
	const listing = await git(repo, "worktree", "list", "--porcelain", "-z");
	const entry = listing
		.split("\0\0")
		.map((row) => row.split("\0"))
		.find((row) => row[0].startsWith("worktree ") && samePath(row[0].slice(9), folder));
	if (!entry?.includes(ref) || entry.some((field) => /^(locked|prunable)/.test(field))) {
		throw new Error("工作树已锁定或分支与登记不符");
	}
	const common = (await git(folder, "rev-parse", "--path-format=absolute", "--git-common-dir")).trimEnd();
	if (!samePath(common, path.join(repo, ".git"))) throw new Error("工作树所属仓库不符");
	const head = (await git(folder, "rev-parse", "--verify", "HEAD^{commit}")).trimEnd();
	if (!entry.includes(`HEAD ${head}`)) throw new Error("工作树 HEAD 已变动");
	return head;
}

async function verify(tree: TaskTree): Promise<string> {
	const admin = validate(tree);
	if (path.dirname(tree.folder) === privateRoot(tree.repo)) await checkParents(tree.repo);
	if ((tree.status !== "creating" || tree.identity) && tree.identity !== (await identity(tree.folder))) {
		throw new Error("工作树目录已被替换");
	}
	const head = await verifyCheckout(tree.repo, tree.folder, admin, tree.branch);
	await git(tree.folder, "merge-base", "--is-ancestor", tree.base, head);
	return head;
}

async function inspectTree(tree: TaskTree): Promise<TaskTree> {
	const head = await verify(tree);
	const ahead = Number(await git(tree.folder, "rev-list", "--count", `${tree.base}..${head}`));
	const changes = await changesIn(tree.folder);
	return { ...tree, head, ahead, changes, dirty: changes.length > 0 };
}

async function changesIn(folder: string) {
	const status = await git(
		folder,
		"status",
		"--porcelain=v1",
		"-z",
		"--no-renames",
		"--untracked-files=all",
		"--ignored=matching",
		"--ignore-submodules=none",
	);
	return status.split("\0").filter(Boolean);
}

// Git 可以忽略空目录、隐藏的索引条目和部分嵌套仓库。删除前逐项核对目录内容。
async function checkContents(folder: string, relative: string, tracked: Set<string>): Promise<void> {
	const entries = await readdir(path.join(folder, relative), { withFileTypes: true });
	if (!entries.length) throw new Error("工作树含未登记的空目录");
	for (const entry of entries) {
		if (!relative && entry.name === ".git") continue;
		const name = relative ? `${relative}/${entry.name}` : entry.name;
		if (entry.isDirectory()) {
			await checkPath(path.join(folder, name));
			await checkContents(folder, name, tracked);
		} else if (!entry.isFile() || !tracked.has(name)) {
			throw new Error("工作树含链接或未登记文件");
		}
	}
}

async function checkRemoval(folder: string, admin: string) {
	for (const name of [
		"MERGE_HEAD",
		"CHERRY_PICK_HEAD",
		"REVERT_HEAD",
		"rebase-merge",
		"rebase-apply",
		"sequencer",
		"BISECT_LOG",
		"index.lock",
		"HEAD.lock",
	]) {
		if (await exists(path.join(admin, name))) throw new Error("工作树仍有未完成的 Git 操作");
	}
	const files = (await git(folder, "ls-files", "-v", "-z")).split("\0").filter(Boolean);
	if (files.some((file) => !file.startsWith("H "))) throw new Error("工作树含隐藏或未合并的索引记录");
	await checkContents(folder, "", new Set(files.map((file) => file.slice(2))));
}

// Stage only the pinned merge. A failed build leaves the checkout available for a verified retry.
export async function stageTree(repo: string, merge: string, authorize: () => void, build: (folder: string) => Promise<void>) {
	if (!/^[a-f0-9]{40}(?:[a-f0-9]{24})?$/.test(merge)) throw Error("发布提交无效");
	const name = `stage-${merge}`;
	const folder = path.join(await worktreeRoot(repo), name);
	const admin = path.join(repo, ".git", "worktrees", name);
	if (await exists(path.dirname(admin))) await checkPath(path.dirname(admin));
	if (!(await exists(folder)) && !(await exists(admin))) {
		authorize();
		await git(repo, "worktree", "add", "--detach", "--", folder, merge);
	}
	const original = await identity(folder);
	async function verifyStage() {
		await checkParents(repo);
		if ((await identity(folder)) !== original || (await verifyCheckout(repo, folder, admin)) !== merge)
			throw Error("发布工作树已变动");
		if ((await changesIn(folder)).length) throw Error("发布工作树含额外改动");
		await checkRemoval(folder, admin);
	}
	await verifyStage();
	authorize();
	await build(folder);
	await verifyStage();
	authorize();
	await git(repo, "worktree", "remove", "--", folder);
	if ((await exists(folder)) || (await exists(admin))) throw Error("发布工作树未完全移除");
}

function record(row: Record<string, SQLOutputValue>): TaskTree {
	return {
		id: row.id as string,
		repo: row.repo as string,
		folder: row.folder as string,
		branch: row.branch as string,
		base: row.base as string,
		status: row.status as TaskTree["status"],
		identity: (row.identity as string | null) ?? undefined,
	};
}

export class TaskTrees {
	private readonly db: DatabaseSync;

	private readonly project?: string;

	constructor(db: DatabaseSync, project?: string) {
		this.project = project;
		this.db = db;
		db.exec(`CREATE TABLE IF NOT EXISTS bunny_worktrees (
			id TEXT PRIMARY KEY, repo TEXT NOT NULL, folder TEXT NOT NULL UNIQUE,
			branch TEXT NOT NULL UNIQUE, base TEXT NOT NULL, identity TEXT,
			status TEXT NOT NULL CHECK(status IN ('creating','ready','releasing','released'))
		)`);
	}

	get(id: string): TaskTree | undefined {
		const row = this.db.prepare("SELECT * FROM bunny_worktrees WHERE id = ?").get(id);
		return row ? record(row) : undefined;
	}

	list(): TaskTree[] {
		return this.db.prepare("SELECT * FROM bunny_worktrees ORDER BY rowid").all().map(record);
	}

	private update(tree: TaskTree, status: TaskTree["status"]): TaskTree {
		const result = this.db
			.prepare("UPDATE bunny_worktrees SET status = ?, identity = ? WHERE id = ? AND status = ? AND branch = ? AND repo = ? AND folder = ?")
			.run(status, tree.identity ?? null, tree.id, tree.status, tree.branch, tree.repo, tree.folder);
		if (result.changes !== 1) throw new Error("工作树登记已变动");
		return { ...tree, status };
	}

	async prepare(id: string, repo: string, baseRef: "HEAD" | "refs/heads/main" = "HEAD"): Promise<TaskTree> {
		return serial(id, async () => {
			if (this.project !== undefined && repo !== this.project) throw Error("任务已绑定其他仓库");
			const root = await repository(repo);
			let tree = this.get(id);
			if (!tree) {
				const tracking = "refs/remotes/origin/main";
				const ref = baseRef === "refs/heads/main" &&
					(await git(root, "for-each-ref", "--format=%(refname)", tracking)).trim() === tracking
					? tracking : baseRef;
				const base = (await git(root, "rev-parse", "--verify", ref + "^{commit}")).trimEnd();
				await worktreeRoot(root);
				const { folder, branch } = location(root, randomUUID());
				this.db
					.prepare(
						"INSERT INTO bunny_worktrees (id, repo, folder, branch, base, status) VALUES (?, ?, ?, ?, ?, 'creating')",
					)
					.run(id, root, folder, branch, base);
				tree = { id, repo: root, folder, branch, base, status: "creating" };
			}
			if (root !== tree.repo) throw new Error("任务已绑定其他仓库");
			if (tree.status === "ready") {
				await verify(tree);
				return tree;
			}
			if (tree.status !== "creating") throw new Error("工作树正在释放或已释放");
			const admin = validate(tree);
			if (path.dirname(tree.folder) !== privateRoot(root)) throw Error("旧工作树不能在仓库外续建");
			if (await exists(path.dirname(admin))) await checkPath(path.dirname(admin));
			if (!(await exists(tree.folder)) && !(await exists(admin))) {
				if (tree.identity) throw new Error("工作树已丢失");
				// Git 可能在建立分支后、登记工作树前中断。只续用预留分支的原始提交。
				const ref = `refs/heads/${tree.branch}`;
				const existing = (await git(root, "for-each-ref", "--format=%(objectname)", ref)).trimEnd();
				if (existing && existing !== tree.base) throw new Error("预留分支已变动");
				const args = existing
					? ["--", tree.folder, tree.branch]
					: ["--no-track", "-b", tree.branch, "--", tree.folder, tree.base];
				await worktreeRoot(root);
				await git(root, "worktree", "add", ...args);
			}
			const original = await identity(tree.folder);
			const current = await inspectTree(tree);
			if (current.head !== tree.base || current.dirty) throw new Error("工作树创建未完成，已保留现场");
			if (original !== (await identity(tree.folder))) throw new Error("工作树目录已被替换");
			return this.update({ ...tree, identity: original }, "ready");
		});
	}

	private async registered(id: string): Promise<TaskTree> {
		const tree = this.get(id);
		if (!tree) throw new Error("任务未登记工作树");
		if (this.project !== undefined && tree.repo !== this.project) throw Error("任务已绑定其他仓库");
		validate(tree);
		if ((await repository(tree.repo)) !== tree.repo) throw new Error("仓库路径已变动");
		return tree;
	}

	async inspect(id: string): Promise<TaskTree> {
		return serial(id, async () => {
			const tree = await this.registered(id);
			if (tree.status !== "ready") throw new Error("工作树不可用");
			return inspectTree(tree);
		});
	}

	async release(id: string, expectedHead?: string, beforeRemove?: () => Promise<void>): Promise<TaskTree> {
		return serial(id, async () => {
			const tree = await this.registered(id);
			if (tree.status === "released") return tree;
			const admin = validate(tree);
			if (path.dirname(tree.folder) !== privateRoot(tree.repo)) throw Error("旧工作树需先迁移，已保留现场");
			await checkParents(tree.repo);
			if (expectedHead && (await git(tree.repo,"rev-parse","--verify","refs/heads/"+tree.branch)).trim() !== expectedHead) throw Error("任务最新提交与合并回执不符");
			if (tree.status === "releasing" && !(await exists(tree.folder)) && !(await exists(admin))) {
				await git(tree.repo, "merge-base", "--is-ancestor", tree.base, `refs/heads/${tree.branch}`);
				return this.update(tree, "released");
			}
			if (tree.status !== "ready" && tree.status !== "releasing") throw new Error("工作树尚未完成创建");
			const state = await inspectTree(tree);
			if (expectedHead && state.head !== expectedHead) throw Error("任务最新提交与合并回执不符");
			if (state.dirty) throw new Error("工作树含未提交或忽略的文件");
			await checkRemoval(tree.folder, admin);
			if ((await verify(tree)) !== state.head) throw new Error("工作树 HEAD 已变动");
			// Check the task session after the potentially long content walk, just before Git removes the tree.
			if (beforeRemove) {
				await beforeRemove();
				if ((await verify(tree)) !== state.head || (await changesIn(tree.folder)).length) throw Error("工作树已变动");
			}
			const releasing = tree.status === "ready" ? this.update(tree, "releasing") : tree;
			await git(tree.repo, "worktree", "remove", "--", tree.folder);
			if ((await exists(tree.folder)) || (await exists(admin))) throw new Error("工作树未完全移除");
			return { ...state, ...this.update(releasing, "released") };
		});
	}
}
