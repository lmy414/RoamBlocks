// 安全回收已整合的闲置工作树。
//
// 只做两件事：把目录迁移到隔离区，再让 Git 注销登记。不删除任何文件、不删除分支或历史。
// 默认演练；加 --apply 才执行。回收前逐项核对：
//   1. 该树的 HEAD 已并入 --base（默认 HEAD），即提交全部可达；
//   2. 工作区干净（无已跟踪改动、无未跟踪文件）；
//   3. 路径不在 --keep 名单，也不在绑定文件里；
//   4. 路径不在 Orca 工作区目录下（除非 --allow-orca）；
//   5. 目录真实存在且不是符号链接。
//
// 用法：
//   node scripts/reclaim-worktrees.mjs                     演练
//   node scripts/reclaim-worktrees.mjs --apply             执行
//   node scripts/reclaim-worktrees.mjs --base main --keep C:/example/bunny-xxx
//   node scripts/reclaim-worktrees.mjs --bindings bindings.json --quarantine .local/m4-quarantine
import { execFileSync } from "node:child_process";
import { existsSync, lstatSync, mkdirSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import path from "node:path";
import { parseArgs } from "node:util";

const { values } = parseArgs({
	options: {
		apply: { type: "boolean", default: false },
		base: { type: "string", default: "HEAD" },
		quarantine: { type: "string", default: ".local/m4-quarantine" },
		keep: { type: "string", multiple: true, default: [] },
		bindings: { type: "string" },
		"allow-orca": { type: "boolean", default: false },
	},
});

const repo = process.cwd();
const quarantine = path.resolve(repo, values.quarantine);
const git = (args, cwd = repo) =>
	execFileSync("git", ["--no-pager", "-C", cwd, ...args], { encoding: "utf8", maxBuffer: 64 * 1024 * 1024, windowsHide: true }).trim();
const gitOk = (args, cwd = repo) => {
	try {
		git(args, cwd);
		return true;
	} catch {
		return false;
	}
};

const norm = (p) => path.resolve(p).replace(/\\/g, "/").toLowerCase();
const keep = new Set(values.keep.map(norm));
const bindings = new Set();
if (values.bindings) {
	const data = JSON.parse(readFileSync(values.bindings, "utf8"));
	for (const entry of Array.isArray(data) ? data : data.folders ?? []) bindings.add(norm(typeof entry === "string" ? entry : entry.folder));
}

const raw = git(["worktree", "list", "--porcelain"]);
const trees = [];
let current = null;
for (const line of raw.split("\n")) {
	if (line.startsWith("worktree ")) {
		current = { path: line.slice("worktree ".length) };
		trees.push(current);
	} else if (current && line.startsWith("HEAD ")) current.head = line.slice("HEAD ".length);
	else if (current && line.startsWith("branch ")) current.branch = line.slice("branch ".length);
	else if (current && line.startsWith("detached")) current.detached = true;
}

const report = [];
for (const tree of trees) {
	const item = { path: tree.path, head: tree.head, branch: tree.branch ?? "detached", verdict: "", reason: "", moved: "" };
	if (norm(tree.path) === norm(repo)) {
		item.verdict = "skip";
		item.reason = "主仓库目录";
		report.push(item);
		continue;
	}
	if (keep.has(norm(tree.path)) || bindings.has(norm(tree.path))) {
		item.verdict = "skip";
		item.reason = "在保留名单或绑定记录中";
		report.push(item);
		continue;
	}
	if (!values["allow-orca"] && /\/orca\/workspaces\//i.test(tree.path.replace(/\\/g, "/"))) {
		item.verdict = "skip";
		item.reason = "位于 Orca 工作区目录，需用 orca worktree rm 处理";
		report.push(item);
		continue;
	}
	if (!existsSync(tree.path)) {
		item.verdict = "skip";
		item.reason = "目录不存在（陈旧登记，可用 git worktree prune 清理）";
		report.push(item);
		continue;
	}
	if (lstatSync(tree.path).isSymbolicLink()) {
		item.verdict = "skip";
		item.reason = "目录是符号链接";
		report.push(item);
		continue;
	}
	if (!gitOk(["merge-base", "--is-ancestor", tree.head, values.base])) {
		item.verdict = "skip";
		item.reason = `HEAD 未并入 ${values.base}`;
		report.push(item);
		continue;
	}
	const dirty = git(["status", "--porcelain"], tree.path);
	if (dirty) {
		item.verdict = "skip";
		item.reason = "工作区不干净";
		report.push(item);
		continue;
	}
	item.verdict = "reclaim";
	report.push(item);
}

const targets = report.filter((r) => r.verdict === "reclaim");
if (values.apply && targets.length) {
	mkdirSync(quarantine, { recursive: true });
	for (const item of targets) {
		const tagName = item.path.replace(/^[A-Za-z]:\//, "").replace(/[/:\\]/g, "_");
		const dest = path.join(quarantine, tagName);
		if (existsSync(dest)) {
			item.verdict = "skip";
			item.reason = `隔离区已存在同名目录：${dest}`;
			continue;
		}
		renameSync(item.path, dest);
		item.moved = dest;
	}
	git(["worktree", "prune"]);
	const receipt = {
		at: new Date().toISOString(),
		base: values.base,
		quarantine,
		items: report,
	};
	writeFileSync(path.join(quarantine, `receipt-${Date.now()}.json`), `${JSON.stringify(receipt, null, 1)}\n`, "utf8");
}

for (const item of report) {
	const tail = item.moved ? ` → ${item.moved}` : item.reason ? `（${item.reason}）` : "";
	console.log(`${item.verdict.padEnd(8)} ${item.path} [${item.branch} @ ${item.head.slice(0, 7)}]${tail}`);
}
console.log(`\n共 ${trees.length} 棵，待回收 ${targets.length} 棵，${values.apply ? "已执行" : "演练（加 --apply 执行）"}`);
