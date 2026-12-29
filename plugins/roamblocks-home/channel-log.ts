import { realpathSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import type { Target } from "./wake.ts";

export const repository = "lmy414/RoamBlocks";
const stages = {
	queued: "排队",
	working: "执行",
	revise: "返工",
	audit: "独立审查",
	test: "隔离测试",
	candidate: "待批准",
	evidence: "补充证据",
	shipping: "PR 门禁",
	merged: "已合并",
	stage: "准备发布",
	activate: "激活",
	finish: "交付核验",
	done: "已完成",
	cancelled: "已取消",
	blocked: "受阻",
};
const kinds = {
	issue: "Issue",
	pr: "PR",
	ci: "CI",
	review: "PR 审查",
	comment: "评论",
	commit: "提交",
	candidate: "待批准",
	blocked: "任务受阻",
	done: "交付完成",
	cancelled: "任务取消",
	outage: "异常",
};
const actions = {
	opened: "新建",
	updated: "更新",
	reopened: "重开",
	merged: "已合并",
	closed: "关闭",
	created: "新增",
	edited: "编辑",
	approved: "批准",
	dismissed: "撤销",
	changes_requested: "要求修改",
	commented: "已评论",
	pushed: "推送",
	force_pushed: "强推",
	queued: "排队",
	in_progress: "执行中",
	completed: "结束",
	success: "通过",
	failure: "失败",
	cancelled: "取消",
	timed_out: "超时",
	skipped: "跳过",
	neutral: "中性",
	waiting: "等待",
	action_required: "需要操作",
	check: "同步失败",
	"decision-failed": "决定执行失败",
};
const decisions = {
	dismiss: "忽略",
	hold: "暂缓",
	assign: "派单",
	file: "登记问题",
	approve: "批准",
	revise: "返工",
	resume: "恢复",
};
const failures = ["GitHub 同步失败", "任务推进失败", "会话投递未确认，自动重试", "本机发布未完成，自动操作暂停"];
function label(labels: Record<string, string>, key: unknown) {
	return typeof key === "string" && Object.hasOwn(labels, key) ? labels[key] : "";
}
function positive(value: unknown, max = 2147483647) {
	return typeof value === "number" && Number.isSafeInteger(value) && value > 0 && value <= max ? value : 0;
}
const timestamp = (v: unknown) => positive(v, 8640000000000000);
function eventTime(v: unknown) {
	return typeof v === "string" && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{3})?Z$/.test(v) ? timestamp(Date.parse(v)) : 0;
}

// No Journal/Ledger constructors here. Both initialize tables and may create missing files.
export function readLedger<T>(file: string, project: (db: DatabaseSync) => T) {
	if (realpathSync(file) !== file) throw Error("账本路径已变化");
	const db = new DatabaseSync(file, { readOnly: true, timeout: 150 });
	try {
		db.exec("PRAGMA trusted_schema=OFF; BEGIN");
		return project(db);
	} finally {
		db.close();
	}
}

// Project only the report outcome. Neither the chat history nor the report text leaves SQLite.
function reports(home: string, { owner, botId, projectId, root }: Target & { root: string }) {
	return readLedger(join(home, "tasks.sqlite"), (db) => {
		const book = db
			.prepare(`SELECT 1 FROM book WHERE id=1 AND data->>'owner'=? AND data->>'root'=?`)
			.get(owner, root);
		if (!book) throw Error("任务归属已变化");
		return db
			.prepare(`SELECT t.value->>'id' AS task, t.value->>'worker' AS worker, t.value->>'round' AS round,
			t.value->>'$.delivery.automation.request' AS request, t.value->>'$.delivery.issues[0]' AS issue,
			(SELECT max(s.value->>'at') FROM json_each(t.value,'$.steps') s WHERE s.value->>'round'=t.value->>'round'
				AND substr(s.value->>'text',1,5)='执行回报'||char(10)) AS reportedAt,
			t.value->>'state' AS state, json_type(t.value,'$.report')='text' AS reported, t.value->>'failed' AS failed
			FROM book, json_each(book.data,'$.tasks') AS t WHERE book.id=1 AND t.value->>'assignerSessionId'=?
			AND t.value->>'botId'=? AND t.value->>'projectId'=? AND t.value->>'$.target.bot.id'=? AND t.value->>'$.target.id'=?
			AND json_type(t.value,'$.delivery.automation.request')='text'`)
			.all(root, botId, projectId, botId, projectId);
	});
}

// Only exact outcomes from ship.mjs are displayable. Other reasons can contain arbitrary report text.
function shipping(reason: unknown) {
	if (reason === "等待 GitHub 要求的审查") return "待审查";
	if (
		[
			"等待当前提交的检查",
			"等待与当前任务对应的工作流记录",
			"等待当前 PR 的 CI 和 issue-link",
			"等待 PR 编辑后的 issue-link",
			"等待指定工作流的全部检查",
			"已更新截图，等待 GitHub 重新检查",
			"PR 正文已变更，等待重新检查",
		].includes(String(reason))
	)
		return "等 CI";
	return "PR 门禁";
}

