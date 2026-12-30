import assert from "node:assert/strict";
import { createHash, randomUUID } from "node:crypto";
import { isDeepStrictEqual } from "node:util";
import { clean, QueueBusy, queueReasons } from "../coordinator/ledger.ts";
import { issueIdentity } from "./events.mjs";
import { ordinary, repoName } from "./journal.mjs";
import { dueInspections } from "./schedule.mjs";

const live = (job) => !["done", "cancelled"].includes(job.phase);
const scope = (path) => {
	if (typeof path !== "string" || !path || path !== path.trim()) return;
	let value = path.replaceAll("\\", "/");
	while (value.startsWith("./")) value = value.slice(2);
	if (!value || value.startsWith("/") || /^[a-z]:/i.test(value)) return;
	value = value.toLowerCase();
	const parts = value.split("/");
	if (!parts.every((part) => part && part !== "." && part !== "..")) return;
	return value;
};
const touches = (a, b) =>
	a === b || a.startsWith(b + "/") || b.startsWith(a + "/");
// The same journal criteria for the queued precheck and the locked recheck.
export function queueWait(db, job) {
	if (!Array.isArray(job.paths) || !job.paths.length)
		return queueReasons.manual;
	const files = job.paths.map(scope);
	if (files.some((file) => !file)) return queueReasons.manual;
	const jobs = db.jobs().filter((j) => live(j) && j.phase !== "queued");
	if (jobs.some((j) => j.issue === job.issue)) return queueReasons.issue;
	const active = jobs.filter((j) => j.issue !== job.issue);
	for (const j of active) {
		if (!Array.isArray(j.paths) || !j.paths.length) return queueReasons.manual;
		const scoped = j.paths.map(scope);
		if (scoped.some((file) => !file)) return queueReasons.manual;
		if (scoped.some((old) => files.some((file) => touches(old, file))))
			return queueReasons.path;
	}
	// Paused jobs keep their file claim above, but must not occupy a parallel slot forever.
	const working = active.filter(
		(j) => !["blocked", "candidate"].includes(j.phase),
	);
	if (working.length >= 2) return queueReasons.capacity;
}
function persist(db, job) {
	return db.tx(() => {
		db.save(job);
		if (["candidate", "done", "blocked", "cancelled"].includes(job.phase))
			notice(db, job, job.phase);
		return job;
	});
}
function noticeId({ request, round, phase, head, attempt }, kind) {
	return [kind, request, round, phase, head, attempt].join(":");
}
function notice(db, job, kind) {
	const { issue: number, round, head: sha, phase } = job;
	const data = {
		round,
		phase,
		task: job.task,
		checks: job.tests?.checks,
		review: job.review,
		reason: job.reason,
		pr: job.pr,
		merge: job.merge,
		version: job.version,
		screenshot: job.tests?.screenshot,
	};
	db.store([
		{
			id: noticeId(job, kind),
			kind,
			number,
			sha,
			action: phase,
			at: new Date().toISOString(),
			data,
		},
	]);
}
// Before start succeeds there is no worker ticket. Bind this exception to
// the original, already handled Issue assignment and its unchanged scope.
function queuedAssignment(db, job) {
	if (
		job.previous !== "queued" ||
		job.round !== 1 ||
		!Number.isSafeInteger(job.key) ||
		job.key <= 0 ||
		[
			"task",
			"worker",
			"session",
			"head",
			"branch",
			"base",
			"pr",
			"merge",
			"pushedHead",
			"feedback",
		].some((key) => job[key] !== undefined)
	)
		return false;
	const row = db.db
		.prepare(
			"SELECT item,decision FROM inbox WHERE rowid=? AND sent=1 AND handled=1",
		)
		.get(job.key);
	if (!row) return false;
	const event = JSON.parse(row.item);
	const decision = JSON.parse(row.decision);
	return (
		event.kind === "issue" &&
		event.number === job.issue &&
		event.data?.state === "open" &&
		event.data.updated_at === job.revision &&
		decision?.action === "assign" &&
		decision.note === job.brief &&
		isDeepStrictEqual(decision.paths, job.paths)
	);
}

// Reissue only a settled hold on the current notice. The old decision stays
// immutable and the new notice has no decision or execution authority.
export function recheckBlocked(db, issue) {
	return db.tx(() => {
		if (!Number.isSafeInteger(issue) || issue <= 0) return false;
		const job = db.job(issue);
		if (
			job?.phase !== "blocked" ||
			job.issue !== issue ||
			(!job.task && !queuedAssignment(db, job)) ||
			typeof job.request !== "string" ||
			!/^[a-z0-9-]+$/i.test(job.request) ||
			!Number.isSafeInteger(job.attempt) ||
			job.attempt < 1 ||
			!Number.isSafeInteger(job.attempt + 1)
		)
			return false;
		const row = db.db
			.prepare(`SELECT id,item,sent,handled,decision FROM inbox
			WHERE id GLOB ? ORDER BY rowid DESC LIMIT 1`)
			.get(`blocked:${job.request}:*`);
		if (
			row?.id !== noticeId(job, "blocked") ||
			!row.sent ||
			!row.handled ||
			JSON.parse(row.decision)?.action !== "hold"
		)
			return false;
		const e = JSON.parse(row.item);
		if (
			e.id !== row.id ||
			e.kind !== "blocked" ||
			e.action !== "blocked" ||
			e.number !== issue ||
			e.sha !== job.head ||
			e.data?.phase !== job.phase ||
			e.data.task !== job.task ||
			e.data.round !== job.round ||
			e.data.pr !== job.pr ||
			e.data.merge !== job.merge
		)
			return false;
		const next = { ...job, attempt: job.attempt + 1 };
		const exists = db.db.prepare("SELECT 1 FROM inbox WHERE id=?");
		if (exists.get(noticeId(next, "blocked"))) return false;
		persist(db, next);
		if (next.plan) db.set(recheckKey(next), { prior: row.id, snapshot: digest(next) });
		assert(exists.get(noticeId(next, "blocked")));
		return true;
	});
}

