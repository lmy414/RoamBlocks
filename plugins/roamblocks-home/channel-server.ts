import { existsSync, readFileSync, realpathSync } from "node:fs";
import { join } from "node:path";
import { type FacetHost, forbidden, type PiRoamPrincipal } from "@earendil-works/pi-roam/v1";
import { admitOwner, ServerRuntime } from "@earendil-works/pi-roam/v1/server";
import { channelLog, readLedger, repository } from "./channel-log.ts";
import {
	ChannelRecords,
	type ListenerView,
	ProjectNavigation,
	type ProjectScope,
	RunConversation,
} from "./contract.ts";
import { readBook } from "./directory.ts";
import { accessConversation } from "./isolated-chat.ts";
import { openIsolatedRun, readIsolatedRuns } from "./isolated-runs.ts";
import { verifyTaskView } from "./navigation-server.ts";
import { approved } from "./register.ts";
import { type Target, verifyListener, verifyProjectBot } from "./wake.ts";

// Re-read local grants after Pi's asynchronous permission checks. Never take a file or an owner from the page.
function checkBinding(data: string, { owner, botId, projectId }: Target) {
	const home = join(data, "roamblocks");
	const json = (file: string) => JSON.parse(readFileSync(join(home, file), "utf8"));
	const grant = json("github-loop/config.json");
	if (
		grant.enabled !== true ||
		grant.repository !== repository ||
		grant.owner !== owner ||
		grant.botId !== botId ||
		grant.projectId !== projectId ||
		json("owner.json").owner !== owner
	)
		throw Error();
	const contact = readBook(json("contacts.json"), owner).records.find((r) => r.profile.id === botId);
	if (
		!contact?.profile.face ||
		!contact.profile.name ||
		contact.projects.size !== 1 ||
		![...contact.projects].some(([id, path]) => id === projectId && path === approved(data))
	)
		throw Error();
	return home;
}

export async function readChannel(runtime: ServerRuntime, target: Target & { root: string }, signal?: AbortSignal) {
	try {
		checkBinding(runtime.dataDir, target);
		await verifyProjectBot(runtime, target, signal);
		signal?.throwIfAborted();
		return channelLog(checkBinding(runtime.dataDir, target), target);
	} catch {
		throw forbidden("运行记录不可用，请核对渠道与项目授权");
	}
}

// Read real local grants and the listener binding. No listener id, model settings or unstructured content crosses this boundary.
export async function readListener(
	runtime: ServerRuntime,
	target: ProjectScope & Target,
	detail: boolean,
	signal?: AbortSignal,
): Promise<ListenerView> {
	try {
		const loop = join(runtime.dataDir, "roamblocks", "github-loop");
		const config = join(loop, "config.json");
		if (!existsSync(config)) return { status: "未启用" };
		if (realpathSync(config) !== config) throw Error();
		const grant = JSON.parse(readFileSync(config, "utf8"));
		if (grant.enabled === false || grant.botId !== target.botId || grant.projectId !== target.projectId)
			return { status: "未启用" };
		checkBinding(runtime.dataDir, target);
		const absent = () => !existsSync(join(loop, "listener.json")) && !existsSync(join(loop, "listener.created"));
		const waiting = absent();
		if (waiting) await verifyProjectBot(runtime, target, signal);
		else await verifyListener(runtime, target, signal);
		signal?.throwIfAborted();
		if (waiting !== absent()) throw Error();
		const home = checkBinding(runtime.dataDir, target);
		// The monitor creates its own journal on first start; a missing file is an early state, not an error.
		if (!existsSync(join(home, "github-loop", "events.sqlite")))
			return { status: waiting ? "等待会话" : "等待启动", stages: [] };
		const log = channelLog(home, target);
		const age = Date.now() - log.heartbeat;
		const status =
			log.error || log.failures
				? "异常"
				: !log.heartbeat
					? "等待启动"
					: age < 0 || age > 60000
						? "心跳超时"
						: waiting
							? "等待会话"
							: "监听中";
		const stages = log.jobs.flatMap((j) =>
			j.task && j.round ? [{ task: j.task, round: j.round, status: j.gate ?? j.phase }] : [],
		);
		return detail ? { status, stages, log } : { status, stages };
	} catch {
		throw forbidden("无法核对项目监听");
	}
}

