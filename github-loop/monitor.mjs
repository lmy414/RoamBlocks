import { randomUUID } from "node:crypto";
import { existsSync } from "node:fs";
import { join, resolve } from "node:path";
import { Ledger } from "../coordinator/ledger.ts";
import { pollGitHub as poll } from "./channels.mjs";
import { block, progress } from "./flow.mjs";
import { Journal } from "./journal.mjs";
import { active, layout, network } from "./local.mjs";
import { operations } from "./operations.mjs";

const paths = layout(resolve(process.argv[2]));
if (!process.send || !existsSync(paths.config)) process.exit(1);
const { binding } = active(paths, true);
const db = new Journal(paths.file);
const releasePaused = "本机发布未完成，自动操作暂停";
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
// Correlate replies without echoing batch credentials. A late acknowledgement cannot authorize a later check.
const waiting = new Map();
let sequence = 0;
function ask(type, batch) {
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
function current(diagnostic = false) {
	const state = active(paths, diagnostic);
	for (const key of ["owner", "botId", "projectId", "repository"])
		if (binding[key] !== state.binding[key]) process.exit(0);
	return state;
}
// The old inbox has no target column. Pin it once to the verified installation and retire
// outstanding main-chat credentials in the same transaction. Keep rowids and completed decisions.
let ready = false;
function bindInbox() {
	const { owner, projectId, botId, repository } = binding;
	const key = "privateListenerV1";
	db.tx(() => {
		const prior = db.read(key);
		if (prior !== null) {
			if (
				prior.owner !== owner ||
				prior.projectId !== projectId ||
				prior.botId !== botId ||
				prior.repository !== repository
			)
				throw Error("事件账本绑定不匹配");
			return;
		}
		// A crash after delivery but before db.sent() also leaves an exposed credential.
		const legacy = db.db
			.prepare("SELECT DISTINCT batch FROM inbox WHERE decision IS NULL")
			.all();
		const rotate = db.db.prepare(
			"UPDATE inbox SET batch=?,sent=0 WHERE batch=? AND decision IS NULL",
		);
		for (const { batch } of legacy) rotate.run(randomUUID(), batch);
		db.set(key, { owner, projectId, botId, repository });
	});
	ready = true;
}
async function verified(type) {
	if (!(await ask(type))) throw Error("会话权限已变化");
	current();
	if (!ready) bindInbox();
}
async function deliver() {
	for (const batch of db.pending()) {
		current();
		if (!(await ask("batch", batch))) throw Error("监听投递未确认");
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
	let problem;
	try {
		problem = current(true).problem;
	} catch {
		process.exit(0);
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
				current();
				db.tx(() => {
					db.store(events, cursor);
					const error = db.read("error");
					if (error === "GitHub 同步失败" || error === releasePaused)
						db.set("error", null);
				});
			})
			.catch(() => {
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
		verified("work")
			.then(() => progress(db, ops))
			.then(() => {
				if (db.read("error") === "任务推进失败") db.set("error", null);
			})
			.catch(() => db.set("error", "任务推进失败"))
			.finally(() => {
				working = false;
			});
	}
	if (ready && !problem && !sending && now >= nextSend) {
		nextSend = now + 15000;
		sending = true;
		deliver()
			.then(() => {
				if (db.read("error") === "会话投递未确认，自动重试")
					db.set("error", null);
			})
			.catch(() => db.set("error", "会话投递未确认，自动重试"))
			.finally(() => {
				sending = false;
			});
	}
}
tick();
setInterval(tick, 5000);