export function block(db, job, reason) {
	persist(db, {
		...job,
		phase: "blocked",
		previous: job.phase,
		pendingReason: job.phase === "revise" ? job.reason : undefined,
		reason,
	});
}
export function retry(db, job, reason) {
	if (job.round >= 3) return block(db, job, "连续三轮未通过 · " + reason);
	db.save({ ...job, phase: "revise", reason });
}

// Mio, local project iteration. Source map and regression commands are in planner.test.mjs.
// The monitor has already checked the private Pi listener. Check the pinned project
// again on each mutation (including after waits), without relying on a role in JSON.
const digest = (value) =>
	createHash("sha256").update(JSON.stringify(value)).digest("hex");
const text = (s) =>
	typeof s === "string" &&
	s.trim() === s &&
	!!s &&
	s.length <= 2000 &&
	!/[\p{C}\p{Zl}\p{Zp}]/u.test(s) &&
	clean(s) === s;

function authority(db, ops) {
	const pinned = db.read("mioPlannerV1");
	if (!pinned) return;
	const grant = ops.authority();
	assert(grant.enabled === true && grant.planner?.enabled === true);
	assert.deepEqual(pinned, db.read("channelBinding"));
	assert.deepEqual(pinned, db.read("privateListenerV1"));
	assert(Object.entries(pinned).every(([key, value]) => grant[key] === value));
	return grant;
}

export function assignment({ key, request, issue, revision, plan, brief, paths }) {
	return digest([key, request, issue, revision, plan, brief, paths]);
}
function requireCurrent(db, job, ops) {
	if (!job.plan && !db.read("mioPlannerV1")) return;
	const grant = authority(db, ops);
	assert(
		grant &&
			job.plan &&
			job.plan.projectId === grant.projectId &&
			job.plan.botId === grant.botId,
	);
	assert.deepEqual(db.job(job.issue), job);
	const record = db.db
		.prepare(`SELECT id,item,decision FROM inbox
		WHERE rowid=? AND sent=1 AND handled=1 AND trusted_item(item)`)
		.get(job.key);
	const event = JSON.parse(record.item);
	assert(event.kind === "issue" && event.id === record.id && event.number === job.issue &&
		event.data?.state === "open" && event.data.updated_at === job.revision);
	if (job.plan.origin === "main") {
		const order = db.read(record.id);
		assert(record.id.startsWith("owner-order:") && event.action === "owner-review" && order?.review === record.id &&
			!job.plan.schedule && order.order?.goal === job.plan.goal &&
			order.key === job.key && order.sourceId === job.plan.sourceId &&
			order.issue === job.issue && order.order.issue === job.issue && order.revision === job.revision);
		if (job.plan.rules) assert.equal(order.order.paths, undefined);
		else {
			assert.equal(order.order.acceptance, job.plan.acceptance);
			assert.deepEqual(order.order.paths, job.paths);
		}
	} else {
		assert.equal(job.plan.origin, "listener");
		assert(job.plan.rules?.length);
		assert(job.plan.schedule ? record.id.startsWith("inspection:") :
			event.channel === "github" && record.id === job.plan.sourceId);
	}
	const original = JSON.parse(record.decision);
	assert(
		original.action === "assign" && original.assignment === assignment(job) &&
			original.note === job.brief && isDeepStrictEqual(original.paths, job.paths),
	);
	// Only rules used by this job can invalidate it. Other work stays independent.
	if (job.plan.schedule) {
		const plan = grant.planner.weekly?.find((item) => digest(item) === job.plan.schedule);
		assert(plan && Number.isSafeInteger(job.plan.occurrence));
		assert.equal(record.id, "inspection:" + digest([plan.id, job.plan.occurrence, job.plan.sourceId]));
	}
	if (job.plan.rules) {
		const rules = grant.planner.rules;
		assert(
			Array.isArray(rules) &&
				job.plan.rules.every((stamp) => rules.some((r) => digest(r) === stamp)),
		);
	}
}

// One Issue reserves one task and one worktree. Split known regressions into
// acceptance items, keep suggestions outside the execution brief. A label can
// select a pre-authorized repro, never supply goals, scope, priority or consent.
function scopeFor(source, order, rules) {
	const labels = new Set(
		Array.isArray(source.labels) ? source.labels.map((l) => l?.name) : [],
	);
	const matches = Array.isArray(rules)
		? rules.filter((r) => text(r?.label) && labels.has(r.label))
		: [];
	const explicit = order?.paths !== undefined;
	const items = explicit
		? [order]
		: matches.filter(
				(r) =>
					r.kind === "defect" &&
					Object.keys(r).every((k) =>
						[
							"label",
							"kind",
							"goal",
							"acceptance",
							"priority",
							"paths",
						].includes(k),
					),
			);
	const deferred = explicit ? 0 : matches.length - items.length;
	if (order && !explicit && !items.some((r) => r.goal === order.goal)) return;
	if (
		!items.length ||
		!items.every(
			(r) =>
				text(r.goal) &&
				text(r.acceptance) &&
				Array.isArray(r.paths) &&
				r.paths.length &&
				r.paths.every((p) => ordinary(p) && p.length <= 240) &&
				Number.isInteger(r.priority ?? 0) &&
				(r.priority ?? 0) >= 0 &&
				(r.priority ?? 0) <= 9,
		)
	)
		return;
	items.sort((a, b) => (b.priority ?? 0) - (a.priority ?? 0));
	const paths = [...new Set(items.flatMap((r) => r.paths))];
	if (
		paths.length > 12 ||
		new Set(paths.map((p) => p.normalize().toLowerCase())).size !== paths.length
	)
		return;
	const goal = order?.goal ?? items.map((r) => r.goal).join("，");
	const acceptance = items.map((r) => r.acceptance).join("，");
	const brief =
		(explicit ? "" : "先复现已约定的行为偏差，仅修复可复现的缺陷并补回归。\n") +
		`目标：${goal}\n验收：${acceptance}`;
	if (!text(goal) || !text(acceptance) || brief.length > 4000) return;
	return {
		goal,
		acceptance,
		paths,
		brief,
		deferred,
		priority: order ? 10 : (items[0].priority ?? 0),
		...(explicit ? {} : { rules: items.map(digest) }),
	};
}

