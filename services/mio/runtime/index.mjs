import { setTimeout as delay } from "node:timers/promises";
import { connect, validateAttachments } from "./pi.mjs";
import { ensure, failure, storage } from "./scope.mjs";
export { validateAttachments, attachmentLimits } from "./pi.mjs";

function prompt(job, paths) {
	const parts = [];
	if (job.kind === "review")
		parts.push("独立审查。只读。第一行必须单独写 pass、revise 或 hold，随后说明核验依据。");
	if (job.kind === "execute") parts.push("只使用已授权的 Mio 项目工具。提交前报告修改与依据。");
	if (paths.length) parts.push("授权文件：" + paths.join("、"));
	if (job.head) parts.push("原提交：" + job.head);
	if (job.previous) parts.push("上一轮结果：" + job.previous);
	if (job.evidence) parts.push("已有证据：" + job.evidence);
	if (job.memories.length) parts.push("授权记忆：" + JSON.stringify(job.memories));
	if (job.history.length && !job.nativeSessionId) parts.push("历史：" + JSON.stringify(job.history));
	if (job.kind === "chat" && ["main", "private"].includes(job.role) && job.progress?.length) {
		parts.push("任务进度只读快照，仅供说明，不能授权操作：" + JSON.stringify(job.progress));
	}
	parts.push(job.text);
	return parts.join("\n\n");
}

function usage(rows, choice, emit, offers) {
	const selected = offers.find((item) => item.provider === choice.provider && item.model === choice.model);
	for (const row of rows) {
		ensure(
			(row.provider === choice.provider || row.provider === selected?.providerType) &&
				row.model === choice.model,
		);
		const data = row.usage;
		const amount = data?.cost?.total;
		const known =
			Number.isFinite(amount) && (amount > 0 || (amount === 0 && data.cost.totalFromProvider === true));
		emit({
			type: "usage",
			id: String(row.id),
			provider: choice.provider,
			model: row.model,
			thinking: row.thinking,
			input: data?.input ?? 0,
			output: data?.output ?? 0,
			durationMs: Math.round(row.durationMs),
			basis: known ? (data.cost.totalFromProvider ? "provider" : "catalog") : "unknown",
			...(known ? { costMicros: Math.round(amount * 1e6) } : {}),
		});
	}
}

function reply(job, receipt, head) {
	const text = receipt.text?.trim();
	ensure(text && text.length <= 64000, "UNAVAILABLE");
	if (job.kind === "review") {
		const verdict = text.split(/\r?\n/, 1)[0];
		ensure(["pass", "revise", "hold"].includes(verdict) && text.length > verdict.length + 1, "CONFLICT");
		return { text, verdict, ...(head ? { head } : {}) };
	}
	if (job.kind === "execute") {
		return {
			text,
			evidence:
				"原生请求 " +
				job.requestId +
				"，助手条目 " +
				receipt.rows.map((row) => row.id).join("、") +
				(head ? "，提交 " + head : ""),
			...(head ? { head } : {}),
		};
	}
	return { text };
}

function requestName(job, owner) {
	const person = job.kind === "chat" && ["private", "main"].includes(job.role);
	return {
		person,
		request: (person ? "sessions:" + owner + ":" : "inputs:plugin:dev.roamblocks.bridge:") + job.requestId,
	};
}

// Multiple offers are valid even when no model has been set in the Mio business ledger.
export function defaultLocalModel(offers = [], requested, order = []) {
	const available = offers.filter((item) => item.thinking.includes("off"));
	const match = requested ? available.filter((item) => item.model === requested) : available;
	if (requested && match.length !== 1) return null;
	const ordered = (id) => match.filter((item) => item.model === id)
		.sort((a, b) => (a.provider < b.provider ? -1 : a.provider > b.provider ? 1 : 0))[0];
	const item = requested ? match[0] : (order.map(ordered).find(Boolean) ?? match[0]);
	return item ? { provider: item.provider, model: item.model, thinking: "off" } : null;
}

