import { existsSync, mkdirSync, readFileSync, realpathSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import {
	BACKGROUND_CONTEXT,
	callerKeyOf,
	NO_THING,
	type PersonId,
	ShareList,
	sessionOf,
	ThingsList,
	until,
	Workspace,
	type WorkspaceId,
	withAbortSignal,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { type MachineId, ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import type { ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import { SessionModels } from "@earendil-works/pi-roam/v1/providers";
import {
	makeWorkspace,
	OneThing,
	OwnerAccess,
	type ServerRuntime,
	SessionAccess,
	Things,
} from "@earendil-works/pi-roam/v1/server";
import { AgentKind, ROOT_MAIN, SessionPresence, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { readDirectory } from "./directory.ts";
import { isLocalModelEndpoint, supportedThinkingLevels } from "./roles.ts";
import { TaskControl } from "./task-contract.ts";
import {
	type Assignment,
	checkedExecutorModel,
	type ExecutorModel,
	type ExecutorOffer,
	executionEstimate,
	executionGrant,
	originalRoom,
	pausedReason,
	type RoomRequest,
	type RoomResult,
	sameRoom,
} from "./task-wire.ts";
import { verifyProjectBot } from "./wake.ts";

// Pi Roam 1.11.0 SessionModels.definition may override a provider endpoint per model. This is the
// executor's pinned choice, never the listener's role or a config directory derived from its checkout.
export async function checkedRoomModel(
	choice: ExecutorModel,
	rows: ExecutorOffer[],
	lookup: (ref: Pick<ModelChoice, "provider" | "model">) => Promise<unknown>,
): Promise<ModelChoice> {
	const selected = checkedExecutorModel(choice, rows);
	if (!choice.providerId || !selected.thinking) throw Error("执行模型未核准");
	const ref = {
		provider: choice.providerId as ModelChoice["provider"],
		model: selected.model as ModelChoice["model"],
	};
	const def = (await lookup(ref)) as {
		id: string;
		contextWindow?: number;
		cost?: ExecutorOffer["models"][number]["cost"];
		api: string;
		baseUrl: string;
		reasoning: boolean;
		thinkingLevelMap?: unknown;
	};
	if (
		def?.id !== ref.model ||
		choice.estimate !== selected.estimate ||
		choice.estimate !== executionEstimate(def) ||
		!isLocalModelEndpoint(def.baseUrl) ||
		!["openai-completions", "openai-responses"].includes(def.api) ||
		!supportedThinkingLevels(def.reasoning === true, def.thinkingLevelMap).includes(selected.thinking)
	)
		throw Error("执行模型或推理档位不可用");
	return { ...ref, thinking: selected.thinking };
}

// Keep only a timestamp and a scoped subscription while the task is cooling down.
// A viewer who comes and goes between sweeps still resets the entire idle window.
export class IdleRooms {
	private watching = new Map<string, { stop: AbortController; since: number }>();
	clear(session?: string) {
		for (const [id, watch] of this.watching)
			if (!session || session === id) {
				this.watching.delete(id);
				watch.stop.abort();
			}
	}
	observe(runtime: ServerRuntime, id: string) {
		const session = sessionOf(id as WorkspaceId);
		const previous = this.watching.get(id);
		if (previous) return previous;
		const entry = { stop: new AbortController(), since: Infinity };
		this.watching.set(id, entry);
		const ctx = withAbortSignal(entry.stop.signal, BACKGROUND_CONTEXT);
		void runtime.host
			.root(async (root) => {
				const presence = await root.get(SessionPresence, { session });
				const control = await root.get(TaskControl, { session });
				const people = await presence.count.watch(root);
				const work = await control.busy.watch(root);
				let viewing = !!people.value,
					busy = work.value;
				const update = () => {
					entry.since = viewing || busy ? Infinity : Date.now();
				};
				update();
				people.start(async (change) => {
					viewing = change.kind === "failed" || !!change.value;
					update();
				});
				work.start(async (change) => {
					busy = change.kind === "failed" || change.value;
					update();
				});
				await Promise.race([people.closed, work.closed]);
				entry.since = Infinity;
			}, ctx)
			.catch(() => {})
			.finally(() => {
				if (this.watching.get(id) === entry) this.clear(id);
			});
		return entry;
	}
}

// Session ids are assigned by Pi. Persist the returned id before making the session visible or submitting anything.
// A restart in the uncertain creation window must not create a second session or claim one by its display name.
export async function roomOperation(
	runtime: ServerRuntime,
	job: Omit<RoomRequest, "op"> & { op: RoomRequest["op"] | "view" | "evidence" },
	stop: AbortSignal,
	tool = false,
	idle?: IdleRooms,
): Promise<RoomResult> {
	const signal = job.op === "run" && !tool ? stop : AbortSignal.any([stop, AbortSignal.timeout(50000)]);
	const ctx = withAbortSignal(signal, BACKGROUND_CONTEXT);
	const { owner, project, bot, worker, round, folder, issue, op } = job;
	const dir = join(runtime.dataDir, "roamblocks");
	const bindings = join(dir, "task-sessions");
	const person = owner as PersonId;
	const parent = project as WorkspaceId;
	const callerKey = callerKeyOf({ kind: "person", person });
	const read = (name: string) => JSON.parse(readFileSync(join(dir, name + ".json"), "utf8"));
	const requireActive = () => {
		signal.throwIfAborted();
		if (read("owner").owner !== owner) throw Error("授权已变化");
		if (op === "view") return;
		const grant = executionGrant(dir, owner, project, bot, {
			...job,
			executingRound: ["create", "recover", "offers", "run"].includes(op) ? round : undefined,
		});
		// A late answer can only be read back from the original live session. Never restore, run or move it.
		if (op === "evidence") {
			if (!tool || grant !== "paused") throw Error("无法核对暂停状态");
			return;
		}
		if (grant === "paused" || grant === "invalid" || (job.automated && grant !== "enabled"))
			throw Error("项目已暂停或授权已变化");
	};
	requireActive();
	const directory = await readDirectory(runtime, owner, ctx);
	if (!directory.bots.some((b) => b.id === bot && b.engineering && b.folders.some((f) => f.project === parent)))
		throw Error("项目已变化");
	const requested = job.session;
	if (requested && directory.bots.some((b) => b.id === requested || b.sessions.includes(requested as WorkspaceId)))
		throw Error("任务会话已绑定联系人");
	if (job.automated && op !== "archive" && op !== "check" && op !== "evidence")
		await verifyProjectBot(runtime, { owner, botId: bot, projectId: project }, signal);
	return runtime.host.root(async (root) => {
		if (!(await root.get(OwnerAccess, { callerKey })).owner.value) throw Error("站长授权已变化");
		const things = await root.get(Things, {});
		const machine = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value as MachineId;
		if (!machine) throw Error("本机不可用");
		requireActive();
		if (op === "create" || op === "recover") {
			if (op === "create") mkdirSync(bindings, { recursive: true });
			const original = originalRoom(bindings, { ...job, op });
			if (original) return { session: original };
			const intent = join(bindings, worker + ".creating");
			// SessionWorkspace.input.model accepts null. Wait for Pi to assign a real session id before
			// resolving a session override. Creating this private room never submits a model request.
			let initial: ModelChoice | null = null;
			if (!job.deferModel) {
				const config = read("config");
				const offered = await root.get(SessionModels, { workspace: parent, agents: "new" });
				await until(offered.complete, Boolean, root);
				if (!offered.list) throw Error("本机模型不可用");
				const choices = (await offered.list({}, root)).filter(
					(p) => p.name === config.provider && p.models.some((m) => m.model === config.model),
				);
				const model = choices[0]?.models.find((m) => m.model === config.model);
				if (choices.length !== 1 || !model) throw Error("模型已变化");
				initial = { provider: choices[0].provider, model: model.model, thinking: model.reasoning ? "max" : "off" };
			}
			requireActive();
			writeFileSync(intent, job.task, { flag: "wx", mode: 0o600, flush: true });
			const { workspace: session } = await makeWorkspace(
				things,
				SessionWorkspace,
				{
					workspace: parent,
					name: "开发任务 #" + issue + " · " + job.task.slice(0, 8),
					by: { kind: "person", person },
					input: {
						shared: false,
						location: { kind: "folder", location: { machine, folder } },
						model: initial,
					},
				},
				root,
			);
			const row: Assignment = {
				session,
				task: job.task,
				owner,
				project,
				worker,
				bot,
				round,
				folder,
				automated: job.automated,
				assignment: job.assignment,
				issue,
			};
			writeFileSync(join(bindings, session + ".json"), JSON.stringify(row), {
				flag: "wx",
				mode: 0o600,
				flush: true,
			});
			// Keep the creation receipt even if authority changed while Pi was creating the room.
			requireActive();
			return { session };
		}
		if (!job.session || !/^[a-f0-9-]{36}$/.test(job.session) || bot === job.session) throw Error("任务身份缺失");
		const session = sessionOf(job.session as WorkspaceId);
		const file = join(bindings, session + ".json");
		if (!existsSync(file) || realpathSync(file) !== file) throw Error("会话绑定丢失");
		const record = JSON.parse(readFileSync(file, "utf8")) as Assignment;
		// navigation-server.ts at 55e24491 supplies identities only for a read-only view.
		const expected = op === "view" ? { ...job, assignment: record.assignment } : job;
		if (!sameRoom(record, expected) || record.session !== session) throw Error("会话绑定不匹配");
		const above = await root.get(Workspace, { workspace: parent });
		const move = withTicks(above, "move");
		const archived = async () => {
			const [row] = await things.archivedOf({ workspaces: [session] }, root);
			if (!row || row.workspace !== session) throw Error("会话不可用");
			return row.archived;
		};
		// Archived sessions have no live Workspace or SessionAccess. Restore only through the recorded parent.
		const compensation = join(bindings, session + ".restore");
		const clear = () => {
			if (existsSync(compensation) && readFileSync(compensation, "utf8") === String(round)) rmSync(compensation);
		};
		// A new round can fail before reaching run. Its cleanup must also inherit any older restore.
		if ((op === "run" || op === "archive") && !tool && existsSync(compensation)) {
			const previous = Number(readFileSync(compensation, "utf8"));
			if (!Number.isSafeInteger(previous) || previous < 1 || previous > round) throw Error("恢复轮次不匹配");
			if (previous < round) {
				requireActive();
				const next = compensation + ".next";
				writeFileSync(next, String(round), { mode: 0o600 });
				renameSync(next, compensation);
			}
		}
		const restoring = await archived();
		// Pi Roam 1.11.0 providers/contract.ts SessionModels.list. Archived rooms lack a live agent.
		// List project offers without restoring. Run always revalidates the selected model on the actual session.
		const listOffers = async (currentModel?: ExecutorModel) => {
			const offers = await root.get(SessionModels, {
				workspace: restoring ? parent : session,
				agents: restoring ? "new" : "own",
			});
			await until(offers.complete, Boolean, root);
			if (!offers.list) throw Error("执行模型不可用");
			const rows = await offers.list({}, root);
			requireActive();
			return { session, offers: rows, currentModel };
		};
		if (restoring) {
			if (op === "offers") {
				if (!job.restore) throw Error("原会话不可用");
				return listOffers();
			}
			if (op === "check" || op === "archive") {
				requireActive();
				clear();
				return { archived: true };
			}
			if (op === "view" || !move || tool || !job.restore) throw Error("原会话不可用");
			requireActive();
			writeFileSync(compensation, String(round), { mode: 0o600 });
			await move.archiveWorkspace({ workspace: session, archived: false }, root);
		}
		if (op === "check") return { archived: false };
		const pending = () => existsSync(compensation) && readFileSync(compensation, "utf8") === String(round);
		// Restore may have succeeded even if the worker was interrupted. Undo only this attempt,
		// on the same private child of the same project, after all work and viewing has ended.
		const undoRestore = async () => {
			if (!move || !pending()) return false;
			const here = await root.get(Workspace, { workspace: session });
			const presence = await root.get(SessionPresence, { session });
			const task = await root.get(TaskControl, { session });
			if (!(await task.idle({ worker }, root))) return false;
			const info = here.info.value;
			if (
				!pending() ||
				presence.count.value ||
				!info.present ||
				!info.private ||
				info.parent !== parent ||
				info.kind !== SessionWorkspace.name
			)
				return false;
			requireActive();
			await move.archiveWorkspace({ workspace: session, archived: true }, root);
			if (!(await archived())) return false;
			clear();
			return true;
		};
		if (op === "archive" && pending()) return { archived: await undoRestore() };
		let confirmed = false;
		try {
			const here = await root.get(Workspace, { workspace: session });
			const info = here.info.value;
			if (!info.present || !info.private || info.parent !== parent || info.kind !== SessionWorkspace.name)
				throw Error("会话已变化");
			const access = await root.get(SessionAccess, { session, callerKey });
			const answer = await until(access.answer, (v) => v !== undefined, root);
			if (!answer?.ticks.includes("send")) throw Error("没有访问权");
			for (const thing of [NO_THING, answer.agentThing]) {
				const share = await root.get(ShareList, { workspace: session, thing });
				const { rows } = (await share.list.watch(root)).value;
				if (
					!rows.some((r) => r.owner && r.party.kind === "person" && r.party.person === person) ||
					!rows.every(({ party: p }) =>
						p.kind === "person" ? p.person === person : p.kind === "agent" && p.session === session,
					)
				)
					throw Error("会话不再独占");
			}
			const agent = await root.get(AgentKind.contract, { workspace: session, thing: answer.agentThing });
			const location = agent.location.value;
			if (location?.machine !== machine || resolve(location.folder) !== folder) throw Error("会话位置已变化");
			// Navigation checks the live session through read-only watches. Never submit, move, restore or wake anything.
			if (op === "view" || op === "evidence" || op === "run" || op === "offers") {
				const agents = await root.get(ThingsList, { workspace: session, kind: AgentKind.name, from: "" });
				const { rows } = (await agents.list.watch(root)).value;
				const settings = (await agent.settings.watch(root)).value;
				if (
					rows.length !== 1 ||
					rows[0].thing !== answer.agentThing ||
					agent.main.value !== ROOT_MAIN ||
					settings.rows.some(
						(r) => r.location && (r.location.machine !== machine || resolve(r.location.folder) !== folder),
					) ||
					!access.answer.value?.ticks.includes("send") ||
					!here.info.value.present ||
					!here.info.value.private ||
					here.info.value.parent !== parent ||
					here.info.value.kind !== SessionWorkspace.name
				)
					throw Error("任务会话已变化");
				if (op === "view" || op === "evidence") {
					requireActive();
					return { session };
				}
				const applied = settings.rows.find((row) => row.conversation === ROOT_MAIN)?.model ?? agent.model.value;
				if (op === "offers") return listOffers(applied ?? undefined);
				if (job.model) {
					// Pi Roam 1.11.0 sessions/contract.ts AgentKind.setModel targets only this conversation.
					const models = await root.get(SessionModels, { workspace: session, agents: "own" });
					await until(models.complete, Boolean, root);
					const lookup = models.definition;
					if (!models.list || !lookup) throw Error("无法核对执行模型");
					const model = await checkedRoomModel(job.model, await models.list({}, root), (ref) => lookup(ref, root));
					if (
						applied?.provider !== model.provider ||
						applied.model !== model.model ||
						applied.thinking !== model.thinking
					) {
						const editor = withTicks(agent, "configure");
						if (tool || !editor || !access.answer.value?.ticks.includes("configure"))
							throw Error("执行模型或配置权限已变化");
						requireActive();
						await editor.setModel({ conversation: ROOT_MAIN, model }, root);
					}
				}
			}
			requireActive();
			if (tool) return { session };
			const control = await root.get(TaskControl, { session });
			if (op === "archive") {
				const presence = await root.get(SessionPresence, { session });
				const observation = idle?.observe(runtime, session);
				if (
					!move ||
					!observation ||
					!(await control.idle({ worker }, root)) ||
					control.busy.value ||
					presence.count.value ||
					observation.stop.signal.aborted
				)
					return { archived: false };
				if (Date.now() - observation.since < 120000)
					return {
						archived: false,
						retryAt: Number.isFinite(observation.since) ? observation.since + 120000 : undefined,
					};
				if (!here.info.value.present || !here.info.value.private || !access.answer.value) throw Error("授权已变化");
				requireActive();
				await move.archiveWorkspace({ workspace: session, archived: true }, root);
				return { archived: await archived() };
			}
			if (!job.input) throw Error("缺少任务");
			requireActive();
			const report = await control.run({ text: job.input, worker, round, budgetAttempt: job.budgetAttempt }, root);
			// A final answer can arrive long after the most recent tool call. Recheck grants before committing the result.
			try {
				await roomOperation(runtime, job, stop, true);
			} catch (error) {
				if (executionGrant(dir, owner, project, bot, job) !== "paused") throw error;
				await roomOperation(runtime, { ...job, op: "evidence" }, stop, true);
				confirmed = true;
				return { session, report: { ...report, failed: true, text: pausedReason + "\n" + report.text } };
			}
			confirmed = true;
			clear();
			return { session, report };
		} finally {
			if (!confirmed && !tool && op === "run" && pending()) await undoRestore();
		}
	}, ctx);
}
