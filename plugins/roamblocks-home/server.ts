import { type ChildProcess, fork, spawn } from "node:child_process";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { basename, join, relative, resolve } from "node:path";
import {
	allow,
	type Context,
	constant,
	contribute,
	defineFacet,
	deny,
	forbidden,
	sessionOf,
	until,
	type WorkspaceId,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { type MachineId, ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import {
	callerKey,
	OneThing,
	OwnerAccess,
	ServerRuntime,
	SessionAccess,
	serveSelections,
} from "@earendil-works/pi-roam/v1/server";
import { AgentKind } from "@earendil-works/pi-roam/v1/sessions";
import { serveChannels } from "./channel-server.ts";
import { Bots, type Change, Home, home, Projects, type TreeView, unsafeRollback, type View } from "./contract.ts";
import { readDirectory } from "./directory.ts";
import { supervise } from "./loop.ts";
import { manage } from "./memory.ts";
import { approved, register } from "./register.ts";
import { release } from "./release.ts";

import { TaskFiles } from "./task-contract.ts";
import { IdleRooms, roomOperation } from "./task-rooms.ts";
import type { ProjectCall, RoomRequest, RoomResult } from "./task-wire.ts";

type TreeReply = TreeView & { move?: string };
type Query = {
	op: string;
	botId: string;
	projectId: string;
	id?: string;
	label?: string;
	current?: string;
	occupied: string[];
};
const changing = new Set<string>();
class Bridge {
	private child?: ChildProcess;
	private seq = 0;
	private runtime: ServerRuntime;
	private abort = new AbortController();
	private idle = new IdleRooms();
	private jobs = new Map<string, RoomRequest>();
	private tools = new Map<number, (output?: string) => void>();
	private async handle(child: ChildProcess, id: number, room: RoomRequest) {
		let result: RoomResult | undefined;
		const session = room.op === "run" ? room.session : undefined;
		if (session) {
			this.jobs.set(session, room);
			this.idle.clear(session);
		}
		try {
			result = await roomOperation(this.runtime, room, this.abort.signal, false, this.idle);
			if (result.archived && room.session) this.idle.clear(room.session);
		} catch {
			/* Unknown or revoked assignment. The coordinator retains its checkout. */
		} finally {
			if (session && this.jobs.get(session) === room) {
				this.jobs.delete(session);
				if (child === this.child && child.connected && !this.abort.signal.aborted)
					this.idle.observe(this.runtime, session);
			}
			if (child.connected) child.send({ id, result }, () => {});
		}
	}
	async act(session: string, round: number, tool: ProjectCall) {
		const job = this.jobs.get(session);
		const child = this.child;
		if (!job || job.round !== round || !child?.connected) throw forbidden("本轮任务未授权");
		await roomOperation(this.runtime, job, this.abort.signal, true);
		if (this.jobs.get(session) !== job || this.child !== child) throw forbidden("本轮已结束");
		return new Promise<string>((resolve, reject) => {
			const seq = ++this.seq;
			const timer = setTimeout(() => finish(), 30000);
			const finish = (value?: string) => {
				clearTimeout(timer);
				this.tools.delete(seq);
				if (value !== undefined) resolve(value);
				else reject(forbidden("请核对任务授权和路径"));
			};
			this.tools.set(seq, finish);
			child.send({ seq, session, round, tool }, (e) => {
				if (e) finish();
			});
		});
	}
	private pending = new Map<number, { done: (v: View | TreeReply) => void; fail: () => void }>();
	private data: string;
	private base: string;
	private stop: () => void;
	constructor(runtime: ServerRuntime) {
		this.runtime = runtime;
		const data = runtime.dataDir;
		this.stop = supervise(runtime, () => {
			if (!this.child?.connected) this.start();
			if (this.child?.connected) this.child.send({ resume: true }, () => {});
		});
		this.data = data;
		this.base = resolve(data, "..", "rb-releases");
		this.start();
	}
	start() {
		const entry = join(this.base, release.version, "coordinator", "host.ts");
		if (!existsSync(entry) || !existsSync(join(this.data, "roamblocks", "config.json"))) return;
		const child = fork(entry, [this.data], {
			execArgv: [],
			stdio: ["ignore", "ignore", "ignore", "ipc"],
		});
		this.child = child;
		this.abort.abort();
		this.abort = new AbortController();
		child.on(
			"message",
			({
				seq,
				error,
				view,
				room,
				id,
				output,
			}: {
				seq: number;
				error?: boolean;
				view: View | TreeReply;
				room?: RoomRequest;
				id: number;
				output?: string;
			}) => {
				if (this.child !== child) return;
				if (room) {
					void this.handle(child, id, room);
					return;
				}
				if (this.tools.has(seq)) {
					this.tools.get(seq)?.(output);
					return;
				}
				const p = this.pending.get(seq);
				if (error) p?.fail();
				else p?.done(view);
			},
		);
		const end = () => {
			if (this.child !== child) return;
			this.child = undefined;
			this.abort.abort();
			this.idle.clear();
			this.jobs.clear();
			for (const finish of this.tools.values()) finish();
			for (const p of this.pending.values()) p.fail();
		};
		child.once("exit", end);
		child.once("error", end);
	}
	call(owner: string, root?: string, command?: Change): Promise<View>;
	call(owner: string, root: string, command: undefined, tree: Query): Promise<TreeReply>;
	call(owner: string, root?: string, command?: Change, tree?: Query) {
		if (!this.child?.connected) this.start();
		const child = this.child;
		if (!child?.connected) throw Error("独立 Bunny 尚未就绪");
		return new Promise<View | TreeReply>((resolve, reject) => {
			const seq = ++this.seq;
			const clear = () => {
				clearTimeout(timer);
				this.pending.delete(seq);
			};
			const fail = () => {
				clear();
				reject(Error("总管连接中断或授权已变化"));
			};
			const timer = setTimeout(fail, tree || command?.treeId ? 60000 : 12000);
			this.pending.set(seq, {
				done: (v) => {
					clear();
					resolve(v);
				},
				fail,
			});
			child.send({ seq, owner, root, command, tree }, (e) => {
				if (e) fail();
			});
		});
	}
	info() {
		const f = join(this.base, "state.json");
		const state = JSON.parse(readFileSync(f, "utf8"));
		if (state.current !== release.version && !state.installing) throw Error("版本不匹配");
		return {
			...release,
			previous: state.previous,
			next: state.next,
			upcoming: state.upcoming,
			installing: state.installing,
			activation: state.activation,
			problem: state.problem,
		};
	}
	acknowledge(activation: string) {
		const state = JSON.parse(readFileSync(join(this.base, "state.json"), "utf8"));
		if (state.activation === activation && state.target === release.version)
			writeFileSync(join(this.base, "ready.json"), JSON.stringify({ activation, version: release.version }));
	}
	install(version: string, rollback: boolean) {
		const info = this.info();
		if (info.installing || !version || version !== (rollback ? info.previous : info.next))
			throw forbidden("更新目标已变化");
		const program = join(this.base, release.version, "scripts", "release.mjs");
		// Apply retires this facet. The detached installer owns verification and rollback.
		const p = spawn(
			process.execPath,
			[program, rollback ? "rollback" : "activate", version, "--data", this.data, "--live"],
			{
				stdio: "ignore",
				detached: true,
				windowsHide: true,
			},
		);
		p.unref();
	}
	async close() {
		this.stop();
		this.idle.clear();
		this.abort.abort();
		const child = this.child;
		if (!child || !child.connected) return;
		await new Promise<void>((done) => {
			const timer = setTimeout(() => child.kill(), 3000);
			child.once("exit", () => {
				clearTimeout(timer);
				done();
			});
			child.disconnect();
		});
	}
}

export default defineFacet((host) => {
	let bridge: Bridge | undefined;
	serveSelections(host, [Projects, Bots]);
	serveChannels(host);
	host.serve(
		TaskFiles,
		({ session }) => ({
			act: async ({ round, ...call }) => {
				if (!bridge) throw forbidden("协调服务不可用");
				return bridge.act(session, round, call);
			},
		}),
		{
			admit: ({ session }, principal) =>
				constant(principal.kind === "worker" && principal.session === session ? allow({}) : deny("仅限本会话")),
		},
	);
	contribute(host, home.id("runtime"), (self) => {
		const runtime = self.registry(ServerRuntime);
		self.open(
			async () => {
				bridge = new Bridge(runtime.value);
				return bridge;
			},
			async (current) => {
				if (current === bridge) bridge = undefined;
				await current.close();
			},
		);
	});
	host.serve(
		Home,
		(_params, principal, _admitted, self) => {
			if (principal?.kind !== "person") throw forbidden("仅站长可用");
			const owner = String(principal.person);
			const runtime = self.registry(ServerRuntime);
			async function read(ctx: Context, root?: string, command?: Change) {
				if (!bridge) throw Error("等待总管启动");
				const info = bridge.info();
				if (info.installing && command) throw forbidden("更新期间保留草稿");
				const directory = await readDirectory(runtime.value, owner, ctx);
				let checked = command;
				if (command?.kind === "assign" || command?.kind === "revise") {
					const previous =
						command.kind === "revise"
							? (await bridge.call(owner)).tasks.find((t) => t.id === command.task)
							: undefined;
					// A local RB-001 Bot ID is not a Pi session. Recheck only a contact selected on the original order.
					if (command.kind === "assign" || previous?.usesContact) {
						const { botId, projectId } = previous ?? command;
						const profile = directory.bots.find((b) => b.id === botId && b.face);
						const project = profile?.folders.find((f) => f.project === projectId);
						if (
							!profile?.name ||
							!project ||
							!profile.engineering ||
							project.label !== basename(approved(runtime.value.dataDir))
						)
							throw forbidden("请核对 Bot 和项目");
						checked = Object.assign(
							{ ...command },
							{
								target: {
									id: project.project,
									name: project.label,
									bot: {
										id: profile.id,
										name: profile.name,
										note: profile.note,
									},
								},
							},
						);
					}
				}
				const view = await bridge.call(owner, root, checked);
				const errors = await runtime.value.plugins.pageErrors({ advance: () => {}, end: () => {} }, ctx);
				errors?.detach();
				const since =
					JSON.parse(readFileSync(join(runtime.value.dataDir, "..", "rb-releases", "state.json"), "utf8"))
						.startedAt ?? 0;
				return {
					...view,
					...info,
					directory,
					folder: basename(approved(runtime.value.dataDir)),
					errors: errors?.value.errors.filter((e) => e.last >= since).length ?? 0,
				};
			}
			return {
				read: (_args, ctx) => read(ctx),
				memory: async (input, ctx) => {
					const view = await read(ctx);
					const { root, kind, scope, ...action } = input;
					const bots = view.directory.bots;
					const allowed = bots
						.filter((b) => b.folders.length === 1 && b.folders[0]?.project === scope)
						.flatMap((b) => [b.id, ...(b.engineering ? ["worker:" + b.id] : [])]);
					if (
						root !== view.root ||
						view.installing ||
						(kind !== "bunny" && view.directory.invalid) ||
						(kind === "bunny"
							? scope !== root
							: kind === "bot"
								? !bots.some((b) => b.id === scope)
								: !allowed.length)
					)
						throw forbidden("记忆范围已变化");
					return manage(join(runtime.value.dataDir, "roamblocks"), owner, { kind, id: scope }, action, allowed);
				},
				tree: async (input, ctx) => {
					const { botId, projectId, op } = input;
					if (changing.has(botId)) return { rows: [], problem: "正在切换工作树，请稍后刷新。" };
					changing.add(botId);
					try {
						const current = await read(ctx);
						const profile = current.directory.bots.find((b) => b.id === botId);
						if (
							!bridge ||
							current.installing ||
							current.root !== input.root ||
							!profile?.engineering ||
							!profile.folders.some((f) => f.project === projectId)
						)
							throw forbidden("项目授权已变化");
						const session = sessionOf(botId as WorkspaceId);
						const access = await ctx.get(SessionAccess, { session, callerKey: callerKey(principal) });
						const answer = await until(access.answer, (v) => v !== undefined, ctx);
						if (!answer) throw forbidden("会话不可用");
						const agent = await ctx.get(AgentKind.contract, { workspace: session, thing: answer.agentThing });
						const configure = withTicks(agent, "configure");
						const machine = await runtime.value.host.root(
							async (r) => (await r.get(OneThing, { kind: ThisDevice.name })).thing.value,
							ctx,
						);
						if (!configure || !machine) throw forbidden("不能调整会话目录");
						const main = await until(agent.main, (key) => key !== null, ctx);
						if (!main) throw forbidden("会话暂不可用");
						const settings = await agent.settings.watch(ctx);
						const runs = await agent.conversations.watch(ctx);
						const location = () =>
							settings.value.rows.find((r) => r.conversation === main)?.location ?? agent.location.value;
						const before = location();
						const local = before?.machine === machine ? before.folder : undefined;
						const busy = () => runs.value.rows.some((r) => r.run.kind === "busy");
						const occupied = [...settings.value.rows, ...runs.value.rows].flatMap((r) =>
							r.conversation !== main && r.location?.machine === machine ? [r.location.folder] : [],
						);
						const scratch = local && basename(local) === botId && basename(resolve(local, "..")) === "scratch";
						const operation = op === "ensure" && (!scratch || busy()) ? "list" : op;
						if (operation !== "list" && busy())
							return { rows: [], problem: "Bot 正在工作，结束后可切换工作树。" };
						const { move, ...view } = await bridge.call(owner, input.root, undefined, {
							botId,
							projectId,
							op: operation,
							id: input.id,
							label: input.label,
							current: local,
							occupied,
						});
						if (move) {
							if (
								agent.main.value !== main ||
								busy() ||
								location()?.folder !== before?.folder ||
								location()?.machine !== before?.machine ||
								bridge.info().installing
							)
								return { rows: [], problem: "会话已变化。工作树保留，刷新后可重新选择。" };
							const placed = await configure.moveLocation(
								{ conversation: main, location: { machine: machine as MachineId, folder: move } },
								ctx,
							);
							if (!placed || placed.machine !== machine || relative(move, placed.folder))
								throw forbidden("工作目录不匹配");
						}
						return view;
					} finally {
						changing.delete(botId);
					}
				},
				create: async (input, ctx) => {
					const current = await read(ctx);
					if (current.installing || current.root !== input.root || current.directory.invalid)
						throw forbidden("请刷新后重试");
					return register(runtime.value, principal.person, ctx, input);
				},
				send: ({ root, command }, ctx) => read(ctx, root, command),
				ready: async ({ root, version, activation }, ctx) => {
					const current = await read(ctx);
					if (!bridge || current.root !== root || release.version !== version || current.errors)
						throw forbidden("页面未通过加载核验");
					bridge.acknowledge(activation);
					return null;
				},
				install: async ({ root, version, rollback }, ctx) => {
					const current = await read(ctx);
					if (
						!bridge ||
						current.root !== root ||
						(rollback && unsafeRollback(current)) ||
						changing.size ||
						current.busy ||
						current.tasks.some((t) => ["queued", "running", "pending"].includes(t.state))
					)
						throw forbidden("请等本轮处理完");
					bridge.install(version, rollback);
					return null;
				},
			};
		},
		{
			admit: (_p, principal, self) => {
				if (principal.kind !== "person") return constant(deny("仅站长可用"));
				const owner = self.get(OwnerAccess, {
					callerKey: callerKey(principal),
				}).owner;
				return self.derive([owner], ([yes]) => (yes ? allow({}) : deny("仅站长可用")));
			},
		},
	);
});