function intake(db, { key, event }, grant, cursor, inspection) {
	const resolve = (action, note) =>
		db.resolveEvent(key, event, { action, note });
	const hold = (note) => resolve("hold", note);
	const skip = (note) => resolve("dismiss", note);
	if (event.kind !== "issue") {
		if (
			event.kind === "blocked" ||
			event.kind === "outage" ||
			event.action === "force_pushed"
		)
			return hold("需核对授权或阻塞依据，未自动恢复");
		// PR, review and CI notifications are hints. ship() reloads the bound PR.
		return skip("已记录事件，按原任务和当前提交核对");
	}
	if (event.data?.state !== "open") return skip("非开放 Issue");
	const issue = event.number;
	const direct = event.id.startsWith("owner-order:");
	const saved = direct && db.read(event.id);
	if (
		direct &&
		(!saved?.order ||
			saved.key !== key ||
			saved.review !== event.id ||
			saved.issue !== issue ||
			saved.order.issue !== issue ||
			saved.revision !== event.data.updated_at)
	)
		return hold("主聊交办缺少本机核对记录");
	if (
		!direct &&
		!inspection &&
		(event.channel !== "github" || event.source !== repoName)
	)
		return hold("来源未核实");
	const source = cursor?.open?.[issue];
	if (
		!cursor?.ready ||
		!Number.isSafeInteger(issue) ||
		issue < 1 ||
		issue > 999999999 ||
		source?.kind !== "issue" ||
		source.number !== issue ||
		source.data?.number !== issue ||
		source.data.pull_request ||
		source.data.state !== "open" ||
		!Number.isFinite(Date.parse(source.data.updated_at)) ||
		source.data.updated_at !== event.data.updated_at ||
		source.id !==
			(direct ? saved.sourceId : (inspection?.sourceId ?? event.id)) ||
		source.id !== issueIdentity(source.data)
	)
		return hold("Issue 已变化或证据不足");
	const prior = db.job(issue);
	if (
		prior &&
		(live(prior) ||
			!(Date.parse(prior.revision) < Date.parse(source.data.updated_at)))
	)
		return skip("同一 Issue 已有任务或已处理该版本");
	const rules = grant.planner.rules.filter((rule) =>
		inspection
			? rule.label === inspection.plan.label
			: direct ||
				!grant.planner.weekly?.some((plan) => plan.label === rule.label),
	);
	const work = scopeFor(source.data, saved?.order, rules);
	if (!work)
		return hold("缺少已授权的预期、验收或文件范围，新增功能与计划需站长决定");
	const { paths, brief, ...scope } = work;
	const { projectId, botId } = grant;
	const job = db.save({
		issue,
		key,
		request: randomUUID(),
		round: 1,
		attempt: 1,
		phase: "queued",
		brief,
		paths,
		revision: source.data.updated_at,
		plan: {
			...scope,
			projectId,
			botId,
			sourceId: source.id,
			origin: direct ? "main" : "listener",
			...(inspection
				? {
						schedule: digest(inspection.plan),
						occurrence: inspection.occurrence,
					}
				: {}),
		},
	});
	db.resolveEvent(key, event, {
		action: "assign",
		note: brief,
		paths,
		deferred: scope.deferred,
		assignment: assignment(job),
	});
}

// The request and the decision are committed together. A crash between this
// transaction and Ledger.accept replays the original request, never a new one.
function planInbox(db, ops) {
	db.tx(() => {
		const grant = authority(db, ops);
		const cursor = db.read("cursor");
		const rows = db.unplanned();
		// A direct order takes precedence over a simultaneous GitHub observation.
		rows.sort(
			(a, b) =>
				Number(b.event.id.startsWith("owner-order:")) -
				Number(a.event.id.startsWith("owner-order:")),
		);
		for (const row of rows) intake(db, row, grant, cursor);
		dueInspections(db, grant.planner, cursor, (row, inspection) =>
			intake(db, row, grant, cursor, inspection),
		);
		authority(db, ops);
	});
}

