import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { existsSync } from "node:fs";
import { join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { setTimeout as delay } from "node:timers/promises";
import { clean, queueReasons } from "../coordinator/ledger.ts";
import * as flow from "./flow.mjs";
import { Journal, ordinary, repoName } from "./journal.mjs";
import { active, layout } from "./local.mjs";
import { scheduleOnce } from "./schedule.mjs";

const hash = (...fields) =>
	createHash("sha256").update(JSON.stringify(fields)).digest("hex");
const number = (n) => Number.isSafeInteger(n) && n > 0 && n <= 999999999;
const fresh = (at, ms) =>
	Number.isSafeInteger(at) && Date.now() >= at && Date.now() - at <= ms;
const unavailable = "未登记新任务。监听或同步不可用，请恢复后查询任务。";
const changed = "未登记新任务。Issue 或主线已变化，请核对最新状态后重新交办。";
const conflict = "未登记新任务。该 Issue 已有任务或派单决定，请先查询任务。";
const pending = "已登记派单决定，等待监听核验 Issue 和主线，尚未确认正式任务。";
const phases = new Map(
	Object.entries({
		queued: "等待调度",
		working: "开发中",
		audit: "独立审查",
		test: "验证中",
		revise: "返工中",
		candidate: "等待审查决定",
		blocked: "等待处理阻塞",
		evidence: "补充证据",
		shipping: "PR 门禁",
		merged: "核验合并",
		stage: "准备发布",
		activate: "等待站长升级并核验回执",
		finish: "核对回执",
		done: "已完成",
		cancelled: "已取消",
	}),
);
const states = new Map(
	Object.entries({
		queued: "排队",
		running: "执行中",
		pending: "等待回报",
		review: "等待验收",
		blocked: "等待处理阻塞",
		closed: "已结束",
	}),
);

function validText(field) {
	return (
		typeof field === "string" &&
		field.length > 0 &&
		field === field.trim() &&
		!/[\p{C}\p{Zl}\p{Zp}]/u.test(field) &&
		clean(field) === field
	);
}

function orderOf(order) {
	const { issue, paths, goal, acceptance } = order;
	if (Object.hasOwn(order, "recheck")) {
		if (
			number(issue) &&
			order.recheck === true &&
			Object.keys(order).length === 2
		)
			return { recheck: true };
		return;
	}
	if (!number(issue) || !validText(goal)) return;
	if (paths === undefined && acceptance === undefined && goal.length <= 2000)
		return { goal };
	if (
		!validText(acceptance) ||
		!Array.isArray(paths) ||
		!paths.length ||
		paths.length > 12 ||
		!paths.every((file) => ordinary(file) && file.length <= 240) ||
		new Set(paths.map((file) => file.normalize().toLowerCase())).size !==
			paths.length
	)
		return;
	const note = `目标：${goal}\n验收：${acceptance}`;
	if (note.length <= 4000) return { action: "assign", note, paths };
}

function available(db) {
	return (
		fresh(db.read("heartbeat"), 15_000) &&
		fresh(db.read("lastPoll"), 150_000) &&
		db.read("failures") === 0 &&
		!db.read("error")
	);
}

export function snapshot(db, issue) {
	const cursor = db.read("cursor");
	const event = cursor?.open?.[issue];
	const main = cursor?.heads?.["ref:main"];
	if (
		!cursor?.ready ||
		typeof main !== "string" ||
		!/^[a-f0-9]{40}$/.test(main) ||
		/^0+$/.test(main) ||
		event?.kind !== "issue" ||
		event.number !== issue ||
		event.data?.number !== issue ||
		event.data.pull_request ||
		event.data.state !== "open" ||
		typeof event.data.updated_at !== "string" ||
		!Number.isFinite(Date.parse(event.data.updated_at)) ||
		!event.id
	)
		return;
	return { main, id: event.id, revision: event.data.updated_at };
}

function matches(task, proof) {
	return task.botId === proof.botId && task.projectId === proof.projectId;
}

// Match flow.notice's exact attempt, including an empty head for blocks before the first commit.
function blockedId(job) {
	return [
		"blocked",
		job.request,
		job.round,
		"blocked",
		job.head,
		job.attempt,
	].join(":");
}

// Legacy rows in this repository's Journal have no source. Never infer a
// channel or repository from the external payload under data.
const localEvent = `((json_type(item,'$.channel') IS NULL AND json_type(item,'$.source') IS NULL)
	OR (item->>'channel'='github' AND item->>'source'=:repo))`;

export function heldNotice(db, job) {
	if (
		job?.phase !== "blocked" ||
		!job.request ||
		!number(job.issue) ||
		!number(job.attempt)
	)
		return;
	const id = blockedId(job);
	const row = db.db
		.prepare(`SELECT 1 FROM inbox WHERE id=? AND sent=1 AND ${localEvent}
		AND json_extract(item,'$.kind')='blocked' AND json_extract(item,'$.number')=?
		AND json_extract(decision,'$.action')='hold'`)
		.get({ repo: repoName }, id, job.issue);
	if (row) return id;
}

function scopedTask(tasks, job) {
	return tasks.find(
		(t) =>
			t.id === job.task &&
			t.delivery?.automation?.request === job.request &&
			t.delivery?.issues?.[0] === job.issue,
	);
}

// The monitor marks a job working when the Ledger accepts it. A worker may still be queued.
function phase(job, task) {
	if (job.plan && job.phase === "queued" && job.errors)
		return "派发未确认，已保留请求等待核对";
	if (job.plan && job.phase === "candidate")
		return job.tests?.screenshot || job.uiImage ? "等待私人监听看图核对脱敏" : "独立审查和检查通过，等待核准";
	if (job.plan && job.phase === "finish" && !job.deliveryCheck)
		return "已核验合并，等待监听核实交付";
	if (
		job.phase === "queued" &&
		Object.values(queueReasons).includes(job.reason)
	)
		return phases.get(job.phase) + "，" + job.reason;
	if (job.phase === "working" && task) {
		if (task.state === "review") return "等待独立审查";
		return states.get(task.state) ?? "状态待核对";
	}
	return phases.get(job.phase);
}

// A receipt always follows its own inbox key, even after a later job replaces jobs[issue].
export function receipt(db, readTasks, proof, saved) {
	const { issue, key, main } = saved;
	let brief = saved.brief;
	if (saved.review) {
		const row = db.db
			.prepare("SELECT decision,sent FROM inbox WHERE rowid=? AND id=?")
			.get(key, saved.review);
		if (!row) return "交办记录缺失，请核对监听记录。";
		if (!row.decision && saved.order)
			return `#${issue} 交办已登记，等待项目统筹核对，尚未派单。`;
		if (!row.decision)
			return `#${issue} 交办已登记，${row.sent ? "已投递" : "等待投递"}，待监听会话核对验收和文件范围，尚未派单。`;
		const decision = JSON.parse(row.decision);
		if (decision.action !== "assign") return `#${issue} 已核对，未派单。`;
		brief = hash(decision.note, decision.paths);
	}
	if (db.db.prepare("SELECT 1 FROM inbox WHERE rowid=? AND handled=0").get(key))
		return pending;
	const job = JSON.parse(
		db.db
			.prepare(
				"SELECT value FROM history WHERE issue=? AND json_extract(value,'$.key')=? ORDER BY rowid DESC LIMIT 1",
			)
			.get(issue, key)?.value ?? "null",
	);
	if (!job) return "登记已结束，未确认正式任务，请核对监听记录。";
	if (job.phase === "cancelled")
		return `#${issue} 已取消，未派发新任务。请核对 Issue 和已有工作树。`;
	if (!job.task && job.plan)
		return `#${issue} ${phase(job)}，尚未确认正式任务。`;
	if (!job.task)
		return job.phase === "queued" && db.job(issue)?.key === key
			? pending
			: `#${issue} 监听受阻，未确认正式任务。`;
	const task = readTasks().find((t) => t.id === job.task);
	const automation = task?.delivery?.automation;
	if (
		!task ||
		!matches(task, proof) ||
		job.issue !== issue ||
		job.key !== key ||
		job.revision !== saved.revision ||
		!job.request ||
		!/^[a-f0-9]{40}$/.test(job.base) ||
		!phases.has(job.phase) ||
		task.worker !== job.worker ||
		!task.brief?.endsWith(`\n${job.brief}`) ||
		task.delivery?.issues?.length !== 1 ||
		task.delivery.issues[0] !== issue ||
		!automation ||
		automation.request !== job.request ||
		automation.base !== job.base ||
		JSON.stringify(automation.paths) !== JSON.stringify(job.paths) ||
		hash(job.brief, job.paths) !== brief
	)
		return "登记与正式任务不匹配，请核对监听记录。";
	const moved =
		main === job.base ? "" : "受理时同步的主线与交办时不同，请核对基线。";
	return `#${issue} 正式任务已受理，${phase(job, task)}。${moved}`;
}

// Issue holds are handled immediately, often before there is a job. Replay only
// effective decisions and terminal events, independently of the recent inbox limit.
function heldIssues(db) {
	const held = new Map();
	const events =
		db.db.prepare(`SELECT i.rowid AS key, i.id GLOB 'owner-order:*' AS direct,
		json_extract(i.item,'$.number') AS issue, json_extract(i.item,'$.kind') AS kind,
		json_extract(i.item,'$.action') AS action, json_extract(i.item,'$.data.state') AS state,
		json_extract(i.decision,'$.action') AS decision
		FROM inbox i LEFT JOIN meta m ON m.k='command-' || i.rowid
		WHERE ${localEvent} AND json_type(i.item,'$.number')='integer' AND (
			kind IN ('done','cancelled') OR (kind='issue' AND (action='closed' OR state='closed'))
			OR (kind IN ('issue','candidate','blocked') AND i.handled=1
				AND COALESCE(json_extract(m.v,'$'),0)<3
				AND json_extract(i.decision,'$.action') IN ('assign','approve','resume','revise','dismiss','hold'))
		) ORDER BY i.rowid`);
	for (const {
		key,
		direct,
		issue,
		kind,
		action,
		state,
		decision,
	} of events.iterate({ repo: repoName })) {
		if (!number(issue)) continue;
		if (
			kind === "issue" &&
			decision === "hold" &&
			action !== "closed" &&
			state !== "closed"
		)
			held.set(issue, { key, direct });
		else held.delete(issue);
	}
	return held;
}

// Job notices and Issue holds have their own resolution rules above. Other
// reviews may have no number at all. Return at most one line per known kind.
const reviewLabels = new Map([
	["commit", "提交审查"],
	["pr", "PR"],
	["review", "审查意见"],
	["comment", "评论"],
	["ci", "CI"],
	["outage", "监听异常"],
	["done", "交付结果"],
	["cancelled", "任务取消"],
]);

function otherHolds(db) {
	const counts = db.db
		.prepare(`SELECT json_extract(item,'$.kind') AS kind, COUNT(*) AS n
		FROM inbox WHERE handled=1 AND json_extract(decision,'$.action')='hold'
		AND ${localEvent} AND kind IN (${Array.from(reviewLabels, () => "?").join(",")}) GROUP BY kind`)
		.all({ repo: repoName }, ...reviewLabels.keys());
	return counts.map(({ kind, n }) => {
		const label = reviewLabels.get(kind);
		return `另有 ${n} 条${kind === "pr" || kind === "ci" ? ` ${label} ` : label}待决策。`;
	});
}

// Nothing supplied by an issue, a worker, or a reviewer belongs in the tool output.
export function summary(db, tasks, proof) {
	const rows = [];
	const held = [];
	const issuesOnHold = heldIssues(db);
	const scoped = tasks.filter((t) => matches(t, proof));
	const jobs = db.jobs();
	for (const job of jobs) {
		if (!number(job.issue) || !phases.has(job.phase)) continue;
		const task = scopedTask(scoped, job);
		if (job.task && !task) continue;
		const hold = issuesOnHold.get(job.issue);
		if (
			hold &&
			Number.isSafeInteger(job.key) &&
			job.key > hold.key &&
			job.phase !== "queued"
		)
			issuesOnHold.delete(job.issue);
		if (number(job.plan?.deferred))
			held.push(`#${job.issue} 另有 ${job.plan.deferred} 项建议待站长决定。`);
		const round = number(job.round) ? `，第 ${job.round} 轮` : "";
		if (flow.pendingRecheck(db, job)) {
			rows.push(`#${job.issue} 统筹正在重新核对阻塞依据${round}。原决定仍有效。`);
			continue;
		}
		if (heldNotice(db, job)) {
			held.push(
				`#${job.issue} 阻塞已暂缓，待决策${round}。站长可发送“重新核对 #${job.issue}”提醒重审。`,
			);
			continue;
		}
		rows.push(`#${job.issue} ${phase(job, task)}${round}`);
	}
	for (const [issue, { direct }] of issuesOnHold)
		held.push(`#${issue} ${direct ? "交办" : "Issue "}已暂缓，待决策。`);
	for (const t of scoped) {
		if (t.delivery?.automation || !states.has(t.state)) continue;
		const issues = t.delivery?.issues
			?.filter(number)
			.map((n) => `#${n}`)
			.join("、");
		if (issues) rows.push(`${issues} 页面交办，${states.get(t.state)}`);
	}
	const assigned = db.db.prepare(`SELECT json_extract(item,'$.number') AS issue
		FROM inbox WHERE handled=0 AND json_extract(decision,'$.action')='assign'
		AND json_extract(item,'$.kind')='issue' AND ${localEvent}`);
	for (const { issue } of assigned.iterate({ repo: repoName })) {
		if (number(issue)) rows.push(`#${issue} 等待监听受理`);
	}
	const decisions = db.db
		.prepare(`SELECT id, json_extract(item,'$.kind') AS kind, json_extract(item,'$.number') AS issue
		FROM inbox WHERE decision IS NULL AND handled=0 AND ${localEvent}
		AND json_extract(item,'$.kind') IN ('issue','candidate','blocked','outage') ORDER BY rowid DESC LIMIT 40`)
		.all({ repo: repoName });
	const labels = new Map([
		["issue", "Issue 待核对"],
		["candidate", "等待审查决定"],
		["blocked", "等待处理阻塞"],
		["outage", "监听异常待核对"],
	]);
	for (const { id, kind, issue } of decisions) {
		if (id.startsWith("owner-order:") && number(issue))
			rows.push(`#${issue} 交办待核对验收和文件范围`);
		else if (labels.has(kind))
			rows.push((number(issue) ? `#${issue} ` : "") + labels.get(kind));
	}
	return (
		[...new Set([...rows, ...held, ...otherHolds(db)])].slice(-50).join("\n") ||
		"暂无项目任务或待决策事项。"
	);
}

// Bind the active grant on both sides of the live challenge. Only scheduleOnce
// creates executable exceptions. A legacy consent note never acquires a time.
function moveOnce(db, proof, id, grant) {
	const { order, projectId, entry, submission } = proof;
	const { planId, occurrence, at } = order;
	if (!grant?.enabled || !grant.planner?.enabled || !/^[\w-]{1,64}$/.test(planId) ||
		typeof planId !== "string" || !Number.isSafeInteger(occurrence) || !Number.isSafeInteger(at) ||
		Object.keys(order).some((k) => !["kind", "planId", "occurrence", "at"].includes(k)))
		return "未登记。请明确指定原计划和本次提前时间。";
	const pinned = db.read("mioPlannerV1");
	assert.deepEqual(pinned, db.read("channelBinding"));
	assert.deepEqual(pinned, db.read("privateListenerV1"));
	assert(Object.entries(pinned).every(([k, v]) => grant[k] === v));
	const plan = grant.planner.weekly?.find((p) => p.id === planId);
	if (!plan) return "未登记。没有该巡检计划。";
	const signature = hash(projectId, entry, submission, "once", plan, occurrence, at);
	const prior = db.read(id);
	if (prior && prior.signature !== signature) return "未登记。同一次输入的授权或原计划已变化。";
	let created;
	try {
		created = scheduleOnce(db, grant.planner, { planId, occurrence, at });
	} catch (error) {
		if (error.code !== "ERR_ASSERTION") throw error;
		return "未登记。请核对原定时间、提前时间和已有安排。";
	}
	if (prior) {
		assert(!created);
		return prior.notice;
	}
	const notice = created ? "已提前本次巡检，后续计划不变。" : "本次提前已登记，未重复安排。";
	db.set(id, { signature, notice });
	return notice;
}

// Only the server-attested owner turn reaches this entry. This records consent,
// never edits a schedule. The scheduler can consume one exception per original
// occurrence without changing the standing plan or turning repeats into consent.
function planChoice(db, order, id, entry, submission) {
	const { kind, planId, goal, occurrence } = order;
	if (
		!validText(planId) ||
		!validText(goal) ||
		goal.length > 2000 ||
		(kind === "once"
			? !validText(occurrence)
			: kind !== "plan" || occurrence !== undefined) ||
		Object.keys(order).some(
			(k) => !["kind", "planId", "goal", "occurrence"].includes(k),
		)
	)
		return "计划或本次安排的范围不清，未登记。";
	const signature = hash(kind, planId, occurrence, goal, entry, submission);
	const saved = db.read(id);
	if (saved)
		return saved.signature === signature
			? saved.notice
			: "同一次输入的授权不一致，未登记。";
	const key = "choice:" + hash(kind, planId, occurrence);
	if (kind === "once" && db.read(key)) return "该次安排已有决定，未重复登记。";
	const notice =
		kind === "once"
			? "已登记仅本次的授权，原计划不变。"
			: "已登记站长对该计划的决定，尚未执行变更。";
	db.set(key, { kind, planId, occurrence, goal, id });
	db.set(id, { signature, notice });
	return notice;
}

// The server attests a live owner turn again after observing a *new* monitor heartbeat.
// Only explicit file grants decide their own private event. Short orders stay unsent and
// undecided in the outbox for the existing review session. The monitor alone runs
// decisions -> step -> operations.start -> Ledger.accept, including recovery after a crash.
export function register(
	db,
	tasks,
	proof,
	before,
	recheckBlocked = flow.recheckBlocked,
	grant,
) {
	assert(db.db.isTransaction && proof.op === "dispatch");
	const { owner, botId, projectId, conversation, request, entry, submission } =
		proof;
	const { issue, kind } = proof.order;
	const id = `owner-order:${hash(owner, botId, conversation, request)}`;
	const planner = db.read("mioPlannerV1");
	if (planner) {
		assert(
			planner.owner === owner &&
				planner.botId === botId &&
				planner.projectId === projectId,
		);
		assert(
			request.startsWith(`sessions:${owner}:`) &&
				number(entry) &&
				number(submission) &&
				validText(conversation),
		);
		if (kind === "once" && (grant || Object.hasOwn(proof.order, "at")))
			return available(db) ? moveOnce(db, proof, id, grant) : unavailable;
		if (kind === "once" || kind === "plan")
			return available(db)
				? planChoice(db, proof.order, id, entry, submission)
				: unavailable;
		if (
			Object.keys(proof.order).some(
				(k) => !["issue", "goal", "paths", "acceptance", "recheck"].includes(k),
			)
		)
			return "未受理。交办不能附带额外权限。";
	}
	if (kind !== undefined) return "未受理。请核对授权范围。";
	const decision = orderOf(proof.order);
	if (!decision) return "未受理。请核对目标、验收和普通任务文件白名单。";
	const signature = hash(projectId, entry, submission, issue, decision);
	const previous = db.read(id);
	if (previous) {
		if (previous.notice || previous.signature !== signature)
			return "未受理。同一次输入的任务签名不一致。";
		if (previous.rechecked)
			return `#${issue} 本次重新核对提醒已登记，未重复发送。`;
		return previous;
	}
	if (!available(db)) return unavailable;
	if (decision.recheck) {
		const job = db.job(issue);
		if (
			!before ||
			before !== heldNotice(db, job) ||
			(job.task &&
				!scopedTask(
					tasks.filter((t) => matches(t, proof)),
					job,
				))
		)
			return `#${issue} 没有可重新核对的当前暂缓决定，未发送提醒。`;
		if (typeof recheckBlocked !== "function")
			return "监听版本暂不支持重新核对，未发送提醒。";
		// #21 owns the transition. Commit the replay marker together with the new outbox entry.
		const changes = () => db.db.prepare("SELECT total_changes() AS n").get().n;
		const beforeChanges = changes();
		if (recheckBlocked(db, issue) === false) {
			// A refusal must be read-only. Throw on partial writes so Journal.tx rolls back.
			assert.equal(changes(), beforeChanges);
			return `#${issue} 当前无法重新核对，未发送提醒。`;
		}
		const next = { ...job, attempt: job.attempt + 1 };
		assert.deepEqual(db.job(issue), next);
		assert.equal(heldNotice(db, job), before);
		assert(
			db.db
				.prepare(
					"SELECT 1 FROM inbox WHERE id=? AND sent=0 AND decision IS NULL AND handled=0",
				)
				.get(blockedId(next)),
		);
		db.set(id, { signature, rechecked: true });
		return planner ? `#${issue} 已登记重新核对提醒。统筹将核实原授权和补充证据，只有通过复核才能继续。` : `#${issue} 已登记重新核对提醒，等待监听重审。未授权或恢复任务。`;
	}
	const current = snapshot(db, issue);
	if (!current || !before || hash(current) !== hash(before)) return changed;
	const prior = db.job(issue);
	if (
		prior &&
		(!["done", "cancelled"].includes(prior.phase) ||
			!(Date.parse(prior.revision) < Date.parse(current.revision)))
	)
		return conflict;
	if (
		tasks.some(
			(t) =>
				(t.state !== "closed" || !t.delivery?.released) &&
				t.delivery?.issues?.includes(issue),
		) ||
		db
			.commands()
			.some((c) => c.event.number === issue && c.decision.action === "assign")
	)
		return conflict;
	if (
		db.db
			.prepare(`SELECT 1 FROM inbox WHERE id GLOB 'owner-order:*' AND decision IS NULL
		AND json_extract(item,'$.number')=? LIMIT 1`)
			.get(issue)
	)
		return conflict;
	const review = !!planner || !decision.action;
	const event = {
		id,
		kind: "issue",
		number: issue,
		data: { state: "open", updated_at: current.revision },
	};
	if (planner) {
		// Only the private registration below attests an order. No goal, file
		// decision or tool permission is taken from the GitHub payload.
		event.action = "owner-review";
	} else if (review) {
		// Keep external fields under data. Only the verified owner's literal goal goes at the top level.
		event.action = "owner-review";
		event.ownerGoal = decision.goal;
		event.data = db.read("cursor").open[issue].data;
	}
	const batch = db.store([event]);
	const [{ key }] = db.inbox(batch);
	if (!review) {
		db.sent(batch);
		db.decide(batch, key, decision);
	}
	const saved = {
		signature,
		issue,
		key,
		main: current.main,
		revision: current.revision,
		...(planner ? { order: proof.order, sourceId: current.id } : {}),
		...(review
			? { review: id }
			: { brief: hash(decision.note, decision.paths) }),
	};
	db.set(id, saved);
	return saved;
}

export async function projectTool(paths) {
	assert(
		process.send &&
			process.connected &&
			process.versions.node.startsWith("26."),
	);
	const input = once(process, "message");
	process.send("ready");
	const [proof] = await input;
	const verify = () => {
		const { binding } = active(paths);
		assert(
			process.connected &&
				binding.owner === proof.owner &&
				binding.botId === proof.botId &&
				binding.projectId === proof.projectId,
		);
		assert(
			proof.op === "dispatch"
				? proof.order
				: proof.op === "tasks" && !proof.order,
		);
		assert(
			proof.request.startsWith(`sessions:${binding.owner}:`) &&
				number(proof.entry) &&
				number(proof.submission),
		);
		return binding;
	};
	const initial = verify();
	assert(existsSync(paths.file));
	const db = new Journal(paths.file);
	const ledger = new DatabaseSync(join(paths.home, "tasks.sqlite"), {
		readOnly: true,
		timeout: 3000,
	});
	const tasks = () => {
		const book = JSON.parse(
			ledger.prepare("SELECT data FROM book WHERE id=1").get().data,
		);
		assert(book.owner === proof.owner);
		return book.tasks;
	};
	try {
		const first = db.read("heartbeat");
		const before = proof.order?.recheck
			? heldNotice(db, db.job(proof.order.issue))
			: proof.order && snapshot(db, proof.order.issue);
		const deadline = Date.now() + 8000;
		while (
			available(db) &&
			db.read("heartbeat") === first &&
			Date.now() < deadline
		)
			await delay(200);
		const confirmation = once(process, "message");
		process.send("verify");
		assert((await confirmation)[0] === "confirm");
		const result = db.tx(() => {
			const grant = verify();
			assert.deepEqual(grant, initial);
			if (!available(db) || !(db.read("heartbeat") > first))
				return proof.op === "tasks"
					? "工程监听不可用，暂时无法确认任务状态。"
					: unavailable;
			if (proof.op === "tasks") return summary(db, tasks(), proof);
			const reply = register(db, tasks(), proof, before, undefined, grant);
			assert.deepEqual(verify(), initial);
			return reply;
		});
		if (typeof result === "string") return result;
		// Keep the owner turn independent of the background planner and execution queue.
		if (result.order) return receipt(db, tasks, proof, result);
		const wait = Date.now() + 12_000;
		for (;;) {
			verify();
			// Never hold the Journal write lock while waiting for a worker's Ledger transaction.
			const status = receipt(db, tasks, proof, result);
			if (status !== pending || Date.now() >= wait || !available(db))
				return status;
			await delay(500);
		}
	} finally {
		ledger.close();
		db.close();
	}
}

// Keep ordinary CLI commands independent of the monitor and its review implementation.
if (import.meta.main) {
	try {
		assert(
			process.send &&
				process.connected &&
				process.argv.length === 3 &&
				process.argv[2] === "project-tool",
		);
		process.once("disconnect", () => process.exit());
		const answer = await projectTool(
			layout(resolve(import.meta.dirname, "../../../pi-roam")),
		);
		process.send({ answer });
	} catch {
		process.exitCode = 1;
		if (process.connected) process.disconnect();
	}
}