// Isolated runs use their own authorization, separate from the project loop grant:
// current owner, matching Bot/project binding, approved checkout and ledger root.
function isolatedScope(data: string, { owner, root, botId, projectId }: ProjectScope & { owner: string }) {
	const home = join(data, "roamblocks");
	const json = (file: string) => JSON.parse(readFileSync(join(home, file), "utf8"));
	const repo = approved(data);
	if (!owner || !root || json("owner.json").owner !== owner) throw Error();
	const { records } = readBook(json("contacts.json"), owner);
	const bot = records.find((r) => r.profile.id === botId);
	if (
		!bot?.profile.face ||
		!bot.profile.name ||
		bot.projects.size !== 1 ||
		![...bot.projects].some(([id, dir]) => id === projectId && dir === repo)
	)
		throw Error();
	readLedger(join(home, "tasks.sqlite"), (db) => {
		if (!db.prepare("SELECT 1 FROM book WHERE id=1 AND data->>'owner'=? AND data->>'root'=?").get(owner, root))
			throw Error("任务归属已变化");
	});
}

export function serveChannels(host: FacetHost<PiRoamPrincipal>) {
	host.serve(
		RunConversation,
		({ id, binding, ...scope }, principal, _admitted, self) => {
			if (principal?.kind !== "person") throw forbidden("仅站长可用");
			const runtime = self.registry(ServerRuntime);
			const target = { ...scope, owner: principal.person };
			const resolve = () => {
				const data = runtime.value.dataDir;
				isolatedScope(data, target);
				const address = openIsolatedRun(data, target, id, binding);
				if (!address) throw Error();
				return { data, repo: approved(data), address };
			};
			return {
				read: ({ revision }, ctx) => accessConversation(resolve, { kind: "read", revision }, ctx.abortSignal),
				send: async (input, ctx) => {
					await accessConversation(resolve, { kind: "send", ...input }, ctx.abortSignal);
					return null;
				},
				stop: async ({ revision }, ctx) => {
					await accessConversation(resolve, { kind: "stop", revision }, ctx.abortSignal);
					return null;
				},
			};
		},
		{ admit: admitOwner, untraced: true },
	);
	host.serve(
		ProjectNavigation,
		(_params, principal, _admitted, self) => {
			if (principal?.kind !== "person") throw forbidden("仅站长可用");
			const runtime = self.registry(ServerRuntime);
			const owner = principal.person;
			return {
				listener: ({ detail, ...scope }, ctx) =>
					readListener(runtime.value, { ...scope, owner }, detail, ctx.abortSignal),
				task: (scope, ctx) => verifyTaskView(runtime.value, { ...scope, owner }, ctx.abortSignal),
				runs: async (scope, ctx) => {
					try {
						isolatedScope(runtime.value.dataDir, { ...scope, owner });
						ctx.abortSignal?.throwIfAborted();
						return readIsolatedRuns(runtime.value.dataDir, { ...scope, owner });
					} catch {
						throw forbidden("无法核对隔离运行");
					}
				},
				openRun: async ({ id, binding, ...scope }, ctx) => {
					try {
						isolatedScope(runtime.value.dataDir, { ...scope, owner });
						ctx.abortSignal?.throwIfAborted();
						return !!openIsolatedRun(runtime.value.dataDir, { ...scope, owner }, id, binding);
					} catch {
						throw forbidden("无法核对隔离运行");
					}
				},
			};
		},
		{ admit: admitOwner, untraced: true },
	);
	host.serve(
		ChannelRecords,
		(_params, principal, _admitted, self) => {
			if (principal?.kind !== "person") throw forbidden("仅站长可用");
			const runtime = self.registry(ServerRuntime);
			return {
				read: ({ botId, projectId, root }, ctx) =>
					readChannel(runtime.value, { owner: principal.person, botId, projectId, root }, ctx.abortSignal),
			};
		},
		{ admit: admitOwner, untraced: true },
	);
}