// The private recheck transaction, never an event payload, binds one retry to a
// settled hold. Re-run the failing check with fresh evidence. Never restore a verdict.
const recheckKey = (job) => "recheck:" + noticeId(job, "blocked");
export function pendingRecheck(db, job) {
	return job.phase === "blocked" && job.plan && !!db.read(recheckKey(job));
}
async function recover(db, job, ops) {
	const key = recheckKey(job);
	const request = db.read(key);
	// Large inboxes are consumed in bounded batches. Do not lose a request
	// while its local notice is still waiting for the next planner transaction.
	if (db.db.prepare("SELECT 1 FROM inbox WHERE id=? AND handled=0 AND decision IS NULL").get(noticeId(job, "blocked"))) return;
	const check = () => {
		requireCurrent(db, job, ops);
		assert.deepEqual(db.read(key), request);
		assert.equal(request.snapshot, digest(job));
		const prior = { ...job, attempt: job.attempt - 1 };
		assert.equal(request.prior, noticeId(prior, "blocked"));
		const held = db.db.prepare("SELECT item,decision FROM inbox WHERE id=? AND sent=1 AND handled=1 AND trusted_item(item)");
		for (const blocked of [prior, job]) {
			const row = held.get(noticeId(blocked, "blocked"));
			const event = JSON.parse(row.item);
			assert(event.kind === "blocked" && event.id === noticeId(blocked, "blocked") &&
				event.number === job.issue && event.sha === job.head && event.data.round === job.round &&
				event.data.task === job.task && event.data.reason === job.reason && JSON.parse(row.decision).action === "hold");
		}
		assert.equal(reviewProof(job, ops.current(job)), job.proof);
	};
	if (!job.head || !["audit", "test", "candidate", "finish"].includes(job.previous)) {
		requireCurrent(db, job, ops);
		db.set(key, null);
		return;
	}
	check();
	const save = (patch) => db.tx(() => {
		check();
		db.set(key, null);
		if (patch) persist(db, { ...job, attempt: job.previous === "candidate" ? job.attempt : job.attempt + 1, previous: undefined, reason: undefined, errors: 0, ...patch });
	});
	if (!reviewed(job)) return save();
	if (job.previous === "audit") {
		if (job.review.decision !== "hold" || job.supplement || job.merge) return save();
		const evidence = await ops.supplement(job);
		check();
		if (!evidence?.trim() || evidence.length > 10000 || evidence !== clean(evidence)) return save();
		const id = digest([job.proof, job.review, evidence]);
		const ready = await ops.assess(job, { id, evidence }, check);
		if (ready !== true) return save();
		const next = { ...job, supplement: { id, hash: digest(evidence) } };
		return save({ phase: "audit", supplement: next.supplement, proof: reviewProof(next, ops.current(job)),
			review: undefined, gate: undefined, tests: undefined, approval: undefined, approved: undefined });
	}
	if (job.review.decision !== "pass") return save();
	if (job.previous === "test" && job.tests?.passed === false && job.tests.head === job.head && !job.merge) {
		const tests = await ops.test(job);
		check();
		assert(tests.head === job.head && tests.passed !== false && tests.checks?.length && tests.checks.every(text));
		const verified = { ...tests, passed: true };
		return save({ phase: "candidate", tests: verified, gate: challenge({ ...job, tests: verified }, "approval").id });
	}
	const kind = job.previous === "candidate" ? "approval" : "delivery";
	if (kind === "approval" ? (job.merge || !job.approval || !(job.tests?.screenshot || job.uiImage)) :
		(job.previous !== "finish" || !job.merge || !job.deliveryCheck)) return save();
	const old = kind === "approval" ? job.approval : job.deliveryCheck;
	assert(old.decision === "hold" && old.id === challenge(job, kind).id && old.id === job.gate);
	const verified = await confirm(db, job, ops, kind);
	if (!verified) return;
	if (verified.decision !== "pass") return save();
	// Re-enter the normal gate. It must re-read the receipt before it may advance.
	return save({ phase: job.previous, approval: kind === "delivery" ? job.approval : undefined, deliveryCheck: undefined });
}

// Only local review decisions can enter this queue. No GitHub text becomes a command or a permission.
export async function decisions(db, ops) {
	if (db.read("mioPlannerV1")) return planInbox(db, ops);
	for (const { key, decision: d, event: e } of db.commands()) {
		try {
			const issue = e.number;
			const job = issue && db.job(issue);
			if (d.action === "file") {
				await ops.finding(e, d);
			} else if (d.action === "assign") {
				if (
					!job ||
					(!live(job) && job.key !== key) ||
					(job.phase === "queued" &&
						job.key !== key &&
						job.revision !== e.data.updated_at)
				) {
					assert(d.paths.every(ordinary));
					db.save({
						key,
						issue,
						request: randomUUID(),
						round: 1,
						attempt: 1,
						phase: "queued",
						brief: d.note,
						paths: d.paths,
						revision: e.data.updated_at,
					});
				}
			} else if (
				job &&
				(job.round === d.round ||
					(d.action === "hold" && job.round === e.data.round)) &&
				job.head === e.sha &&
				job.phase === e.data.phase &&
				job.request &&
				e.id === noticeId(job, job.phase)
			) {
				if (d.action === "hold" && job.phase === "candidate")
					block(db, job, d.note);
				else if (d.action === "approve" && job.phase === "candidate") {
					assert(
						job.review?.decision === "pass" &&
							job.review.head === job.head &&
							job.tests?.head === job.head,
					);
					db.save({
						...job,
						approved: job.head,
						phase:
							job.tests.screenshot && !job.uiImage ? "evidence" : "shipping",
					});
				} else if (
					d.action === "revise" &&
					job.task &&
					["candidate", "blocked"].includes(job.phase) &&
					!job.merge
				) {
					// A blocked shipment may already be merged or foreign, even on a manual retry.
					const verifyPr =
						job.phase === "blocked" && job.previous === "shipping";
					retry(
						db,
						{
							...job,
							attempt: job.attempt + Number(job.phase === "blocked"),
							errors: 0,
							verifyPr: job.verifyPr || verifyPr,
						},
						d.note,
					);
				} else if (
					d.action === "resume" &&
					job.phase === "blocked" &&
					job.previous
				) {
					persist(db, {
						...job,
						phase: job.previous,
						ciFailure: job.previous === "revise" ? job.ciFailure : undefined,
						attempt: job.attempt + 1,
						reason: job.pendingReason,
						pendingReason: undefined,
						errors: 0,
					});
				}
			}
			db.handled(key);
		} catch {
			const failures = 1 + (db.read("command-" + key) ?? 0);
			db.set("command-" + key, failures);
			if (failures >= 3) {
				db.store([
					{
						id: "decision-failed:" + key,
						kind: "outage",
						action: "decision-failed",
						data: { key },
					},
				]);
				db.handled(key);
			}
		}
	}
}