// Only the fixed scheduler waits from coordinator/ledger.ts queueReasons are displayable. Other reasons can contain arbitrary text.
const queueWaits = new Set([
	"同一 Issue 已有任务，等待原任务释放",
	"同一文件已有任务，等待原任务释放",
	"两项并行任务尚未释放",
	"手工任务仍占用资源或缺少安全放行依据",
]);
function queuedWait(reason: unknown) {
	return typeof reason === "string" && queueWaits.has(reason) ? reason : "";
}
function tasks(db: DatabaseSync, receipts: ReturnType<typeof reports>) {
	const steps = db.prepare(
		`SELECT at, phase FROM history WHERE issue=? AND value->>'request'=? ORDER BY rowid DESC LIMIT 12`,
	);
	return db
		.prepare(`SELECT issue, value->>'phase' AS phase, value->>'pr' AS pr, value->>'round' AS round,
		value->>'task' AS task, value->>'request' AS request, value->>'worker' AS worker,
		value->>'reason' AS reason, value->>'$.review.decision' AS review, json_array_length(value,'$.tests.checks') AS checks
		FROM jobs ORDER BY phase IN ('done','cancelled'),
		(SELECT max(rowid) FROM history WHERE history.issue=jobs.issue) DESC LIMIT 20`)
		.all()
		.map((row) => {
			const issue = positive(row.issue);
			const round = positive(row.round);
			const receipt = receipts.find(
				(t) =>
					typeof row.task === "string" &&
					row.task.length > 0 &&
					typeof row.worker === "string" &&
					row.worker.length > 0 &&
					typeof row.request === "string" &&
					row.request.length > 0 &&
					t.task === row.task &&
					t.worker === row.worker &&
					t.request === row.request &&
					t.issue === issue &&
					t.round === round,
			);
			const state = label(
				{
					queued: "排队中",
					running: "执行中",
					pending: "回报暂存",
					review: "待验收",
					blocked: "受阻",
					closed: "已验收",
				},
				receipt?.state,
			);
			return {
				issue,
				round,
				pr: positive(row.pr),
				phase: label(stages, row.phase) || "未知阶段",
				...(row.phase === "shipping" ? { gate: shipping(row.reason) } : {}),
				...(row.phase === "queued" && queuedWait(row.reason) ? { gate: queuedWait(row.reason) } : {}),
				...(receipt &&
				typeof receipt.task === "string" &&
				/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/.test(receipt.task)
					? { task: receipt.task, reportedAt: timestamp(receipt.reportedAt) }
					: {}),
				state,
				report: receipt?.reported ? (receipt.failed ? "执行失败" : "已回报") : "",
				review: label({ pass: "通过", revise: "返工", hold: "暂缓" }, row.review),
				checks: positive(row.checks),
				steps: steps
					.all(issue, row.request)
					.reverse()
					.map((r) => ({ at: timestamp(r.at), phase: label(stages, r.phase) || "未知阶段" })),
			};
		});
}

// Unmarked rows predate channels. Only the fixed GitHub source can share their history.
const fromGitHub = `((json_type(item,'$.channel') IS NULL AND json_type(item,'$.source') IS NULL)
	OR (item->>'channel'='github' AND item->>'source'=:repository))`;

