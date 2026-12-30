// Mio 项目审查与用量。固定源码依据和隔离验证见 operations.test.mjs 开头。
import assert from "node:assert/strict";
import { join } from "node:path";
import { fromPi } from "../coordinator/agent.ts";
import { assessSupplement, ReviewWaiting, reviewerId } from "../coordinator/audit.ts";
import {
	catalogFromModelsJson,
	resolveModel,
	resolveReviewerModel,
} from "../coordinator/roles.ts";
import { UsageStore } from "../coordinator/usage.ts";
import { challenge, pendingRecheck, reviewProof } from "./flow.mjs";
import { active } from "./local.mjs";

// The monitor alone owns the journal, fixed assignment and listener IPC. None
// of these capabilities is exposed to the execution room or the model.
export function reviewPorts(paths, ledger, journal, verifyListener, sourceFor = fromPi) {
	const usage = new UsageStore(ledger.db);
	const { projectId, botId, owner } = paths.binding;
	assert.equal(owner, ledger.owner);
	function ticket(call) {
		const { binding } = active(paths);
		assert(
			binding.owner === owner &&
				binding.projectId === projectId &&
				binding.botId === botId,
		);
		assert(["reviewer", "planner"].includes(call.role) && call.projectId === projectId);
		const book = ledger.read();
		const task = book.tasks.find((t) => t.id === call.task);
		assert(
			task &&
				task.projectId === projectId &&
				task.botId === botId &&
				task.round === call.round,
		);
		assert(
			task.delivery?.head === call.head &&
				task.assignerSessionId === ledger.root,
		);
		assert(![ledger.root, botId, task.worker].includes(call.session));
		assert(!book.tasks.some((t) => t.delivery?.room?.session === call.session));
		ledger.verifyProject(task);
		return task;
	}
	const calls = (taskId) =>
		usage.calls({ taskId, projectId, role: "reviewer", phase: "review" });
	// #38 · usage_calls.call_id is unique. Keep admission independent of any paged projection.
	const billed = (id) => ledger.db.prepare("SELECT 1 FROM usage_calls WHERE call_id=?").get(id);
	// Keep the original grant across crashes between Durable's answer and its meter marker.
	const epoch = () => paths.binding.pauseId ?? null;
	function settle(sample, missing = false) {
		// Do not call active()/ticket() here. An outstanding response is chargeable after revocation.
		const { id, task, session, role, round, head, decision, at } = sample;
		assert(["planner", "reviewer"].includes(role) && sample.projectId === projectId && id === session);
		const call = {
			callId: id, sessionId: session, projectId, botId, taskId: task, role, round, at,
			phase: role === "planner" ? "dispatch" : "review",
			pricing: sample.pricing,
			...(role === "reviewer" ? { verdict: { decision: decision ?? "hold", head } } : {}),
			...(missing ? { missing: "no-entry" } : { message: {
				provider: sample.provider, model: sample.modelId, thinkingLevel: sample.thinking,
				api: sample.api, stopReason: sample.stopReason, usage: sample.usage, durationMs: sample.durationMs,
			} }),
		};
		const result = usage.settle(id, call);
		if (!result.recorded && role === "reviewer") {
			const original = calls(task).find((c) => c.callId === id);
			assert(original?.verdict === call.verdict.decision && original.verdictHead === head);
		}
		try {
			active(paths);
			assert.deepEqual(journal.read("admitted:" + id), { pauseId: epoch() });
		} catch {
			journal.set("late:" + id, true);
		}
	}
	const meter = {
		allow(call) {
			const task = ticket(call);
			assert(task.state === "review" && !task.failed && call.id === call.session);
			if (billed(call.id)) return false;
			const scope = { projectId, taskId: task.id };
			const q = usage.quote({ ...scope, quoteId: call.id, estimate: call.estimate, pricing: call.pricing });
			if (q.duplicate) {
				if (q.state === "held") throw new ReviewWaiting("同一调用正在等待回执");
				return false;
			}
			if (!q.allowed || q.state !== "held") {
				const blocked = [q.task, q.project].filter((s) => s?.policy === "block");
				if (!q.holds.length && call.pricing === "priced" && blocked.some((s) => s.reserved > 0) &&
					blocked.every((s) => !s.unknownCalls && s.spent < s.limit && s.projected - s.reserved <= s.limit))
					throw new ReviewWaiting("其他调用暂时占用预算");
				return false;
			}
			try {
				journal.set("admitted:" + call.id, { pauseId: epoch() });
			} catch (error) {
				usage.cancel(call.id);
				throw error;
			}
			return true;
		},
		beforeSubmit(call) {
			const task = ticket(call);
			assert(task.state === "review" && !task.failed);
			// The candidate has already reserved its share. Recheck holds and expiry without charging it twice.
			const held = ledger.db.prepare("SELECT expires_at FROM usage_quotes WHERE quote_id=? AND state='held'").get(call.id);
			const budget = usage.check({ projectId, taskId: task.id });
			assert(held?.expires_at > Date.now() && !budget.holds.length);
			assert(![budget.task, budget.project].some((s) => s?.policy === "block" && (s.overspent || s.unknownCalls)));
		},
		cancel(call) {
			usage.cancel(call.id);
		},
		record: (sample) => settle(sample),
		missing: (call) => settle(call, true),
		late: (id) => !!journal.read("late:" + id),
	};
	function evidence(input, kind) {
		const job = journal.job(input.issue);
		const expected = kind === "approval" ? "candidate" : "finish";
		assert(job?.phase === expected || (job?.previous === expected && pendingRecheck(journal, job)));
		assert(
			job.gate === input.id && active(paths).binding.planner?.enabled === true,
		);
		assert.deepEqual(input, challenge(job, kind));
		const session = reviewerId(job.task, job.head, job.round, undefined, job.supplement?.id);
		assert(!meter.late(session));
		const task = ticket({ ...input, role: "reviewer", session });
		assert.equal(job.proof, reviewProof(job, task));
		assert(
			job.review.role === "reviewer" &&
				job.review.reviewer === session &&
				job.review.decision === "pass",
		);
		assert(job.review.binding === job.proof && job.review.head === job.head);
		const call = calls(task.id).find((c) => c.callId === session);
		assert(
			call?.sessionId === session &&
				call.botId === botId &&
				call.round === task.round,
		);
		assert(call.verdict === "pass" && call.verdictHead === job.head);
		const check = challenge(job, "approval").id;
		assert(
			job.tests.head === job.head &&
				job.tests.passed === true &&
				journal.read("checked:" + check) === job.proof,
		);
		if (kind === "delivery") {
			assert(
				job.approved === job.head &&
					job.approval?.id === check &&
					job.approval.decision === "pass",
			);
			assert.deepEqual(job.mergeCheck, {
				head: job.head,
				merge: job.merge,
				pr: job.pr,
			});
		}
		return job;
	}
	return {
		async assess(input, check) {
			const sessionId = "planner-" + input.binding;
			const model = await resolveModel({
				role: "planner", configDir: paths.home, catalog: catalogFromModelsJson(paths.home),
				projectId, taskId: input.task, sessionId,
			});
			check();
			const source = sourceFor(paths.data, model.provider, model.model, model.thinking);
			const ready = await assessSupplement(paths.dir, source, input, {
				...meter,
				beforeSubmit(call) {
					meter.beforeSubmit(call);
					check();
				},
			});
			check();
			return ready && !meter.late(sessionId);
		},
		async reviewSource(call) {
			assert.equal(call.role, "reviewer");
			ticket(call);
			const model = await resolveReviewerModel({
				configDir: paths.home,
				catalog: catalogFromModelsJson(paths.home),
				projectId,
				taskId: call.task,
				sessionId: call.session,
			});
			ticket(call);
			return sourceFor(paths.data, model.provider, model.model, model.thinking);
		},
		meter,
		checked(job, tests) {
			// Only operations.test reaches this point, after checkCandidate succeeded.
			assert.deepEqual(journal.job(job.issue), job);
			assert(
				(job.phase === "test" || (job.previous === "test" && pendingRecheck(journal, job))) &&
				tests.head === job.head && tests.checks?.length,
			);
			const key = challenge(
				{ ...job, tests: { ...tests, passed: true } },
				"approval",
			).id;
			journal.set("checked:" + key, job.proof);
		},
		async approval(input, inspect) {
			const job = evidence(input, "approval");
			const tree = await inspect(job);
			evidence(input, "approval");
			if (job.tests.screenshot || job.uiImage) {
				const grant = active(paths).binding;
				const file = job.uiImage ? join(tree.folder, job.uiImage) : job.tests.screenshot;
				const hash = job.uiImage ? job.images[job.uiImage] : job.tests.imageHash;
				const batch = journal.imageRequest(job, file, hash, grant);
				const sent = "image-sent:" + batch;
				if (!journal.read(sent)) {
					// Pi deduplicates this private notification by its batch, including after restart.
					await verifyListener(batch);
					evidence(input, "approval");
					journal.set(sent, true);
				}
				const [{ decision }] = journal.imageInbox(batch, grant);
				if (!decision) return;
				if (decision.action !== "approve" || decision.imageHash !== hash || decision.head !== job.head ||
					decision.round !== job.round || !decision.viewed || !decision.redacted)
					return { ...input, decision: "hold", evidence: "截图来源、显示状态或脱敏尚未核实" };
				await verifyListener();
				await inspect(job);
				evidence(input, "approval");
				assert.deepEqual(journal.imageInbox(batch, active(paths).binding)[0].decision, decision);
			}
			return {
				...input,
				decision: "pass",
				evidence: "已核对独立审查账目、同一提交的隔离检查和原工作树",
			};
		},
		async verifyDelivery(input, verify) {
			const job = evidence(input, "delivery");
			await verifyListener();
			evidence(input, "delivery");
			if (!(await verify(job))) return;
			await verifyListener();
			evidence(input, "delivery");
			return {
				...input,
				decision: "pass",
				evidence:
					"监听已复核原问题关闭、绑定 PR、主线提交、CI 和适用的安装回执",
			};
		},
	};
}