function checkFeedback(job, feedback) {
	assert(job.task && job.request && job.worker && job.pr && !job.merge);
	assert([1, 2, 3].includes(job.round));
	for (const field of [
		"request",
		"task",
		"worker",
		"session",
		"issue",
		"pr",
		"branch",
		"base",
		"head",
		"round",
	])
		assert.equal(feedback[field], job[field]);
	assert(
		/^[a-f0-9]{64}$/.test(feedback.id) &&
			feedback.reviewer === `pr-${feedback.id}` &&
			feedback.reviewer !== job.worker &&
			feedback.reviewer !== job.session &&
			["pass", "revise", "hold"].includes(feedback.decision) &&
			(feedback.decision !== "revise" || feedback.count > 0) &&
			job.head &&
			job.approved === job.head &&
			job.review?.decision === "pass" &&
			job.review.head === job.head &&
			job.tests?.head === job.head,
	);
}

// Before pushedHead existed, the loop recorded a successful push in shipping,
// or learned the PR number after pushing the initial branch and retrying a lost response.
// A local approval, rejected SHA or arbitrary shipping row alone proves neither.
function historicalPush(db, job) {
	const fields = ["request", "task", "worker", "issue", "branch", "base"];
	if (!fields.every((key) => job[key])) return;
	const rows = db.db.prepare(
		"SELECT value FROM history WHERE issue=? ORDER BY rowid DESC",
	);
	let opened;
	for (const row of rows.iterate(job.issue)) {
		const old = JSON.parse(row.value);
		if (
			old.phase !== "shipping" ||
			old.merge ||
			![1, 2, 3].includes(old.round) ||
			old.round > job.round ||
			!fields.every((key) => old[key] === job[key]) ||
			(old.session !== undefined && old.session !== job.session) ||
			!old.head ||
			old.head !== old.approved ||
			old.review?.decision !== "pass" ||
			!old.review.reviewer ||
			old.review.reviewer === old.worker ||
			old.review.head !== old.head ||
			old.tests?.head !== old.head
		) {
			opened = undefined;
			continue;
		}
		if (
			old.pr === job.pr &&
			(old.pushedHead === old.head ||
				old.reason === "已推送任务分支，等待 GitHub 同步")
		)
			return old;
		if (
			old.pr === undefined &&
			opened?.head === old.head &&
			opened.round === old.round &&
			opened.session === old.session
		) {
			if (old.reason === "已推送任务分支，等待 GitHub 同步") return old;
			// A wait can connect the two receipts, but cannot prove a push itself.
			if (old.reason === "Git 或 GitHub 操作未确认，重试时重新核实") continue;
		}
		opened = old.pr === job.pr && old.reason === undefined ? old : undefined;
	}
}

// 0.3.11 persisted a failed PR gate as shipping -> revise, retaining the
// local approvals. Follow retries back to that transition, even if an earlier
// upgrade already restored pushedHead. Free-form failure text proves nothing.
function legacyGate(db, job) {
	const rows = db.db.prepare(
		"SELECT value FROM history WHERE issue=? ORDER BY rowid DESC",
	);
	let first = job;
	let source;
	for (const row of rows.iterate(job.issue)) {
		const old = JSON.parse(row.value);
		if (old.request !== job.request || old.round !== job.round) break;
		if (old.phase === "revise") {
			first = old;
			continue;
		}
		if (old.phase === "blocked" && old.previous === "revise") continue;
		source = old;
		break;
	}
	if (first.feedback || first.ciFailure) return;
	if (first.pushedHead && (source?.phase !== "shipping" || source.pushedHead))
		return;
	if (source?.phase === "shipping") return source;
	// Manual revisions from blocked notices keep their existing checks. An
	// approved legacy head without its shipping record must fail closed.
	if (source?.phase !== "blocked" && job.approved) return null;
}

function sameGate(job, source, push) {
	const fields = [
		"request",
		"task",
		"worker",
		"issue",
		"branch",
		"base",
		"paths",
		"session",
		"round",
		"head",
		"approved",
		"review",
		"tests",
		"uiImage",
	];
	return (
		source &&
		source.pr === job.pr &&
		!source.merge &&
		!job.merge &&
		[1, 2].includes(job.round) &&
		job.head === push.head &&
		job.head === job.approved &&
		(!job.pushedHead || job.pushedHead === push.head) &&
		Array.isArray(job.tests?.checks) &&
		job.tests.checks.length > 0 &&
		fields.every(
			(key) =>
				isDeepStrictEqual(source[key], job[key]) &&
				isDeepStrictEqual(push[key], job[key]),
		)
	);
}

// Bind a decision to the exact ledger evidence, including the worker's original
// report key. The full report stays in the task ledger, not in event notices.
export function reviewProof(job, task) {
	const {
		plan,
		issue,
		request,
		session,
		worker,
		branch,
		base,
		head,
		round,
		paths,
		brief,
	} = job;
	const d = task.delivery;
	assert(
		task.id === job.task &&
			task.worker === worker &&
			task.round === round &&
			!task.failed,
	);
	const closing =
		job.phase === "finish" &&
		job.deliveryCheck?.decision === "pass" &&
		task.state === "closed";
	assert(
		(task.state === "review" || closing) &&
			task.projectId === plan.projectId &&
			task.botId === plan.botId,
	);
	assert(
		task.brief?.endsWith("\n" + brief) &&
			task.report?.trim() &&
			task.key?.startsWith(worker + ":"),
	);
	assert(
		session && ![worker, task.assignerSessionId, plan.botId].includes(session),
	);
	assert(
		d?.room?.session === session &&
			(d.room.phase === "resting" || closing) &&
			d.automation?.request === request,
	);
	assert.deepEqual(d.automation.paths, paths);
	assert.equal(d.automation.assignment, assignment(job));
	assert.deepEqual(d.issues, [issue]);
	assert(
		branch &&
			d.branch === branch &&
			d.base === base &&
			d.automation.base === base,
	);
	assert(
		/^[a-f0-9]{40}$/.test(head) &&
			head === d.head &&
			head !== base &&
			head !== job.rejected,
	);
	return digest([
		plan,
		issue,
		request,
		task.id,
		worker,
		session,
		branch,
		base,
		head,
		round,
		paths,
		brief,
		task.key,
		task.report,
		...(job.supplement ? [job.supplement] : []),
	]);
}

