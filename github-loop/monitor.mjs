import { existsSync } from "node:fs";
import { join, resolve } from "node:path";
import { Ledger } from "../coordinator/ledger.ts";
import { pollGitHub as poll } from "./channels.mjs";
import { block, pendingRecheck, progress } from "./flow.mjs";
import { Journal } from "./journal.mjs";
import { active, layout, monitorLifetime, network } from "./local.mjs";
import { operations } from "./operations.mjs";
import { reviewPorts } from "./review.mjs";
import { scheduleStatus, validatePlanner } from "./schedule.mjs";

const paths = layout(resolve(process.argv[2]));
if (!process.send || !existsSync(paths.config)) process.exit(1);
const { binding } = active(paths, true);
// Every operation, including callbacks after await, shares this monitor's original authority.
paths.binding = Object.freeze(binding);
const db = new Journal(paths.file);
const planned =
	binding.planner !== undefined && validatePlanner(binding.planner).enabled;
const releasePaused = "本机发布未完成，自动操作暂停";
const ledger = new Ledger(
	join(paths.home, "tasks.sqlite"),
	binding.owner,
	paths.project,
	true,
);
const send = (msg) => !paths.stopped && process.connected && process.send(msg);
const lifetime = monitorLifetime(paths, () => {
	db.close();
	ledger.db.close();
	process.exit(0);
});
const ports = reviewPorts(paths, ledger, db, (batch) => verified(batch ? "batch" : "work", batch));
const ops = operations(paths, ledger, () => send({ type: "tasks" }), ports);
const api = network(paths).api;
process.on("disconnect", lifetime.stop);
// Correlate replies without echoing batch credentials. A late acknowledgement cannot authorize a later check.
const waiting = new Map();
let sequence = 0;
function ask(type, batch) {
	if (paths.stopped) return Promise.resolve(false);
	const request = ++sequence;
	return new Promise((resolve) => {
		const timer = setTimeout(() => finish(false), 35000);
		function finish(ok) {
			clearTimeout(timer);
			waiting.delete(request);
			resolve(ok === true);
		}
		waiting.set(request, finish);
		send({ type, request, batch });
	});
}
process.on("message", ({ request, ok }) => waiting.get(request)?.(ok));
let ready = false;
async function verified(type, batch) {
	active(paths);
	if (!(await ask(type, batch))) throw Error("会话权限已变化");
	active(paths);
	if (!ready) {
		db.bindInbox(binding);
		ready = true;
	}
}
async function deliver() {
	for (const batch of db.pending()) {
		active(paths);
		if (!(await ask("batch", batch))) throw Error("监听投递未确认");
		active(paths);
		db.sent(batch);
	}
}
let polling = false,
	sending = false,
	working = false,
	nextPoll = 0,
	nextWork = 0,
	nextSend = 0;
function tick() {
	if (paths.stopped) return;
	let problem;
	try {
		problem = active(paths, true).problem;
	} catch {
		return lifetime.stop();
	}
	if (problem) {
		db.set("error", releasePaused);
		for (const job of db.jobs())
			if (job.phase === "activate") block(db, job, "发布失败，检查回退记录");
	}
	const now = Date.now();
	db.set("heartbeat", now);
	if (!problem && !polling && now >= nextPoll) {
		nextPoll = now + 60000;
		polling = true;
		verified("verify")
			.then(
				() => {
					if (db.read("error") === "项目授权或事件账本绑定异常")
						db.set("error", null);
					return poll(db.read("cursor"), api);
				},
				() => {
					db.set("error", "项目授权或事件账本绑定异常");
					nextPoll = Date.now() + 15000;
				},
			)
			.then((result) => {
				if (!result) return;
				const { cursor, events } = result;
				active(paths);
				db.tx(() => {
					db.store(events, cursor);
					const error = db.read("error");
					if (error === "GitHub 同步失败" || error === releasePaused)
						db.set("error", null);
				});
			})
			.catch(() => {
				if (paths.stopped) return;
				const n = 1 + (db.read("failures") ?? 0);
				db.set("failures", n);
				db.set("error", "GitHub 同步失败");
				if (n === 3)
					db.store([
						{
							id: `outage:${db.read("lastPoll") ?? 0}`,
							kind: "outage",
							action: "check",
							data: {},
						},
					]);
				nextPoll =
					Date.now() + Math.min(900000, 60000 * 2 ** Math.min(4, n - 1));
			})
			.finally(() => {
				polling = false;
			});
	}
	if (
		!problem &&
		ready &&
		!working &&
		now >= nextWork &&
		((planned ? db.unplanned().length : db.commands().length) ||
			(planned &&
				scheduleStatus(db, binding.planner, now).some(
					(s) => s.next <= db.read("lastPoll"),
				)) ||
			db
				.jobs()
				.some(
					(j) =>
						(planned && (j.phase === "candidate" || pendingRecheck(db, j))) ||
						!["blocked", "candidate", "done", "cancelled"].includes(j.phase),
				))
	) {
		nextWork = now + 10000;
		working = true;
		lifetime.run(async () => {
			await verified("work");
			await progress(db, ops);
		})
			.then(() => {
				if (!paths.stopped && db.read("error") === "任务推进失败") db.set("error", null);
			})
			.catch(() => { if (!paths.stopped) db.set("error", "任务推进失败"); })
			.finally(() => {
				working = false;
			});
	}
	// In planner mode "work" attests the private listener without sending a model
	// turn or a CLI batch credential. Ordinary events are consumed by progress().
	if (!planned && ready && !problem && !sending && now >= nextSend) {
		nextSend = now + 15000;
		sending = true;
		deliver()
			.then(() => {
				if (db.read("error") === "会话投递未确认，自动重试")
					db.set("error", null);
			})
			.catch(() => { if (!paths.stopped) db.set("error", "会话投递未确认，自动重试"); })
			.finally(() => {
				sending = false;
			});
	}
}
tick();
setInterval(tick, 5000);
