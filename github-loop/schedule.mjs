// Only the installed operator CLI can change this project's rules. The monitor
// consumes the existing GitHub cursor and Journal transaction. See planner.test.mjs.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { ordinary } from "./journal.mjs";

const week = 7 * 86400000;
const time = (n) =>
	Number.isSafeInteger(n) && n > 0 && n < 8640000000000000 - week;
const text = (s) =>
	typeof s === "string" &&
	s &&
	s.trim() === s &&
	s.length <= 2000 &&
	!/[\p{C}\p{Zl}\p{Zp}]/u.test(s);
const fields = (value, allowed) =>
	value &&
	typeof value === "object" &&
	!Array.isArray(value) &&
	Object.keys(value).every((key) => allowed.includes(key));
const digest = (value) =>
	createHash("sha256").update(JSON.stringify(value)).digest("hex");
const lastKey = (id) => "weekly:" + id;
const onceKey = (id, slot) => "choice:" + digest(["once", id, String(slot)]);

export function validatePlanner(planner) {
	assert(
		fields(planner, ["enabled", "rules", "weekly"]) && planner.enabled === true,
	);
	const { rules, weekly = [] } = planner;
	assert(Array.isArray(rules) && Array.isArray(weekly));
	const labels = new Set();
	for (const r of rules) {
		assert(
			fields(r, ["kind", "label", "goal", "acceptance", "priority", "paths"]),
		);
		assert(text(r.label) && text(r.goal) && !labels.has(r.label));
		if (["feature", "plan"].includes(r.kind)) {
			assert(fields(r, ["kind", "label", "goal"]));
			continue;
		}
		assert(
			r.kind === "defect" &&
				text(r.acceptance) &&
				r.goal.length + r.acceptance.length <= 3800,
		);
		assert(
			Number.isInteger(r.priority ?? 0) &&
				(r.priority ?? 0) >= 0 &&
				(r.priority ?? 0) <= 9,
		);
		assert(Array.isArray(r.paths) && r.paths.length && r.paths.length <= 12);
		assert(r.paths.every((p) => ordinary(p) && p.length <= 240));
		assert(
			new Set(r.paths.map((p) => p.normalize().toLowerCase())).size ===
				r.paths.length,
		);
		labels.add(r.label);
	}
	const ids = new Set();
	for (const plan of weekly) {
		assert(
			fields(plan, ["id", "label", "firstAt"]) &&
				text(plan.id) &&
				/^[\w-]{1,64}$/.test(plan.id),
		);
		assert(
			!ids.has(plan.id) && labels.delete(plan.label) && time(plan.firstAt),
		);
		ids.add(plan.id);
	}
	return planner;
}

// Keep the nominal slot even if this occurrence runs early. A restart catches
// up the most recent missed inspection, never a burst of obsolete dispatches.
export function scheduleStatus(db, planner, now = Date.now()) {
	return (planner?.weekly ?? []).map((plan) => {
		const { id, firstAt } = plan;
		const last = db.read(lastKey(id));
		let occurrence =
			firstAt + Math.max(0, Math.floor((now - firstAt) / week)) * week;
		if (last && last.occurrence >= occurrence)
			occurrence +=
				(1 + Math.floor((last.occurrence - occurrence) / week)) * week;
		const once = db.read(onceKey(id, occurrence));
		const next =
			once?.kind === "once" && once.planId === id && once.occurrence === occurrence &&
			time(once.at) && once.schedule === digest(plan) &&
			once.at < occurrence &&
			once.at > occurrence - week
				? once.at
				: occurrence;
		return { planId: id, occurrence, next, last };
	});
}

export function scheduleOnce(db, planner, input, now = Date.now()) {
	assert(fields(input, ["planId", "occurrence", "at"]));
	const { planId, occurrence, at } = input;
	assert(db.db.isTransaction && db.read("mioPlannerV1"));
	const plan = validatePlanner(planner).weekly?.find((p) => p.id === planId);
	assert(plan && time(at) && time(occurrence));
	const key = onceKey(planId, occurrence);
	const saved = db.read(key);
	const value = {
		kind: "once",
		planId,
		occurrence,
		at,
		schedule: digest(plan),
	};
	if (saved) {
		assert.deepEqual(saved, value);
		return false;
	}
	const slot = scheduleStatus(db, planner, now).find(
		(s) => s.planId === planId,
	);
	assert(
		slot.occurrence === occurrence &&
			now <= at &&
			at < occurrence &&
			at > occurrence - week,
	);
	db.set(key, value);
	return true;
}

export function dueInspections(db, planner, cursor, admit, now = Date.now()) {
	if (
		!planner.weekly?.length ||
		!cursor?.ready ||
		db.read("failures") !== 0 ||
		db.read("error")
	)
		return;
	const poll = db.read("lastPoll");
	if (!time(poll) || poll > now || now - poll > 150000) return;
	assert(db.db.isTransaction);
	for (const { planId, occurrence, next } of scheduleStatus(db, planner, now)) {
		// Wait for a successful poll at or after the due time.
		if (next > poll) continue;
		const plan = planner.weekly.find((p) => p.id === planId);
		let inspected = 0;
		for (const issue of Object.values(cursor.open ?? {})) {
			if (
				issue.kind !== "issue" ||
				!Array.isArray(issue.data?.labels) ||
				!issue.data.labels.some((l) => l?.name === plan.label)
			)
				continue;
			const id = "inspection:" + digest([planId, occurrence, issue.id]);
			const batch = db.store([
				{
					id,
					kind: "issue",
					number: issue.number,
					data: { state: "open", updated_at: issue.data.updated_at },
				},
			]);
			const [row] = db.inbox(batch);
			if (row) admit(row, { plan, occurrence, sourceId: issue.id });
			inspected++;
		}
		db.set(lastKey(planId), { occurrence, at: now, inspected });
	}
}