function reviewed(job) {
	const r = job.review;
	return (
		r?.role === "reviewer" &&
		r.binding === job.proof &&
		r.head === job.head &&
		r.reviewer === `audit-${job.task}-${job.head}-r${job.round}${job.supplement ? "-e" + job.supplement.id : ""}` &&
		![job.worker, job.session, job.plan.botId].includes(r.reviewer) &&
		["pass", "revise", "hold"].includes(r.decision) &&
		text(r.note)
	);
}

// The planner cannot approve, verify delivery, run builds or install. The existing
// pipeline calls these separate gates. Only attested receipts for this material
// may advance a candidate or release the original session.
export function challenge(job, kind) {
	const { projectId, botId, goal, acceptance } = job.plan;
	const role = kind === "approval" ? "reviewer" : "listener";
	const { issue, task, round, head, merge, version, pr } = job;
	const id = digest([
		kind,
		job.proof,
		job.review,
		job.tests,
		job.uiImage,
		...(job.uiImage ? [job.images?.[job.uiImage]] : []),
		...(kind === "delivery" ? [pr, merge, version] : []),
	]);
	return {
		kind,
		role,
		id,
		projectId,
		botId,
		issue,
		task,
		round,
		head,
		goal,
		acceptance,
		merge,
		version,
		pr,
		reviewer: job.review.reviewer,
		checks: [...job.tests.checks],
		imageHash: job.uiImage ? job.images?.[job.uiImage] : job.tests.imageHash,
	};
}
async function confirm(db, job, ops, kind) {
	const input = challenge(job, kind);
	const receipt = await ops.confirm({ ...input });
	requireCurrent(db, job, ops);
	if (!receipt) return;
	assert(
		receipt.id === input.id &&
			receipt.role === input.role &&
			receipt.kind === kind &&
			text(receipt.evidence),
	);
	assert(["pass", "hold"].includes(receipt.decision));
	return {
		id: input.id,
		role: input.role,
		kind,
		decision: receipt.decision,
		evidence: receipt.evidence,
	};
}