// Match the main chat's heldIssues and otherHolds. A comment can raise a separate
// risk even when the Issue gets assigned. Only task notices follow Issue progress.
function events(db: DatabaseSync, jobs: ReturnType<typeof tasks>) {
	const rows = db
		.prepare(`WITH recent AS (SELECT rowid FROM inbox WHERE ${fromGitHub} ORDER BY rowid DESC LIMIT 30),
		visible AS (SELECT * FROM recent UNION SELECT rowid FROM inbox WHERE decision IS NULL
			UNION SELECT rowid FROM inbox WHERE decision->>'action'='hold')
		SELECT rowid AS seq, sent, handled, decision IS NULL AS pending, decision->>'action' AS choice,
		item->>'$.data.state' AS issueState, json_array_length(decision,'$.paths') AS scopes,
		item->>'$.data.review.decision' AS review, json_array_length(item,'$.data.checks') AS checks,
		item->>'kind' AS kind, item->>'action' AS action, item->>'number' AS number, item->>'at' AS at,
		(SELECT v FROM meta WHERE k='command-'||inbox.rowid) AS errors,
		CASE WHEN decision->>'action'='hold' AND item->>'kind' IN ('blocked','candidate')
			AND item->>'id' IS NOT NULL THEN (
			SELECT item->>'id'=printf('%s:%s:%d:%s:%s:%d', value->>'phase', value->>'request',
				value->>'round', value->>'phase', value->>'head', value->>'attempt')
			FROM jobs WHERE issue=item->>'number' AND value->>'request' IS NOT NULL
			AND value->>'round'>0 AND value->>'attempt'>0) END AS currentNotice,
		CASE WHEN decision->>'action'='hold' AND item->>'kind' IN ('issue','candidate','blocked')
			THEN (SELECT value->>'phase' FROM jobs WHERE issue=item->>'number'
			AND ((json_type(value,'$.key')='integer' AND value->>'key'>inbox.rowid)
			OR item->>'kind' IN ('candidate','blocked'))) END AS stage
		FROM inbox WHERE rowid IN visible AND ${fromGitHub} ORDER BY rowid DESC`)
		.all({ repository });
	const oldest = rows.findLast((row) => row.choice === "hold");
	const resolved = new Map<number, number>();
	const taskResolved = new Map<number, number>();
	if (oldest) {
		const later = db
			.prepare(`SELECT item->>'number' AS issue, max(rowid) AS seq,
			max(rowid) FILTER (WHERE item->>'kind'<>'issue') AS taskSeq FROM inbox
			WHERE rowid>:after AND ${fromGitHub} AND (
				item->>'kind' IN ('done','cancelled') OR (item->>'kind'='issue'
				AND (item->>'action'='closed' OR item->>'$.data.state'='closed')) OR
				(item->>'kind' IN ('issue','candidate','blocked') AND handled=1
				AND decision->>'action' IN ('assign','approve','resume','revise','dismiss','hold')
				AND COALESCE((SELECT CAST(v AS INTEGER) FROM meta WHERE k='command-'||inbox.rowid),0)<3))
			GROUP BY issue`)
			.all({ repository, after: oldest.seq });
		for (const row of later) {
			const issue = positive(row.issue);
			if (!issue) continue;
			resolved.set(issue, positive(row.seq));
			taskResolved.set(issue, positive(row.taskSeq));
		}
	}
	return rows
		.map((row) => {
			const seq = positive(row.seq);
			const number = positive(row.number);
			const pr = ["pr", "review", "ci"].includes(String(row.kind));
			const job =
				number &&
				label(kinds, row.kind) &&
				jobs.find((j) => (pr ? j.pr : j.issue) === number || (row.kind === "comment" && j.pr === number));
			const held = row.choice === "hold";
			const moved =
				label(stages, row.stage) &&
				(row.kind === "issue"
					? row.stage !== "queued"
					: row.stage !== "blocked" && (row.stage !== "candidate" || row.kind !== "candidate"));
			const followsIssue = row.kind === "issue" || row.kind === "candidate" || row.kind === "blocked";
			// Dismissing an Issue update cannot resolve a blocked job or a candidate review.
			const resolutions = row.kind === "issue" ? resolved : taskResolved;
			// A current notice follows flow.noticeId, even before the first commit (empty head).
			const released =
				held &&
				followsIssue &&
				(row.currentNotice === null ? !!moved || (resolutions.get(number) ?? 0) > seq : !row.currentNotice);
			const pending = !!row.pending || (held && !released);
			const result = held
				? released
					? "已解除"
					: "待人工决策"
				: row.pending
					? row.sent
						? "待决策"
						: "待处理"
					: Number(row.errors) >= 3
						? "处理失败"
						: row.handled
							? "已处理"
							: "待执行";
			return {
				seq,
				at: eventTime(row.at),
				kind: label(kinds, row.kind) || "其他事件",
				action: label(actions, row.action),
				number,
				issue: job ? job.issue : 0,
				phase: job ? job.phase : "",
				decision: label(decisions, row.choice),
				basis: [
					row.kind === "issue" && label({ open: "Issue 开放", closed: "Issue 已关闭" }, row.issueState),
					row.choice === "assign" && positive(row.scopes, 12) && `核准范围 ${positive(row.scopes, 12)} 个文件`,
					["candidate", "blocked", "done"].includes(String(row.kind)) &&
						label({ pass: "独立审查通过", revise: "独立审查要求返工", hold: "独立审查暂缓" }, row.review),
					positive(row.checks) && `${positive(row.checks)} 项检查`,
				]
					.filter(Boolean)
					.join("，"),
				result,
				pending,
			};
		})
		.filter((row, index) => index < 30 || row.pending);
}

export function channelLog(home: string, target: Target & { root: string }) {
	return readLedger(join(home, "github-loop", "events.sqlite"), (db) => {
		const meta = (key: string) =>
			JSON.parse(String(db.prepare("SELECT v FROM meta WHERE k=?").get(key)?.v ?? "null"));
		const binding = meta("channelBinding");
		if (
			!binding ||
			binding.repository !== repository ||
			binding.owner !== target.owner ||
			binding.botId !== target.botId ||
			binding.projectId !== target.projectId
		)
			throw Error("渠道归属已变化");
		const jobs = tasks(db, reports(home, target));
		const error = meta("error");
		const records = events(db, jobs);
		return {
			heartbeat: timestamp(meta("heartbeat")),
			lastPoll: timestamp(meta("lastPoll")),
			failures: positive(meta("failures")),
			error: failures.includes(error) ? String(error) : error ? "渠道异常" : "",
			pending: records.filter((row) => row.pending).length,
			events: records,
			jobs,
		};
	});
}
export type ChannelLog = ReturnType<typeof channelLog>;
