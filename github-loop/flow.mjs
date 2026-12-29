import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { isDeepStrictEqual } from "node:util";
import { QueueBusy, queueReasons } from "../coordinator/ledger.ts";
import { ordinary } from "./journal.mjs";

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
const touches = (a, b) => a === b || a.startsWith(b + "/") || b.startsWith(a + "/");
// The same journal criteria for the queued precheck and the locked recheck.
export function queueWait(db, job) {
	if (!Array.isArray(job.paths) || !job.paths.length) return queueReasons.manual;
	const files = job.paths.map(scope);
	if (files.some((file) => !file)) return queueReasons.manual;
	const jobs = db.jobs().filter((j) => live(j) && j.phase !== "queued");
	if (jobs.some((j) => j.issue === job.issue)) return queueReasons.issue;
	const active = jobs.filter((j) => j.issue !== job.issue);
	for (const j of active) {
		if (!Array.isArray(j.paths) || !j.paths.length) return queueReasons.manual;
		const scoped = j.paths.map(scope);
		if (scoped.some((file) => !file)) return queueReasons.manual;
		if (scoped.some((old) => files.some((file) => touches(old, file)))) return queueReasons.path;
	}
	// Paused jobs keep their file claim above, but must not occupy a parallel slot forever.
	const working = active.filter((j) => !["blocked", "candidate"].includes(j.phase));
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

// Only local review decisions can enter this queue. No GitHub text becomes a command or a permission.
export async function decisions(db, ops) {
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
						launches: 0,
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

export async function step(db, job, ops) {
	const save = (patch) => persist(db, { ...job, ...patch, errors: 0 });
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
			const unchanged = () => assert.deepEqual(db.job(job.issue), job);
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
			if (task.state === "blocked")
				return retry(db, job, task.report?.slice(0, 600) ?? "执行受阻");
			assert(
				task.state === "review" &&
					task.delivery.head &&
					task.delivery.base === job.base,
			);
			if (job.rejected === task.delivery.head)
				return retry(db, job, "未生成新的修改提交");
			save({
				phase: "audit",
				head: task.delivery.head,
				branch: task.delivery.branch,
				session: task.delivery.room?.session ?? null,
			});
			return;
		}
		case "revise": {
			assert(!job.merge && [1, 2].includes(job.round));
			if (job.feedback) checkFeedback(job, job.feedback);
			const delivered = await ops.revise(job, () =>
				assert.deepEqual(db.job(job.issue), job),
			);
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
			});
			return;
		}
		case "audit": {
			const review = await ops.audit(job);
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
				if (error?.code === "RB_BROWSER_RECEIPT")
					return block(db, job, "缺少可核验的浏览器回执，请核对测试脚本与主线版本后再恢复");
				return retry(db, job, "隔离验证未通过 · " + ops.failure(error));
			}
			assert(tests.head === job.head && tests.checks.length > 0);
			save({ phase: "candidate", tests });
			return;
		}
		case "evidence": {
			const result = await ops.attach(job);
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
			if (!release) return;
			if (release.reason) return block(db, job, release.reason);
			save({ ...release, phase: release.version ? "stage" : "finish" });
			return;
		}
		case "stage": {
			if (await ops.stage(job)) save({ phase: "activate" });
			return;
		}
		case "activate": {
			const result = await ops.activate(job);
			if (result === "ready") save({ phase: "finish" });
			if (result === "started") save({ launches: (job.launches ?? 0) + 1 });
			if (result === "failed") block(db, job, "发布失败，检查回退记录");
			return;
		}
		case "finish": {
			await ops.finish(job);
			save({ phase: "done", reason: undefined });
		}
	}
}
export async function progress(db, ops) {
	await decisions(db, ops);
	for (const job of db.jobs()) {
		if (["blocked", "done", "candidate", "cancelled"].includes(job.phase))
			continue;
		try {
			await step(db, job, ops);
		} catch (error) {
			// A task may have moved on while a remote check or review was pending.
			if (!isDeepStrictEqual(db.job(job.issue), job)) continue;
			const failed = { ...job, errors: (job.errors ?? 0) + 1 };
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