export async function step(db, job, ops) {
	const check = () => requireCurrent(db, job, ops);
	check();
	const save = (patch) => {
		check();
		return persist(db, { ...job, ...patch, errors: 0 });
	};
	if (job.plan && job.head && job.phase !== "revise") {
		assert.equal(job.proof, reviewProof(job, ops.current(job)));
		if (job.phase !== "audit")
			assert(reviewed(job) && job.review.decision === "pass");
		if (!["audit", "test", "candidate"].includes(job.phase)) {
			assert(
				job.tests?.head === job.head &&
					job.tests.checks.length &&
					job.approved === job.head,
			);
			assert(
				job.approval?.decision === "pass" && job.approval.role === "reviewer",
			);
			assert.equal(job.approval.id, challenge(job, "approval").id);
		}
	}
	const gate =
		job.pr && job.phase === "revise" && !job.feedback && !job.ciFailure
			? legacyGate(db, job)
			: undefined;
	// An already accepted revision belongs to the Ledger replay path below.
	const recheck =
		gate !== undefined &&
		(!job.pushedHead || ops.current(job).round === job.round);
	if (
		job.pr &&
		(!job.pushedHead || recheck) &&
		!job.feedback &&
		(job.phase === "revise" || (job.phase === "shipping" && job.round > 1))
	) {
		const push = historicalPush(db, job);
		const pushedHead = push?.head;
		const confirmed =
			pushedHead && (await ops.confirmPushedHead({ ...job, pushedHead }));
		if (!isDeepStrictEqual(db.job(job.issue), job)) return;
		check();
		if (confirmed !== true)
			return block(
				db,
				job,
				"缺少可核验的历史推送回执。请人工核对本机任务历史、原 PR 与分支，只有同一任务的推送记录和远端当前提交一致后才能恢复",
			);
		if (recheck) {
			const task = ops.current(job);
			if (task.round === job.round) {
				if (
					!sameGate(job, gate, push) ||
					task.id !== job.task ||
					task.worker !== job.worker ||
					task.state !== "review" ||
					task.failed ||
					task.delivery?.head !== job.head
				)
					return block(
						db,
						job,
						"旧 PR 门禁的原审批、审查、测试或同轮推送证据不完整，请人工核对后再恢复",
					);
				return save({ phase: "shipping", pushedHead, reason: undefined });
			}
			assert.equal(task.round, job.round + 1);
		}
		return save({ pushedHead });
	}
	switch (job.phase) {
		case "queued": {
			const wait = (reason) => {
				// Keep the queued request retryable. Do not append history on every poll.
				if (job.reason !== reason || job.errors) save({ reason });
			};
			const reason = queueWait(db, job);
			if (reason) return wait(reason);
			const unchanged = () => {
				check();
				assert.deepEqual(db.job(job.issue), job);
			};
			const locked = () => {
				// The journal can move during remote checks; recheck its latest phases under the Ledger lock.
				const busy = queueWait(db, job);
				if (busy) throw new QueueBusy(busy);
			};
			const checked = await ops.start(job, unchanged, locked);
			unchanged();
			if (checked === null) return;
			if (checked.waiting) return wait(checked.waiting);
			if (checked.reason) {
				if (checked.stale)
					return save({ phase: "cancelled", reason: checked.reason });
				return block(db, job, checked.reason);
			}
			save({ ...checked, phase: "working", reason: undefined });
			return;
		}
		case "working": {
			const task = ops.current(job);
			assert(
				task.worker === job.worker &&
					task.round === job.round &&
					task.id === job.task,
			);
			if (["queued", "running", "pending"].includes(task.state)) {
				// The coordinator may have exited after the ledger commit or missed the IPC wake.
				ops.resume?.();
				return;
			}
			if (job.plan && !task.delivery?.room?.session)
				return block(db, job, "无法核对原生执行会话，保留原请求");
			if (task.state === "blocked")
				return retry(
					db,
					{
						...job,
						...(job.plan ? { session: task.delivery.room.session } : {}),
					},
					task.report?.slice(0, 600) ?? "执行受阻",
				);
			assert(
				task.state === "review" &&
					task.delivery.head &&
					task.delivery.base === job.base,
			);
			if (job.rejected === task.delivery.head)
				return retry(db, job, "未生成新的修改提交");
			const result = {
				phase: "audit",
				head: task.delivery.head,
				branch: task.delivery.branch,
				session: task.delivery.room?.session ?? null,
			};
			if (job.plan) result.proof = reviewProof({ ...job, ...result }, task);
			save(result);
			return;
		}
		case "revise": {
			assert(!job.merge && [1, 2].includes(job.round));
			if (job.feedback) checkFeedback(job, job.feedback);
			if (job.plan) {
				const task = ops.current(job);
				assert(
					job.session &&
						task.delivery.room?.session === job.session &&
						task.id === job.task &&
						task.worker === job.worker &&
						[job.round, job.round + 1].includes(task.round),
				);
				if (job.head && task.round === job.round) {
					assert.equal(job.proof, reviewProof(job, task));
					assert(reviewed(job) && job.review.decision !== "hold");
				}
			}
			const delivered = await ops.revise(job, () => {
				check();
				assert.deepEqual(db.job(job.issue), job);
			});
			check();
			if (!isDeepStrictEqual(db.job(job.issue), job)) return;
			if (delivered === false) {
				if (!job.feedback || (job.verifyPr && !job.ciFailure))
					return block(db, job, "返工前无法确认原 PR 与最近推送的提交");
				return save({
					phase: "shipping",
					reason: "PR 或 CI 已变化，重新核实",
					feedback: job.ciFailure ? job.feedback : undefined,
					ciFailure: undefined,
					verifyPr: undefined,
				});
			}
			save({
				phase: "working",
				round: job.round + 1,
				rejected: job.head ?? job.rejected,
				pushedHead: job.pushedHead ?? job.feedback?.head,
				ciFailure: undefined,
				feedback: undefined,
				opening: undefined,
				verifyPr: undefined,
				reason: undefined,
				head: undefined,
				review: undefined,
				tests: undefined,
				approved: undefined,
				uiImage: undefined,
				proof: undefined,
				supplement: undefined,
				approval: undefined,
				gate: undefined,
			});
			return;
		}
		case "audit": {
			const review = await ops.audit(job);
			if (!isDeepStrictEqual(db.job(job.issue), job)) return;
			check();
			if (
				job.plan &&
				(!reviewed({ ...job, review }) ||
					job.proof !== reviewProof(job, ops.current(job)))
			)
				return block(db, job, "审查角色、轮次、提交或证据不匹配");
			assert(
				review.head === job.head &&
					review.reviewer &&
					review.reviewer !== job.worker,
			);
			if (review.decision === "revise")
				return retry(db, { ...job, review }, review.note);
			if (review.decision !== "pass")
				return block(db, { ...job, review }, review.note);
			save({ phase: "test", review });
			return;
		}
		case "test": {
			let tests;
			try {
				tests = await ops.test(job);
			} catch (error) {
				check();
				const failed = job.plan
					? { ...job, tests: { head: job.head, passed: false, checks: [] } }
					: job;
				if (error?.code === "RB_BROWSER_RECEIPT")
					return block(
						db,
						failed,
						"缺少可核验的浏览器回执，请核对测试脚本与主线版本后再恢复",
					);
				return retry(db, failed, "隔离验证未通过 · " + ops.failure(error));
			}
			assert(
				tests.head === job.head &&
					Array.isArray(tests.checks) &&
					tests.checks.length > 0,
			);
			if (job.plan) {
				assert(tests.passed !== false && tests.checks.every(text));
				tests = { ...tests, passed: true };
			}
			const gate = job.plan
				? challenge({ ...job, tests }, "approval").id
				: undefined;
			save({ phase: "candidate", tests, gate });
			return;
		}
		case "candidate": {
			if (!job.plan) return;
			assert(
				job.tests?.head === job.head &&
					job.tests.passed &&
					job.tests.checks.length > 0 &&
					!job.merge,
			);
			assert.equal(job.gate, challenge(job, "approval").id);
			const approval = await confirm(db, job, ops, "approval");
			if (!approval) return;
			if (approval.decision !== "pass")
				return block(db, { ...job, approval }, "候选未获核准");
			assert.equal(job.proof, reviewProof(job, ops.current(job)));
			return save({
				phase: job.tests.screenshot && !job.uiImage ? "evidence" : "shipping",
				approved: job.head,
				approval,
				gate: undefined,
			});
		}
		case "evidence": {
			const result = await ops.attach(job);
			check();
			if (job.plan) {
				const next = { ...job, ...result };
				assert.notEqual(next.head, job.head);
				result.proof = reviewProof(next, ops.current(next));
				result.approval = undefined;
			}
			// Re-run both independent gates on the new head, including the screenshot commit.
			save({
				...result,
				review: undefined,
				tests: undefined,
				approved: undefined,
				phase: "audit",
			});
			return;
		}
		case "shipping": {
			assert(
				job.approved === job.head &&
					job.review.decision === "pass" &&
					job.review.head === job.head &&
					job.tests.head === job.head,
			);
			assert(!job.merge);
			const result = await ops.ship(job);
			if (!isDeepStrictEqual(db.job(job.issue), job)) return;
			check();
			if (result.state === "opening") {
				assert(!job.pr && job.head);
				return save({ opening: job.head, reason: "已登记创建 PR 的提交" });
			}
			if (result.state === "feedback") {
				const { feedback } = result;
				assert.equal(result.pr, job.pr);
				// Jobs already shipping at upgrade may predate the session field.
				const session =
					job.session === undefined ? feedback.session : job.session;
				const reviewed = {
					...job,
					session,
					feedback,
					pushedHead: job.head,
					errors: 0,
				};
				checkFeedback(reviewed, feedback);
				if (feedback.decision === "revise")
					return retry(
						db,
						reviewed,
						`PR #${job.pr} 第 ${job.round} 轮 ${job.head.slice(0, 12)} · ${feedback.note}`,
					);
				if (feedback.decision === "hold")
					return block(db, reviewed, feedback.note);
				return save({
					session,
					feedback,
					pushedHead: job.head,
					reason: feedback.note,
				});
			}
			const withPr = { ...job, pr: result.pr ?? job.pr };
			if (result.state === "failed")
				return retry(
					db,
					{ ...withPr, ciFailure: result.ciFailure },
					"PR 门禁失败 · " + result.reason,
				);
			if (result.state === "blocked") return block(db, withPr, result.reason);
			if (result.state === "merged") {
				assert(result.merge && withPr.pr);
				save({ pr: withPr.pr, merge: result.merge, phase: "merged" });
			} else if (
				result.pr !== job.pr ||
				result.pushedHead ||
				job.errors ||
				result.reason !== job.reason
			)
				save({
					pr: withPr.pr,
					pushedHead:
						result.state === "opened" || result.pushedHead === job.head
							? job.head
							: job.pushedHead,
					opening: withPr.pr ? undefined : job.opening,
					reason: result.reason,
				});
			return;
		}
		case "merged": {
			const release = await ops.verifyMerge(job);
			check();
			if (!release) return;
			if (release.reason) return block(db, job, release.reason);
			save({
				...release,
				phase: release.version ? (release.installed ? "activate" : "stage") : "finish",
				...(job.plan
					? { mergeCheck: { head: job.head, merge: job.merge, pr: job.pr } }
					: {}),
			});
			return;
		}
		case "stage": {
			if (await ops.stage(job)) save({ phase: "activate", reason: "等待站长升级并核对安装回执" });
			return;
		}
		case "activate": {
			const result = await ops.activate(job);
			check();
			if (result === "ready") save({ phase: "finish", reason: undefined });
			if (result === "failed") block(db, job, "发布失败，检查回退记录");
			return;
		}
		case "finish": {
			if (job.plan) {
				assert.deepEqual(job.mergeCheck, {
					head: job.head,
					merge: job.merge,
					pr: job.pr,
				});
				const gate = challenge(job, "delivery").id;
				if (job.gate !== gate)
					return save({ gate, reason: "等待监听核实原问题和交付回执" });
				if (!job.deliveryCheck) {
					const deliveryCheck = await confirm(db, job, ops, "delivery");
					if (deliveryCheck?.decision === "hold")
						return block(
							db,
							{ ...job, deliveryCheck },
							"监听未能核实原问题已解决，保留任务现场",
						);
					if (deliveryCheck) save({ deliveryCheck });
					return;
				}
				assert(
					job.deliveryCheck.role === "listener" &&
						job.deliveryCheck.id === gate &&
						job.deliveryCheck.decision === "pass",
				);
			}
			await ops.finish(job);
			save({ phase: "done", reason: undefined });
		}
	}
}
export async function progress(db, ops) {
	await decisions(db, ops);
	const jobs = db.jobs();
	if (db.read("mioPlannerV1"))
		jobs.sort(
			(a, b) =>
				(b.plan?.priority ?? 0) - (a.plan?.priority ?? 0) || a.key - b.key,
		);
	for (const job of jobs) {
		if (pendingRecheck(db, job)) {
			try {
				await recover(db, job, ops);
			} catch (error) {
				if (error?.code === "RB_REVIEW_WAIT") continue;
				// A failed proof cannot change the old hold or starve other projects.
				if (isDeepStrictEqual(db.job(job.issue), job)) db.set(recheckKey(job), null);
			}
			continue;
		}
		if (
			["blocked", "done", "cancelled"].includes(job.phase) ||
			(job.phase === "candidate" && !job.plan)
		)
			continue;
		try {
			await step(db, job, ops);
		} catch (error) {
			if (error?.code === "RB_REVIEW_WAIT") continue;
			// A task may have moved on while a remote check or review was pending.
			if (!isDeepStrictEqual(db.job(job.issue), job)) continue;
			if (job.plan) {
				// Pauses and lost authority do not consume a retry or change state.
				try {
					requireCurrent(db, job, ops);
				} catch {
					continue;
				}
			}
			const failed = { ...job, errors: (job.errors ?? 0) + 1 };
			if (job.plan && job.phase === "queued")
				failed.reason = "派发未确认，已保留请求等待核对";
			if (failed.errors >= 3)
				block(
					db,
					failed,
					"连续三次操作异常 · " + job.phase + " · " + ops.failure(error),
				);
			else db.save(failed);
		}
	}
}
