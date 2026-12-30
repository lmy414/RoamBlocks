// 查询只读。配置、清除和解除暂停必须显式指定已有本机账本，不唤醒服务。
import { lstatSync, realpathSync } from "node:fs";
import { resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { pathToFileURL } from "node:url";
import { monthKey, monthRange, POLICIES, type Policy, splitProjectMonth, UsageStore } from "./usage.ts";

const HELP = [
	"用法：node coordinator/usage-cli.ts <账本文件> <命令>",
	"  task <任务编号>                     按任务汇总执行、初审、返工、复审与各项开销",
	"  project <项目编号> [YYYY-MM]        按项目汇总当月开销与各任务",
	"  calls [任务编号] [条数]             列出调用明细",
	"  budget <项目编号> [YYYY-MM] [任务编号]  只读预算判定，不写暂停",
	"  holds | notices                   查询暂停或最近一次同类通知",
	"  set <task|project|project-month> <键> <限额> [block|notify|record]",
	"  clear <task|project|project-month> <键>",
	"  release <task|project-month> <键>  只解除预算暂停，项目月份键为 项目编号:YYYY-MM",
].join("\n");

function change(file: string, command: "set" | "clear" | "release", args: string[]) {
	const [scope, key, raw, policy = "block"] = args;
	if (scope !== "task" && scope !== "project" && scope !== "project-month") throw Error("预算范围不合规");
	const parts = scope === "project-month" ? splitProjectMonth(key) : null;
	if (scope === "project-month" && (!parts || !monthRange(parts.month))) throw Error("月份不合规");
	if (!key || !/^[-\w.:@/+#]{1,200}$/.test(parts?.projectId ?? key)) throw Error("预算键不合规");
	if (command === "set") {
		if (
			args.length < 3 ||
			args.length > 4 ||
			!/^\d+(?:\.\d+)?$/.test(raw) ||
			!Number.isFinite(Number(raw)) ||
			!POLICIES.includes(policy as Policy)
		)
			throw Error("预算或超支策略不合规");
	} else if (args.length !== 2) throw Error("参数不合规");
	const info = lstatSync(file);
	if (!info.isFile() || info.nlink !== 1 || realpathSync(file) !== resolve(file)) throw Error("请指定本机账本文件");
	// 先确认是现有协调账本或用量库，避免在其他 SQLite 文件上初始化表。
	const db = new DatabaseSync(file);
	try {
		const known = db
			.prepare(
				"SELECT 1 FROM pragma_table_info('usage_calls') WHERE name='call_id' UNION ALL SELECT 1 FROM pragma_table_info('book') WHERE name='data'",
			)
			.get();
		if (!known) throw Error("无法识别账本");
		if (command === "release") {
			if (scope === "project") throw Error("请指定暂停的项目月份");
			const store = new UsageStore(db);
			store.release(scope, key);
			return JSON.stringify(store.holds());
		}
		const store = new UsageStore(db);
		if (command === "clear") store.clearBudget(scope, key);
		else if (scope === "task") store.setTaskBudget(key, Number(raw), policy as Policy);
		else if (scope === "project") store.setProjectBudget(key, Number(raw), policy as Policy);
		else if (parts) store.setProjectMonthBudget(parts.projectId, parts.month, Number(raw), policy as Policy);
		return JSON.stringify(store.budgetState(scope, key));
	} finally {
		db.close();
	}
}

export function main(argv: string[]): string {
	const [file, command, ...rest] = argv;
	if (!file || !command || command === "help") return HELP;
	if (command === "set" || command === "clear" || command === "release") return change(file, command, rest);
	const store = new UsageStore(file, { create: false });
	try {
		if (command === "notices") return JSON.stringify(store.notices(), null, 2);
		if (command === "task") {
			const [taskId] = rest;
			if (!taskId) return HELP;
			return JSON.stringify(store.taskSummary(taskId), null, 2);
		}
		if (command === "project") {
			const [projectId, month] = rest;
			if (!projectId) return HELP;
			return JSON.stringify(store.projectSummary(projectId, month), null, 2);
		}
		if (command === "calls") {
			const [taskId, limit] = rest;
			const parsed = limit === undefined ? undefined : Number(limit);
			if (parsed !== undefined && !Number.isSafeInteger(parsed)) return "条数不合规";
			return JSON.stringify(store.calls({ taskId, limit: parsed }), null, 2);
		}
		if (command === "budget") {
			const [projectId, month, taskId] = rest;
			if (!projectId) return HELP;
			const now = Date.now();
			const at = month === undefined || month === monthKey(now) ? now : monthRange(month)?.from;
			if (month !== undefined && at === undefined) return "月份不合规";
			return JSON.stringify(store.check({ projectId, taskId, at }), null, 2);
		}
		if (command === "holds") return JSON.stringify(store.holds(), null, 2);
		return HELP;
	} finally {
		store.close();
	}
}

const entry = process.argv[1];
if (entry) {
	const url = pathToFileURL(entry).href;
	// Windows 下盘符大小写可能不一致，两种写法都认。
	if (url === import.meta.url || url.toLowerCase() === import.meta.url.toLowerCase()) {
		try {
			console.log(main(process.argv.slice(2)));
		} catch {
			console.error("用量操作失败，请核对账本、月份、限额和命令参数。");
			process.exitCode = 1;
		}
	}
}
