import { existsSync } from "node:fs";
import { join, resolve } from "node:path";
import { Ledger } from "../coordinator/ledger.ts";
import { poll } from "./events.mjs";
import { block, progress } from "./flow.mjs";
import { Journal } from "./journal.mjs";
import { active, layout, network } from "./local.mjs";
import { operations } from "./operations.mjs";

const paths = layout(resolve(process.argv[2]));
if (!process.send || !existsSync(paths.config)) process.exit(1);
const { binding } = active(paths, true);
const db = new Journal(paths.file);
const ledger = new Ledger(
	join(paths.home, "tasks.sqlite"),
	binding.owner,
	paths.project,
	true,
);
const send = (msg) => process.connected && process.send(msg);
const ops = operations(paths, ledger, () => send({ type: "tasks" }));
const api = network(paths).api;
process.on("disconnect", () => process.exit(0));
const inflight = new Set();
let confirm;
async function verified() {
	const ok = await new Promise((resolve) => {
		const timer = setTimeout(() => resolve(false), 35000);
		confirm = (result) => {
			clearTimeout(timer);
			resolve(result);
		};
		send({ type: "verify", batch: "verify" });
	});
	if (!ok) throw Error("会话权限已变化");
	active(paths);
	await progress(db, ops);
}
process.on("message", ({ batch, ok }) => {
	if (batch === "verify") {
		confirm?.(ok);
		return;
	}
	if (!inflight.delete(batch)) return;
	if (ok) {
		db.sent(batch);
		if (db.read("error") === "会话投递未确认，自动重试") db.set("error", null);
	} else db.set("error", "会话投递未确认，自动重试");
});
let polling = false,
	working = false,
	nextPoll = 0,
	nextWork = 0,
	nextSend = 0;
function tick() {
	let problem;
	try {
		problem = active(paths, true).problem;
	} catch {
		process.exit(0);
	}
	if (problem) {
		db.set("error", "本机发布未完成，自动操作暂停");
		for (const job of db.jobs())
			if (job.phase === "activate") block(db, job, "发布失败，检查回退记录");
	}
	const now = Date.now();
	db.set("heartbeat", now);
	if (!problem && !polling && now >= nextPoll) {
		nextPoll = now + 60000;
		polling = true;
		poll(db.read("cursor"), api)
			.then(({ cursor, events }) => {
				active(paths);
				db.store(events, cursor);
				if (db.read("error") === "GitHub 同步失败") db.set("error", null);
			})
			.catch(() => {
				const n = 1 + (db.read("failures") ?? 0);
				db.set("failures", n);
				db.set("error", "GitHub 同步失败");
				if (n === 3)
					db.store([
						{
							id: "outage:" + (db.read("lastPoll") ?? 0),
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
		!working &&
		now >= nextWork &&
		(db.commands().length ||
			db
				.jobs()
				.some(
					(j) =>
						!["blocked", "candidate", "done", "cancelled"].includes(j.phase),
				))
	) {
		nextWork = now + 10000;
		working = true;
		verified()
			.then(() => {
				if (db.read("error") === "任务推进失败") db.set("error", null);
			})
			.catch(() => db.set("error", "任务推进失败"))
			.finally(() => {
				working = false;
			});
	}
	if (now >= nextSend) {
		nextSend = now + 15000;
		for (const batch of db.pending()) {
			if (inflight.has(batch)) continue;
			inflight.add(batch);
			send({ type: "batch", batch });
		}
	}
}
tick();
setInterval(tick, 5000);
