// One local sibling per invocation. See docs/历史工作树收纳.md for the operator checks and sources.
import { spawnSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import {
	lstatSync,
	mkdirSync,
	readdirSync,
	readFileSync,
	readlinkSync,
	realpathSync,
	renameSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import path from "node:path";
import { parseArgs } from "node:util";

const windows = process.platform === "win32";
const nullFile = windows ? "NUL" : "/dev/null";
const repo = process.cwd();
const common = path.join(repo, ".git");
const local = path.join(repo, ".local");
const pool = path.join(local, "worktrees");
const stat = (file) => lstatSync(file, { bigint: true, throwIfNoEntry: false });
const same = (a, b) => path.relative(a, b) === "";
const digest = (value) => createHash("sha256").update(JSON.stringify(value)).digest("hex");

class Blocked extends Error {}
function check(ok, reason) {
	if (!ok) throw new Blocked(reason);
}

function git(cwd, ...args) {
	const result = spawnSync("git", [
		"--no-pager", "--no-optional-locks", "--no-lazy-fetch",
		"-c", `core.hooksPath=${nullFile}`, "-c", "core.fsmonitor=false",
		"-c", "core.untrackedCache=false", "-c", "submodule.recurse=false",
		"-C", cwd, ...args,
	], {
		cwd: path.parse(cwd).root,
		windowsHide: true,
		encoding: "utf8",
		maxBuffer: 16 * 1024 * 1024,
		env: {
			PATH: process.env.PATH, SystemRoot: process.env.SystemRoot,
			GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: nullFile,
			GIT_TERMINAL_PROMPT: "0", GIT_NO_REPLACE_OBJECTS: "1", GIT_ALLOW_PROTOCOL: "",
		},
	});
	check(result.status === 0 && !result.stdout.includes("\uFFFD"), `Git ${args[0]} 核验或操作失败，请保留现场复查两端`);
	return result.stdout.replace(/\r?\n$/, "");
}

function inside(root, file) {
	const rel = path.relative(root, file);
	return !path.isAbsolute(rel) && !/^\.\.(?:[\\/]|$)/.test(rel);
}

function absolute(file) {
	return path.isAbsolute(file) && (!windows || /^[a-z]:[\\/]/i.test(file)) && !/[\p{Cc}]/u.test(file) && path.resolve(file) === file.replaceAll("/", path.sep);
}

function ordinary(file, directory = false) {
	const info = stat(file);
	check(directory ? info?.isDirectory() : info?.isFile() && info.nlink === 1n, "缺少普通文件或目录，或路径包含链接");
	check(info.ino && same(file, realpathSync.native(file)), "路径重定向或无法核验身份");
	return `${info.dev}:${info.ino}`;
}

function line(file) {
	ordinary(file);
	return readFileSync(file, "utf8").replace(/\r?\n$/, "");
}

function checkConfig(dir) {
	for (const name of ["config", "config.worktree"]) {
		const file = path.join(dir, name);
		if (!stat(file)) continue;
		ordinary(file);
		const keys = git(repo, "config", "--file", file, "--no-includes", "--name-only", "--list");
		check(!/^(?:include(?:if)?\.|filter\.|core\.(?:worktree|sparsecheckout|excludesfile|attributesfile)$|extensions\.(?:partialclone|relativeworktrees)$|remote\..*\.promisor$)/im.test(keys), "仓库有重定向、外部配置或特殊检出设置");
	}
}

function idle(dir) {
	check(!readdirSync(dir).some((s) => /(?:\.lock$|^(?:locked|MERGE_HEAD|CHERRY_PICK_HEAD|REVERT_HEAD|REBASE_HEAD|rebase-merge|rebase-apply|sequencer|BISECT_LOG|AUTO_MERGE|modules)$)/i.test(s)), "Git 操作未结束、已锁定或含子模块");
}

function repository() {
	check(absolute(repo) && path.dirname(repo) !== repo, "请从本机主仓库根目录运行");
	const id = ordinary(repo, true);
	ordinary(common, true);
	ordinary(path.join(common, "worktrees"), true);
	checkConfig(common);
	idle(common);
	check(same(repo, git(repo, "rev-parse", "--show-toplevel")) && same(common, git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")), "需要普通主仓库");
	for (const dir of [local, pool]) {
		if (stat(dir)) ordinary(dir, true);
		check(!stat(path.join(dir, ".git")), "目标父目录另有仓库");
	}
	check(!git(repo, "ls-files", "-z", "--", ".local"), "主仓库已跟踪 .local 下的内容");
	check(git(repo, "check-ignore", "--no-index", "--", ".local/") === ".local/", "主仓库须忽略 .local/");
	return id;
}

function registration(folder, other) {
	const pointer = line(path.join(folder, ".git"));
	const admin = path.normalize(pointer.slice(8));
	check(pointer.startsWith("gitdir: ") && absolute(pointer.slice(8)) && same(path.dirname(admin), path.join(common, "worktrees")), "非本仓库的直接工作树");
	const adminId = ordinary(admin, true);
	const reverse = line(path.join(admin, "gitdir"));
	check(absolute(reverse) && same(reverse, path.join(folder, ".git")) && line(path.join(admin, "commondir")) === "../..", "Git 双向登记不符，请保留两端");
	ordinary(path.join(admin, "index"));
	checkConfig(admin);
	idle(admin);
	const ref = line(path.join(admin, "HEAD"));
	check(ref.startsWith("ref: refs/heads/"), "仅接受本地分支，保留分离的 HEAD");
	const branch = ref.slice(16);
	check(!/^(?:main$|master$|bunny\/|orca\/|codex\/)/i.test(branch), "保留主分支或受管理的分支");
	check(!stat(path.join(common, "refs", "heads", `${branch}.lock`)), "分支已锁定");
	const head = git(folder, "rev-parse", "--verify", "HEAD^{commit}");
	check(same(common, git(folder, "rev-parse", "--path-format=absolute", "--git-common-dir")) && same(folder, git(folder, "rev-parse", "--show-toplevel")), "工作树所属仓库或目录不符");
	const rows = git(repo, "worktree", "list", "--porcelain", "-z").split("\0\0").filter(Boolean).map((r) => r.split("\0"));
	const field = `branch refs/heads/${branch}`;
	const entries = rows.filter((row) => row.includes(field));
	check(entries.length === 1 && entries[0].length === 3 && same(entries[0][0].slice(9), folder) && entries[0].includes(`HEAD ${head}`), "分支或提交登记不唯一、已锁定或待修剪");
	const others = [];
	for (const row of rows) {
		if (row === entries[0]) continue;
		const root = row[0].slice(9);
		check(absolute(root), "无法核验其他登记路径");
		if (same(root, repo)) continue;
		check(![folder, other].some((p) => inside(p, root) || inside(root, p)), "其他工作树已登记此路径或嵌套目录");
		others.push(root);
	}
	return { admin, adminId, branch, head, others };
}

// Never recurse through a junction. Inspect only the independently named target directory.
function dependency(folder, name, roots) {
	check(path.basename(name) === "node_modules", "保留非依赖链接");
	const target = readlinkSync(path.join(folder, name));
	check(absolute(target) && path.basename(target) === "node_modules" && !roots.some((root) => inside(root, target) || inside(target, root)), "依赖目标随工作树移动、相对或不固定");
	let dir = path.parse(target).root;
	for (const part of target.slice(dir.length).split(path.sep)) {
		dir = path.join(dir, part);
		check(stat(dir)?.isDirectory(), "依赖目标缺失或经由其他链接");
	}
	const id = ordinary(target, true);
	const ignoredPath = windows ? `${name}/` : name;
	check(git(folder, "check-ignore", "--no-index", "--", ignoredPath) === ignoredPath, "依赖联接未忽略");
	return { name, target, id };
}

function contents(folder, other, others) {
	const tracked = new Set();
	for (const row of git(folder, "ls-files", "--stage", "-v", "-z").split("\0").filter(Boolean)) {
		check(/^H 100(?:644|755) [0-9a-f]+ 0\t/.test(row), "隐藏索引、未合并记录、链接或子模块");
		tracked.add(row.slice(row.indexOf("\t") + 1));
	}
	const links = [];
	const hash = createHash("sha256");
	const source = folder.replaceAll("\\", "/").toLowerCase();
	function walk(relative) {
		for (const part of readdirSync(path.join(folder, relative)).sort()) {
			if (!relative && part === ".git") continue;
			const name = relative ? `${relative}/${part}` : part;
			const file = path.join(folder, name);
			const info = stat(file);
			check(part.toLowerCase() !== ".git" && info, "嵌套仓库或目录已变动");
			if (info.isSymbolicLink()) {
				check(!tracked.has(name), "跟踪文件变成链接");
				links.push(dependency(folder, name, [folder, other, pool, common, ...others]));
			} else if (info.isDirectory()) {
				check(same(file, realpathSync.native(file)), "目录重定向");
				hash.update(JSON.stringify([name, "dir"]));
				walk(name);
			} else {
				check(info.isFile() && info.nlink === 1n && tracked.delete(name), "含未跟踪、忽略文件或特殊文件");
				const data = readFileSync(file);
				check(!data.toString().replaceAll("\\\\", "/").replaceAll("\\", "/").toLowerCase().includes(source), "跟踪文件引用当前绝对路径");
				hash.update(JSON.stringify([name, data.length])).update(data);
			}
		}
	}
	walk("");
	check(!tracked.size, "跟踪文件缺失");
	// Untracked discovery by Git could traverse a junction on Windows. Only compare indexed files.
	for (const options of [[], ["--cached"]]) {
		check(!git(folder, "diff", ...options, "--no-ext-diff", "--no-textconv", "--name-only", "-z", "HEAD", "--"), "含暂存或未暂存改动");
	}
	return { files: hash.digest("hex"), links };
}

function inspect(name, rollback) {
	const repoId = repository();
	const sibling = path.join(path.dirname(repo), name);
	const destination = path.join(pool, name);
	check(!same(repo, sibling), "禁止移动主仓库");
	const outside = !!stat(sibling);
	check(outside !== !!stat(destination), "两端同时存在或均不存在，保留现场");
	const [folder, other] = outside ? [sibling, destination] : [destination, sibling];
	const treeId = ordinary(folder, true);
	const { admin, adminId, branch, head, others } = registration(folder, other);
	const identity = { repo, repoId, sibling, destination, treeId, admin, adminId, branch };
	const receipt = path.join(admin, "roamblocks-move.json");
	const previous = stat(receipt) ? JSON.parse(line(receipt)) : null;
	if (previous) {
		check(previous.identity === digest(identity) && typeof previous.rollback === "boolean" && /^[0-9a-f]{64}$/.test(previous.proof), "迁移记录与当前身份不符");
	} else {
		check(outside && !rollback && !stat(receipt), "缺少原始迁移记录，保留工作树");
	}
	const { files, links } = contents(folder, other, others);
	const snapshot = digest({ identity, head, files, links });
	const done = outside === rollback;
	const proof = digest({ snapshot, rollback, previous });
	const report = { ...identity, head, links, rollback, from: folder, to: other };
	return { receipt, snapshot, done, previous, proof, report };
}

function migrate(name, flags) {
	check(/^[\p{L}\p{N}_][\p{L}\p{N} ._&-]*$/u.test(name) && !/[ .]$/.test(name) && !/^(?:(?:con|prn|aux|nul|com\d|lpt\d)(?:\.|$)|(?:bunny|orca|codex)-)/i.test(name), "需要未受托管的单个兄弟目录名");
	const rollback = !!flags.rollback;
	const plan = inspect(name, rollback);
	if (plan.done) return { status: "already", ...plan.report };
	if (!flags.apply) return { status: "preview", ...plan.report, proof: plan.proof };
	check(flags.owned && flags.idle && flags.unbound, "逐棵核对归属、占用和会话路径绑定后再执行");
	check(!plan.report.links.length || flags.dependencies, "先核对固定依赖目标并确认 --dependencies");
	check(flags.apply === plan.proof, "预检摘要不符，请重新核对");
	const lock = path.join(common, "roamblocks-move.busy");
	writeFileSync(lock, String(process.pid), { flag: "wx" });
	try {
		if (!rollback) {
			for (const dir of [local, pool]) {
				if (!stat(dir)) mkdirSync(dir);
				ordinary(dir, true);
			}
		}
		const current = inspect(name, rollback);
		check(!current.done && current.proof === plan.proof, "预检后状态已变动");
		const { receipt, report } = current;
		// Persist intent before Git. Actual position and reciprocal pointers decide the result on restart.
		const temporary = `${receipt}.${randomUUID()}.tmp`;
		const { head, links, rollback: direction, from, to, ...identity } = report;
		writeFileSync(temporary, JSON.stringify({ identity: digest(identity), rollback: direction, proof: current.proof }), { flag: "wx", flush: true });
		renameSync(temporary, receipt);
		check(!stat(to) && ordinary(from, true) === report.treeId, "目录已变动");
		git(repo, "worktree", "move", "--", from, to);
		const after = inspect(name, rollback);
		check(after.done && after.snapshot === current.snapshot && after.previous?.proof === current.proof, "迁后核对不符，请保留现场");
		return { status: "moved", ...report };
	} finally {
		unlinkSync(lock);
	}
}

try {
	const { positionals, values } = parseArgs({
		allowPositionals: true,
		options: {
			rollback: { type: "boolean" }, apply: { type: "string" },
			owned: { type: "boolean" }, idle: { type: "boolean" },
			unbound: { type: "boolean" }, dependencies: { type: "boolean" },
		},
	});
	check(positionals.length === 1, "用法见 docs/历史工作树收纳.md，每次只核对一棵树");
	console.log(JSON.stringify(migrate(positionals[0], values)));
} catch (error) {
	const reason = error instanceof Blocked ? error.message : "无法核验参数、独占锁、文件或登记，请保留现场";
	console.error(JSON.stringify({ status: "blocked", reason }));
	process.exitCode = 1;
}
