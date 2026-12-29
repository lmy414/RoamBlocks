import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { ordinary } from "./journal.mjs";

const live = (job) => !["done", "cancelled"].includes(job.phase);
function persist(db, job) {
	return db.tx(() => {
		db.save(job);
		if (["candidate", "done", "blocked", "cancelled"].includes(job.phase))
			notice(db, job, job.phase);
		return job;
	});
}
function notice(db, job, kind) {
	const { issue: number, round, head: sha, request, phase } = job;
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
			id: [kind, request, round, phase, sha, job.attempt].join(":"),
			kind,
			number,
			sha,
			action: phase,
			at: new Date().toISOString(),
			data,
		},
	]);
}
export function block(db, job, reason) {
	persist(db, {
		...job,
		phase: "blocked",
		previous: job.phase,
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
				e.id.split(":")[1] === job.request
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
					retry(db, job, d.note);
				} else if (
					d.action === "resume" &&
					job.phase === "blocked" &&
					job.previous
				) {
					persist(db, {
						...job,
						phase: job.previous,
						attempt: job.attempt + 1,
						reason: undefined,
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

export async function step(db, job, ops) {
	const save = (patch) => persist(db, { ...job, ...patch, errors: 0 });
	switch (job.phase) {
		case "queued": {
			const active = db
				.jobs()
				.filter(
					(j) => live(j) && j.phase !== "queued" && j.issue !== job.issue,
				);
			if (
				active.length >= 2 ||
				active.some((j) =>
					j.paths.some((p) =>
						job.paths.some((q) => q.toLowerCase() === p.toLowerCase()),
					),
				)
			)
				return;
			const checked = await ops.start(job);
			if (checked === null) return;
			if (checked.reason) {
				if (checked.stale)
					return save({ phase: "cancelled", reason: checked.reason });
				return block(db, job, checked.reason);
			}
			save({ ...checked, phase: "working" });
			return;
		}
		case "working": {
			const task = ops.current(job);
			assert(
				task.worker === job.worker &&
					task.round === job.round &&
					task.id === job.task,
			);
			if (["queued", "running", "pending"].includes(task.state)) return;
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
			});
			return;
		}
		case "revise": {
			await ops.revise(job);
			save({
				phase: "working",
				round: job.round + 1,
				rejected: job.head ?? job.rejected,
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
			const result = await ops.ship(job);
			const withPr = { ...job, pr: result.pr ?? job.pr };
			if (result.state === "failed")
				return retry(db, withPr, "PR 门禁失败 · " + result.reason);
			if (result.state === "blocked") return block(db, withPr, result.reason);
			if (result.state === "merged") {
				assert(result.merge && withPr.pr);
				save({ pr: withPr.pr, merge: result.merge, phase: "merged" });
			} else if (
				result.pr !== job.pr ||
				job.errors ||
				result.reason !== job.reason
			)
				save({ pr: withPr.pr, reason: result.reason });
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
