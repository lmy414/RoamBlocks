// 隔离 Pi 实例内的归档配套（#33）：只提供一条本机命令，供 `scripts/isolated-retire.mjs` 经官方数据目录通道调用。
//
// 依据（固定 Pi Roam 1.11.0，基线 12f0e1a）：
// - `ServerCommands`（`@earendil-works/pi-roam/v1/server`）：`pi-roam` 经 `server.sock` 调用的命令注册表，
//   `dist/src/server.js` 的 `answer()` 按名字取第一条贡献并执行，返回 `{ kind: "answer", value }`。
// - 归档与核验沿用本仓库 `plugins/roamblocks-home/task-rooms.ts` 的 `roomOperation`：
//   父工作区 `Workspace` 的 `move` 刻度 `archiveWorkspace`、`Things.archivedOf` 复核、`SessionPresence.count`
//   无人查看、`AgentKind` 的 `location`/`settings`/`conversations`、`SessionAccess` 与 `ShareList` 的独占核验。
// - 空闲另用官方 `SessionControl.answer`（会话工作进程在线时）与 `AgentKind.conversations` 的运行状态。
//
// 边界：只读会话身份与运行状态，只在核验通过后归档一个会话工作区；不写 Pi 数据库、不改会话内容、
// 不启动或停止任何会话、不读聊天正文。返回只有结论与原因，不含路径、标识或会话内容。
import { realpathSync } from "node:fs";
import {
	callerKeyOf,
	type Context,
	contribute,
	defineFacet,
	type JsonValue,
	NO_THING,
	type PersonId,
	sessionOf,
	ShareList,
	ThingsList,
	until,
	withAbortSignal,
	withTicks,
	Workspace,
	type WorkspaceId,
} from "@earendil-works/pi-roam/v1";
import { type MachineId, ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import {
	OneThing,
	OwnerAccess,
	ServerCommands,
	ServerRuntime,
	SessionAccess,
	Things,
} from "@earendil-works/pi-roam/v1/server";
import {
	AgentKind,
	ROOT_MAIN,
	SessionControl,
	SessionPresence,
	SessionWorkspace,
} from "@earendil-works/pi-roam/v1/sessions";
import { ARCHIVE_COMMAND, archivePlugin } from "./plugin.ts";

/** 一次命令的上限：与本机回收脚本的等待时间相称，超时即按未确认处理。 */
const TIMEOUT_MS = 30_000;
/** 询问会话工作进程的上限：工作进程未启动或已退出时不能等满整条命令。 */
const WORKER_MS = 5_000;
const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
const CONTROL = /[\u0000-\u001f\u007f]/;

type Input = { op: "inspect" | "archive"; session: string; folder: string };
type Answer =
	| { kind: "ok"; op: string; archived: boolean; already: boolean; viewing: number; busy: boolean; worker: boolean }
	| { kind: "blocked"; reason: string };

const blocked = (reason: string): Answer => ({ kind: "blocked", reason });

function parse(args: JsonValue | undefined): Input | null {
	if (typeof args !== "object" || args === null || Array.isArray(args)) return null;
	const { op, session, folder } = args as Record<string, unknown>;
	if (op !== "inspect" && op !== "archive") return null;
	if (typeof session !== "string" || !UUID.test(session)) return null;
	if (typeof folder !== "string" || folder.length === 0 || folder.length > 4096 || CONTROL.test(folder)) return null;
	if (!/^(?:[A-Za-z]:[\\/]|\/)/.test(folder)) return null;
	return { op, session, folder };
}

/** 目录的规范形式：能解析真实路径就解析（别名、目录联接、大小写），否则只去掉末尾分隔符。 */
function canonical(value: string) {
	let real = value;
	try {
		real = realpathSync(value);
	} catch {
		real = value;
	}
	const clean = real.replace(/[\\/]+$/, "");
	return process.platform === "win32" ? clean.toLowerCase() : clean;
}

/** 位置是否正好是本机上这个目录；子目录、上级目录和别的目录都不是。 */
function sameFolder(
	location: { machine: MachineId; folder: string } | null | undefined,
	machine: MachineId,
	folder: string,
) {
	if (!location || location.machine !== machine) return false;
	return canonical(location.folder) === canonical(folder);
}

/**
 * 询问会话工作进程是否空闲：工作进程在线且空闲返回 true，在线但仍在工作返回 false，
 * 不可达（未启动、已退出或超时）返回 null，由服务端观察到的运行状态决定。
 */
async function workerIdle(runtime: ServerRuntime, session: ReturnType<typeof sessionOf>, context: Context) {
	try {
		return await runtime.host.root(
			async (root) => {
				const control = await root.get(SessionControl, { session });
				return (await control.answer({}, root)).state === "idle";
			},
			withAbortSignal(AbortSignal.timeout(WORKER_MS), context),
		);
	} catch {
		return null;
	}
}

async function operate(runtime: ServerRuntime, input: Input, context: Context): Promise<Answer> {
	const workspace = input.session as WorkspaceId;
	const session = sessionOf(workspace);
	try {
		return await runtime.host.root(
			async (root) => {
				const things = await root.get(Things, {});
				const archivedNow = async () => {
					const [row] = await things.archivedOf({ workspaces: [workspace] }, root);
					return row?.workspace === workspace && row.archived === true;
				};
				// 已归档的会话重试时直接成立：归档不可撤销，重复调用只确认结果。
				if (await archivedNow())
					return { kind: "ok", op: input.op, archived: true, already: true, viewing: 0, busy: false, worker: false };

				const owner = await things.owner({}, root);
				const callerKey = callerKeyOf({ kind: "person", person: owner as PersonId });
				if (!(await root.get(OwnerAccess, { callerKey })).owner.value) return blocked("授权不可用");
				const machine = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value as MachineId;
				if (!machine) return blocked("本机不可用");

				const here = await root.get(Workspace, { workspace });
				const info = here.info.value;
				if (!info.present || !info.private || info.kind !== SessionWorkspace.name || !info.parent)
					return blocked("会话身份不符");
				const access = await root.get(SessionAccess, { session, callerKey });
				const answer = await until(access.answer, (value) => value !== undefined, root);
				if (!answer?.ticks.includes("send")) return blocked("没有访问权");

				const agent = await root.get(AgentKind.contract, { workspace, thing: answer.agentThing });
				if (agent.main.value !== ROOT_MAIN) return blocked("会话主对话已变化");
				if (!sameFolder(agent.location.value, machine, input.folder)) return blocked("会话位置与工作树不符");
				const settings = (await agent.settings.watch(root)).value;
				if (settings.rows.some((row) => row.location != null && !sameFolder(row.location, machine, input.folder)))
					return blocked("会话含其他目录的对话");
				const listed = await root.get(ThingsList, { workspace, kind: AgentKind.name, from: "" });
				const agents = (await listed.list.watch(root)).value.rows;
				if (agents.length !== 1 || agents[0].thing !== answer.agentThing) return blocked("会话代理已变化");
				for (const thing of [NO_THING, answer.agentThing]) {
					const share = await root.get(ShareList, { workspace, thing });
					const { rows } = (await share.list.watch(root)).value;
					if (
						!rows.some((row) => row.owner && row.party.kind === "person" && row.party.person === owner) ||
						!rows.every(({ party }) =>
							party.kind === "person" ? party.person === owner : party.kind === "agent" && party.session === session,
						)
					)
						return blocked("会话不再独占");
				}

				const presence = await root.get(SessionPresence, { session });
				const viewing = presence.count.value;
				const busy = (await agent.conversations.watch(root)).value.rows.some((row) => row.run.kind === "busy");
				// 会话工作进程在线时再问一次官方控制接口；不可达时以服务端观察到的运行状态为准。
				const state = await workerIdle(runtime, session, context);
				const worker = state === true;
				if (state === false || busy) return blocked("会话仍在工作");
				if (viewing > 0) return blocked("有人正在查看");
				if (input.op === "inspect")
					return { kind: "ok", op: input.op, archived: false, already: false, viewing, busy, worker };

				const above = await root.get(Workspace, { workspace: info.parent });
				const move = withTicks(above, "move");
				if (!move) return blocked("不能归档");
				await move.archiveWorkspace({ workspace, archived: true }, root);
				if (!(await archivedNow())) return blocked("归档结果未确认");
				return { kind: "ok", op: input.op, archived: true, already: false, viewing, busy, worker };
			},
			withAbortSignal(AbortSignal.timeout(TIMEOUT_MS), context),
		);
	} catch {
		// 会话不存在、已移除或读取失败：一律保留现场，只给原因。
		return blocked("会话不可用");
	}
}

export default defineFacet((host) => {
	contribute(host, archivePlugin.id("command"), (self) => {
		const runtime = self.registry(ServerRuntime);
		self.contribute(ServerCommands, {
			name: ARCHIVE_COMMAND,
			// 命令以站长身份在本机运行（无登录）；参数按不可信输入逐项核对，绝不抛出带路径的异常。
			run: async (context: Context, args?: JsonValue): Promise<JsonValue> => {
				const input = parse(args);
				if (input === null) return blocked("参数不符");
				try {
					return await operate(runtime.value, input, context);
				} catch {
					return blocked("隔离实例内部错误");
				}
			},
		});
	});
});