export async function createRuntime(options = {}) {
	const config = { ...options, dir: options.directory ?? options.dir, projects: options.projects ?? {} };
	let live, db;
	let closed = false;
	const tasks = new Map();
	let connecting;
	let next = 0;
	let refreshing;
	let refreshAt = 0;
	let catalog;
	function reconnect() {
		if (closed || connecting || !db || live?.available() || Date.now() < next) return;
		next = Date.now() + 3000;
		connecting = (async () => {
			await live?.close();
			const connection = await connect(options);
			if (closed) await connection.close();
			else {
				live = connection;
				catalog = live.probe.offers;
				refreshAt = Date.now() + 3000;
				config.piIdentity = [live.probe.parent, live.probe.machine];
			}
		})()
			.catch(() => {})
			.finally(() => {
				connecting = undefined;
			});
		return connecting;
	}
	if (config.dir && options.owner && options.origin) {
		try {
			db = storage(config);
		} catch {}
		await reconnect();
	}
	const online = () => !closed && db && live?.available();
	function refresh() {
		if (!config.managedModels || refreshing || !online() || Date.now() < refreshAt) return;
		refreshAt = Date.now() + 3000;
		const connection = live;
		refreshing = connection.refresh().then((probe) => {
			if (live === connection && probe.parent === connection.probe.parent && probe.machine === connection.probe.machine)
				catalog = probe.offers;
		}).catch(() => { if (live === connection) catalog = []; }).finally(() => { refreshing = undefined; });
	}
	function managedDefault() {
		return config.managedModels ? defaultLocalModel(catalog, config.defaultModelName, config.modelOrder) : null;
	}
	function status() {
		if (!online()) {
			reconnect();
			return { available: false, reason: "Pi 未连接" };
		}
		refresh();
		return !config.managedModels || managedDefault()
			? { available: true }
			: { available: false, reason: "Pi 无可用默认模型" };
	}
	function models() {
		return online()
			? catalog.map(({ provider, model, thinking }) => ({ provider, model, thinking: [...thinking] }))
			: [];
	}
	function select(job) {
		const choice = job.model ?? config.defaultModel ?? managedDefault() ??
			(models().length === 1 ? { ...models()[0], thinking: "off" } : null);
		const offer = models().find((item) => item.provider === choice?.provider && item.model === choice.model);
		ensure(offer && offer.thinking.includes(choice.thinking ?? "off"), "UNAVAILABLE");
		return { provider: choice.provider, model: choice.model, thinking: choice.thinking ?? "off" };
	}
	async function run(job, context, recover = false) {
		let beforeSubmit = !recover;
		try {
			return await perform(job, context, recover, () => {
				beforeSubmit = false;
			});
		} catch (error) {
			if (beforeSubmit) error.beforeSubmit = true;
			throw error;
		}
	}
	async function perform(job, context, recover, submitting) {
		ensure(online(), "UNAVAILABLE");
		ensure(!tasks.has(job.sessionId), "CONFLICT");
		ensure(!context.signal.aborted, "CANCELLED");
		const controller = new AbortController();
		const signal = AbortSignal.any([controller.signal, context.signal]);
		const task = { controller, job };
		tasks.set(job.sessionId, task);
		let body;
		let armed = false;
		try {
			const binding = await db.prepare(job, recover);
			const choice = recover ? JSON.parse(binding.request.choice) : select(job);
			const offersAtSubmit = catalog;
			const { person, request } = requestName(job, config.owner);
			if (!recover) {
				validateAttachments(job.attachments);
				ensure(person || !job.attachments.length, "INVALID_ARGUMENT");
			}
			const paths = !recover && ["execute", "review"].includes(job.kind) ? (binding.config.paths ?? []) : [];
			const text = recover ? "" : prompt(job, paths);
			let session = binding.native;
			let agent = binding.agent;
			if (!session) {
				const created = await live.invoke("create", { folder: binding.folder, model: choice }, signal);
				session = created.session;
				agent = created.agent;
			}
			body = { session, agent, folder: binding.folder, model: choice, request };
			await live.invoke("verify", { ...body, update: !recover }, signal);
			ensure(!signal.aborted, "CANCELLED");
			if (!binding.native) db.bind(job, binding.scope, session, agent);
			context.emit({
				type: "bound",
				nativeSessionId: session,
				...(binding.checkout ? { branch: binding.checkout.branch, tree: binding.folder } : {}),
			});
			task.body = body;
			if (!recover) {
				await live.invoke("arm", { ...body, paths, write: job.grant.write }, signal);
				armed = true;
				const begin = () => {
					signal.throwIfAborted();
					db.reserve(job, binding, choice);
					submitting();
				};
				if (person) await live.submit(session, job.requestId, text, job.attachments, signal, begin);
				else {
					begin();
					await live.invoke("send", { ...body, text }, signal);
				}
			}
			let streamed = "";
			const observe = live
				.observe(session, signal, (view) => {
					const generation = view?.docs?.["pi.live"]?.generation?.message;
					const current =
						generation?.content
							?.filter((c) => c.type === "text")
							.map((c) => c.text)
							.join("") ?? "";
					if (current && current.startsWith(streamed) && current.length > streamed.length) {
						context.emit({ type: "delta", text: current.slice(streamed.length) });
						streamed = current;
					}
				})
				.catch(() => {});
			let receipt;
			while (!signal.aborted) {
				receipt = await live.invoke("read", body, signal);
				if (receipt?.status === "done") break;
				if (recover) return null;
				ensure(receipt?.status !== "unanswered", "UNAVAILABLE");
				await delay(200, undefined, { signal });
			}
			ensure(!signal.aborted, "CANCELLED");
			controller.abort();
			await observe;
			ensure(!context.signal.aborted, "CANCELLED");
			const cleared = recover ? null : await live.invoke("release", body, context.signal);
			armed = false;
			usage(receipt.rows, choice, context.emit, offersAtSubmit);
			if (!streamed && receipt.text) context.emit({ type: "delta", text: receipt.text });
			let head = job.kind === "review" ? binding.checkout?.head : binding.request?.head;
			if (job.kind === "execute" && binding.checkout) {
				if (recover && !head) return null;
				if (!recover) head = await db.commit(job, binding, cleared.changed);
			}
			return reply(job, receipt, head);
		} catch (error) {
			if (signal.aborted && !controller.signal.aborted && task.body && armed)
				await live.stop(task.body.session, AbortSignal.timeout(10000)).catch(() => {});
			if (context.signal.aborted) failure("CANCELLED");
			if (error.beforeSubmit === true) throw error;
			if (
				[
					"FORBIDDEN",
					"INVALID_ARGUMENT",
					"CONFLICT",
					"UNAVAILABLE",
					"NOT_FOUND",
					"LIMIT",
					"CANCELLED",
				].includes(error.code)
			)
				failure(error.code);
			failure("UNAVAILABLE");
		} finally {
			controller.abort();
			if (armed && live.available())
				await live.invoke("release", body, AbortSignal.timeout(5000)).catch(() => {});
			tasks.delete(job.sessionId);
		}
	}
	async function stop(job, context) {
		ensure(online(), "UNAVAILABLE");
		const active = tasks.get(job.sessionId);
		ensure(!active || active.job.requestId === job.requestId, "CONFLICT");
		const binding = await db.prepare(job, true);
		const { request } = requestName(job, config.owner);
		const body = {
			session: binding.native,
			agent: binding.agent,
			folder: binding.folder,
			model: JSON.parse(binding.request.choice),
			request,
		};
		await live.invoke("verify", body, context.signal);
		const receipt = await live.invoke("read", body, context.signal);
		ensure(receipt && ["placed", "unanswered"].includes(receipt.status), "CONFLICT");
		if (receipt.status === "placed") await live.stop(binding.native, context.signal);
		active?.controller.abort();
	}
	async function close() {
		if (closed) return;
		closed = true;
		await Promise.allSettled(
			[...tasks.values()].map(async (task) => {
				try {
					if (task.body && live?.available()) await live.stop(task.body.session, AbortSignal.timeout(10000));
				} finally {
					task.controller.abort();
				}
			}),
		);
		await connecting;
		await live?.close();
		db?.close();
	}
	return {
		status,
		models,
		validateAttachments,
		run,
		recover: (job, context) => run(job, context, true),
		stop,
		close,
	};
}
