import { type ChildProcess, fork, spawn } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import {
	existsSync,
	mkdirSync,
	readdirSync,
	readFileSync,
	realpathSync,
	renameSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { basename, join, relative, resolve } from "node:path";
import {
	allow,
	type Context,
	callerKeyOf,
	constant,
	contribute,
	defineFacet,
	deny,
	forbidden,
	type NativeWatchable,
	NO_THING,
	type PersonId,
	type SessionId,
	ShareList,
	sessionOf,
	until,
	type WorkspaceId,
	withAbortSignal,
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
import { DispatchInput, type DispatchProof, ProjectDispatch } from "./dispatch.ts";
import { installedLoop } from "./listener.ts";
import { supervise, workerOptions } from "./loop.ts";
import { manage } from "./memory.ts";
import { facetReceipt, pageReceipt, type SwitchState, switching } from "./receipt.ts";
import { approved, register } from "./register.ts";
import { release } from "./release.ts";

import { ChatMeter, type ChatSample, chatBinding, TaskFiles } from "./task-contract.ts";
import { IdleRooms, roomOperation } from "./task-rooms.ts";
import type { ProjectCall, RoomRequest, RoomResult } from "./task-wire.ts";
import { prepareChatModel, verifyProjectBot } from "./wake.ts";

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
function readSwitch(base: string): SwitchState {
	return JSON.parse(readFileSync(join(base, "state.json"), "utf8"));
}
// What `scripts/release.mjs` waits for after a switch. See receipt.ts for who may write it.
function writeReady(base: string, activation: string) {
	writeFileSync(join(base, "ready.json"), JSON.stringify({ activation, version: release.version }));
}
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
		// A usage receipt cannot run tools. A paused or failed request may still have incurred a charge.
		// The coordinator checks the live session, worker and round again before recording any facts.
		if (tool.op !== "usage") await roomOperation(this.runtime, job, this.abort.signal, true);
		if (this.jobs.get(session) !== job || this.child !== child) throw forbidden("本轮已结束");
		return this.request(child, { session, round, tool });
	}
	async recordChat(session: SessionId, { entry, ...message }: ChatSample) {
		const binding = chatBinding(join(this.data, "roamblocks"), session);
		if (!binding) throw forbidden("工程会话绑定已变化");
		const { owner, role, projectId, botId } = binding;
		const chat = {
			callId: `pi:${projectId}:${role}:${session}#${entry}`,
			projectId,
			role,
			botId,
			sessionId: session,
			message,
		};
		// Durable handoff before IPC. A lost acknowledgement replays the exact same callId.
		const folder = this.receipts;
		mkdirSync(folder, { recursive: true, mode: 0o700 });
		if (realpathSync(folder) !== folder) throw forbidden("无法保存用量");
		const file = join(folder, createHash("sha256").update(chat.callId).digest("hex") + ".json");
		const body = JSON.stringify({ owner, chat });
		if (!existsSync(file)) {
			const tmp = join(folder, randomUUID() + ".tmp");
			writeFileSync(tmp, body, { flag: "wx", mode: 0o600, flush: true });
			renameSync(tmp, file);
		} else if (realpathSync(file) !== file || readFileSync(file, "utf8") !== body) throw forbidden("用量回执冲突");
		this.flushReceipts();
		return true;
	}
	private get receipts() {
		return join(this.data, "roamblocks", "pending-usage");
	}
	private retry?: ReturnType<typeof setTimeout>;
	private draining = false;
	private stopped = false;
	private flushReceipts() {
		if (this.stopped || this.draining || this.retry || !existsSync(this.receipts)) return;
		this.draining = true;
		const flush = async () => {
			if (realpathSync(this.receipts) !== this.receipts) return;
			for (const name of readdirSync(this.receipts)) {
				if (this.stopped || !/^[a-f0-9]{64}\.json$/.test(name)) continue;
				const file = join(this.receipts, name);
				try {
					if (realpathSync(file) !== file) continue;
					const { owner, chat } = JSON.parse(readFileSync(file, "utf8"));
					if (createHash("sha256").update(chat.callId).digest("hex") + ".json" !== name) continue;
					if (!this.child?.connected) this.start();
					if (!this.child?.connected) break;
					if ((await this.request(this.child, { owner, chat })) === "ok") unlinkSync(file);
				} catch {
					/* Keep the receipt until UsageStore confirms the same call. */
				}
			}
		};
		void flush()
			.catch(() => {})
			.finally(() => {
				this.draining = false;
				if (!this.stopped) {
					this.retry = setTimeout(() => {
						this.retry = undefined;
						this.flushReceipts();
					}, 1500);
					this.retry.unref();
				}
			});
	}
	private request(child: ChildProcess, packet: object) {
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
			child.send({ seq, ...packet }, (e) => {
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
		this.flushReceipts();
	}
	start() {
		const entry = join(this.base, release.version, "coordinator", "host.ts");
		if (!existsSync(entry) || !existsSync(join(this.data, "roamblocks", "config.json"))) return;
		const child = fork(entry, [this.data], workerOptions);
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
				handshake,
			}: {
				seq: number;
				error?: boolean;
				view: View | TreeReply;
				room?: RoomRequest;
				id: number;
				output?: string;
				handshake?: string;
			}) => {
				if (this.child !== child) return;
				if (room) {
					void this.handle(child, id, room);
					return;
				}
				if (this.tools.has(seq)) {
					this.tools.get(seq)?.(handshake ?? output);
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
		this.handshake();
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
		const state = readSwitch(this.base);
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
		const confirmed = pageReceipt(readSwitch(this.base), release.version, activation);
		if (confirmed) writeReady(this.base, confirmed);
	}
	// A build that ships no page has nobody else to report its load. Reaching here means the host built and
	// started this release's server facet; `start()` forked this release's own coordinator program, and the receipt
	// waits for that child to answer with the version it was built as. A fork alone proves nothing: a child that
	// dies, hangs or belongs to another version leaves the switch without a receipt and it reverts on its own.
	private handshake() {
		const child = this.child;
		if (!child?.connected) return;
		if (!switching(readSwitch(this.base), release.version)) return;
		const seq = ++this.seq;
		const drop = () => {
			clearTimeout(timer);
			this.tools.delete(seq);
		};
		const timer = setTimeout(drop, 20000);
		timer.unref();
		this.tools.set(seq, (answer) => {
			clearTimeout(timer);
			const confirmed = facetReceipt(readSwitch(this.base), release.version, answer);
			if (confirmed) writeReady(this.base, confirmed);
		});
		child.send({ seq, handshake: true }, (e) => {
			if (e) drop();
		});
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
		this.stopped = true;
		clearTimeout(this.retry);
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

// A fixed installed program with one IPC conversation. No command line, environment or path comes from the tool.
async function projectTool(runtime: ServerRuntime, session: SessionId, nonce: string, ctx: Context) {
	const timeout = AbortSignal.timeout(35_000);
	const revoked = new AbortController();
	const signal = AbortSignal.any([timeout, revoked.signal, ...(ctx.abortSignal ? [ctx.abortSignal] : [])]);
	return runtime.host.root(
		async (root) => {
			const source = await root.get(DispatchInput, { session });
			const proof = await source.verify({ nonce }, root);
			if (proof.botId !== session || (proof.op === "dispatch") !== !!proof.order) throw forbidden("身份不符");
			const callerKey = callerKeyOf({ kind: "person", person: proof.owner as PersonId });
			const access = await root.get(SessionAccess, { session, callerKey });
			const answer = await until(access.answer, (v) => v !== undefined, root);
			if (!answer) throw forbidden("会话不可用");
			const agent = await root.get(AgentKind.contract, { workspace: session, thing: answer.agentThing });
			// Creating a task session can republish access rows. Cancel on lost authority, not on a refresh.
			async function guard<T>(source: NativeWatchable<T>, valid: (value: T) => boolean) {
				const watch = await source.watch(root);
				if (!valid(watch.value)) throw forbidden("主对话或授权已变化");
				watch.start(async (event) => {
					if (event.kind === "failed" || !valid(event.value)) revoked.abort();
				});
				void watch.closed.then(() => {
					if (!root.abortSignal?.aborted) revoked.abort();
				});
			}
			await guard(agent.main, (main) => main === proof.conversation);
			await guard(access.answer, (v) => v?.agentThing === answer.agentThing && v.ticks.includes("send"));
			await guard((await root.get(OwnerAccess, { callerKey })).owner, Boolean);
			for (const thing of [NO_THING, answer.agentThing]) {
				const share = await root.get(ShareList, { workspace: session, thing });
				await guard(
					share.list,
					({ rows }) =>
						rows.some(({ owner, party }) => owner && party.kind === "person" && party.person === proof.owner) &&
						rows.every(({ party }) =>
							party.kind === "person"
								? party.person === proof.owner
								: party.kind === "agent" && party.session === session,
						),
				);
			}
			const device = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value;
			const settings = await agent.settings.watch(root);
			const authorize = async () => {
				await verifyProjectBot(runtime, proof, signal);
				const current = await source.verify({ nonce }, root);
				signal.throwIfAborted();
				if (
					JSON.stringify(proof) !== JSON.stringify(current) ||
					!device ||
					(
						settings.value.rows.find((row) => row.conversation === proof.conversation)?.location ??
						agent.location.value
					)?.machine !== device ||
					agent.main.value !== proof.conversation ||
					access.answer.value?.agentThing !== answer.agentThing ||
					!access.answer.value.ticks.includes("send")
				)
					throw forbidden("主对话或授权已变化");
			};
			await authorize();
			const result = await installedTool(runtime.dataDir, proof, authorize, signal);
			await authorize();
			toolDirectory(runtime.dataDir);
			return result;
		},
		withAbortSignal(signal, ctx),
	);
}

function toolDirectory(data: string) {
	try {
		const { dir, problem } = installedLoop(data);
		if (!problem) return dir;
	} catch {
		// Do not expose local paths or manifest contents to the caller.
	}
	throw forbidden("正式安装版本不可用");
}

function installedTool(data: string, proof: DispatchProof, authorize: () => Promise<void>, signal: AbortSignal) {
	const local = resolve(data, "..");
	const cwd = toolDirectory(data);
	const child = fork(join(cwd, "dispatch.mjs"), ["project-tool"], {
		...workerOptions,
		execPath: join(local, "node26", process.platform === "win32" ? "node.exe" : "node"),
		cwd,
		env: { SystemRoot: process.env.SystemRoot },
		signal,
	});
	return new Promise<string>((resolve, reject) => {
		let stage: "ready" | "verify" | "checking" | "result" | "done" = "ready";
		const fail = () => {
			if (stage === "done") return;
			stage = "done";
			if (child.connected) child.kill();
			reject(forbidden("监听回执未确认"));
		};
		const send = (payload: DispatchProof | "confirm") => {
			if (toolDirectory(data) !== cwd) return fail();
			child.send(payload, (error) => {
				if (error) fail();
			});
		};
		child.once("error", fail);
		child.once("close", fail);
		child.once("disconnect", fail);
		child.on("message", async (message: unknown) => {
			try {
				if (stage === "ready" && message === "ready") {
					stage = "verify";
					send(proof);
				} else if (stage === "verify" && message === "verify") {
					stage = "checking";
					await authorize();
					signal.throwIfAborted();
					stage = "result";
					send("confirm");
				} else if (
					stage === "result" &&
					toolDirectory(data) === cwd &&
					message &&
					typeof message === "object" &&
					"answer" in message &&
					typeof message.answer === "string" &&
					message.answer.length <= 8192
				) {
					stage = "done";
					resolve(message.answer);
					// The child waits for this acknowledgement so exit cannot overtake its reply on Windows.
					if (child.connected) child.disconnect();
				} else fail();
			} catch {
				fail();
			}
		});
	});
}

export default defineFacet((host) => {
	let bridge: Bridge | undefined;
	host.serve(
		ProjectDispatch,
		({ session }, _principal, _admitted, self) => {
			const runtime = self.registry(ServerRuntime);
			return {
				invoke: async ({ nonce }, ctx) => {
					if (!bridge || bridge.info().installing) throw forbidden("协调服务不可用");
					return projectTool(runtime.value, session, nonce, ctx);
				},
			};
		},
		{
			admit: ({ session }, principal) =>
				constant(principal.kind === "worker" && principal.session === session ? allow({}) : deny("仅限本会话")),
		},
	);
	host.serve(
		ChatMeter,
		({ session }, _principal, _admitted, self) => {
			const runtime = self.registry(ServerRuntime);
			return {
				prepare: async (_, ctx) => {
					const binding = chatBinding(join(runtime.value.dataDir, "roamblocks"), session);
					if (!binding) throw forbidden("仅限工程会话");
					const desired = await prepareChatModel(runtime.value, binding, ctx.abortSignal);
					if (!desired) throw forbidden("请核对工程会话模型配置");
					return { provider: desired.provider, model: desired.model, thinking: desired.thinking ?? "off" };
				},
				record: async (sample) => {
					if (!bridge) throw forbidden("协调服务不可用");
					return bridge.recordChat(session, sample);
				},
			};
		},
		{
			admit: ({ session }, principal) =>
				constant(principal.kind === "worker" && principal.session === session ? allow({}) : deny("仅限本会话")),
		},
	);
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
