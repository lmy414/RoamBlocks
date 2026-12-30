import { isAbsolute, resolve } from "node:path";
import type { Context, JsonValue } from "@earendil-works/pi-roam/v1";
import type {
	EntryId,
	EntryRecord,
	HookApi,
	NestedToolExecutionResult,
	ToolExecutionApi,
} from "@earendil-works/pi-roam/v1/worker";
import type { Assignment, Queue } from "./queue.ts";

const subagents = "pi__subagents__tools__";
const sendBot = "pi__agent_to_agent__messages__send";
const prefix = "RB-BUNNY/1 ";
const statuses = ["reported", "failed", "stopped", "waiting_approval", "waiting_answer"] as const;
type Status = (typeof statuses)[number];

export class DeliveryUnknown extends Error {
	constructor() {
		super("Pi 未确认派发结果，请核实原生渠道");
		this.name = "DeliveryUnknown";
	}
}

export function replyText(id: string, round: number, status: Status, text: string): string {
	return `${prefix}${id} ${round} ${status}\n${text}`;
}

function messageFor(task: Assignment, session: string | undefined, conversation: number, folder?: string): string {
	const header = replyText(task.id, task.round, "reported", "请替换为实际报告");
	const instruction = task.target
		? `请主动向来信的总管会话回信。普通最终答复不会自动送达。用 Pi Code Mode 执行以下代码，先修改状态和正文。每次来信最多提供一次回信额度，发送失败时请告知站长。\nawait tools.${sendBot}(${JSON.stringify({ session, message: header })})`
		: `请在最终答复中使用以下格式，Pi 会自动送达总管。\n${header}`;
	return [
		`总管会话 ${session ?? "当前会话"}，主对话 ${conversation}。任务 ${task.id}，第 ${task.round} 轮，角色 ${task.role}。`,
		`目标：${task.title}`,
		...(task.reviewOf ? [`请核验任务 ${task.reviewOf} 第 ${task.reviewRound} 轮的结果，逐项给出核验依据。`] : []),
		...(folder ? [`工作范围仅限本任务的工作树 ${folder}。请在该目录内执行委托，禁止修改主仓库和其他工作树。`] : []),
		`本轮委托：${task.content}`,
		`验收标准：\n${task.doneWhen.map((item) => `- ${item}`).join("\n")}`,
		"请核对目标和验收标准，逐项报告结果、证据和未验证项。需要批准或答复时写明具体问题。",
		`报文首行保留任务编号和轮次，状态选一项 ${statuses.join("、")}，换行后写正文。`,
		instruction,
	].join("\n\n");
}

function object(value: JsonValue | undefined) {
	return value && typeof value === "object" && !Array.isArray(value) ? value : undefined;
}

async function invoke(
	task: Assignment,
	api: ToolExecutionApi,
	ctx: Context,
	name: string,
	args: Record<string, JsonValue>,
	purpose = name,
) {
	const key = `bunny:${task.id}:${task.round}:${purpose}`;
	const sending = name === sendBot || name === `${subagents}spawn` || name === `${subagents}send`;
	const unconfirmed = () => (sending ? new DeliveryUnknown() : new Error("Pi 工具未确认操作结果"));
	if (ctx.abortSignal?.aborted) throw new Error("Pi 工具调用已取消");
	let result: NestedToolExecutionResult;
	try {
		result = await api.executeTool(name, args, ctx, { key });
	} catch {
		throw unconfirmed();
	}
	if (result?.isError === true) {
		// A tool_error may also mean that an external send threw after delivery.
		const rejected = ["blocked", "invalid_arguments", "tool_unavailable"];
		if (result.diagnostics?.some((item) => item.severity === "error" && !rejected.includes(item.code ?? ""))) {
			throw unconfirmed();
		}
		throw new Error("Pi 工具拒绝请求");
	}
	const output = object(result?.structuredOutput);
	if (result?.isError !== false || !output) throw unconfirmed();
	const resolved = object(result.details)?.conversation;
	if (task.conversation && resolved !== undefined && resolved !== task.conversation) throw unconfirmed();
	return output;
}

function readOnly(task: Assignment) {
	return task.role === "verifier" || task.role === "explore";
}

function checkTools(task: Assignment, tools: JsonValue | undefined) {
	if (!readOnly(task)) return;
	// Pi keeps code mode and these three subagent tools even with an empty allowlist.
	const allowed = ["read", "codemode", ...["send", "answer", "list"].map((verb) => `${subagents}${verb}`)];
	if (
		!Array.isArray(tools) ||
		!tools.includes("read") ||
		tools.some((tool) => typeof tool !== "string" || !allowed.includes(tool))
	) {
		throw new Error("子代理只读工具授权不符合要求");
	}
}

async function verifyAgent(
	task: Assignment,
	api: ToolExecutionApi,
	ctx: Context,
	action: "send" | "stop" | "resolve",
	folder?: string,
) {
	if (task.target || (!task.conversation && action !== "resolve") || !task.workerName || task.workerName === "main") {
		throw new Error("缺少本任务的临时子代理身份");
	}
	const { agents } = await invoke(task, api, ctx, `${subagents}list`, {}, `verify-${action}`);
	const matches = Array.isArray(agents) ? agents.map(object).filter((row) => row?.name === task.workerName) : [];
	const agent = matches[0];
	if (
		matches.length !== 1 ||
		!agent ||
		agent.archived !== false ||
		typeof agent.conversation !== "string" ||
		!/^[1-9]\d*$/.test(agent.conversation) ||
		(task.conversation !== undefined && agent.conversation !== task.conversation)
	) {
		throw new Error("子代理名称与任务对话不匹配");
	}
	if (folder && object(agent.location)?.folder !== folder) {
		throw new Error("子代理目录与任务工作树不匹配");
	}
	return { conversation: agent.conversation, tools: agent.tools };
}

export async function resolveAgent(task: Assignment, api: ToolExecutionApi, ctx: Context): Promise<string> {
	if (task.status !== "uncertain") throw new Error("仅可核实待确认任务");
	return (await verifyAgent(task, api, ctx, "resolve")).conversation;
}

export async function dispatch(
	task: Assignment,
	api: ToolExecutionApi,
	ctx: Context,
	session?: string,
	folder?: string,
): Promise<{ conversation?: string }> {
	if (task.status !== "dispatching") throw new Error("任务未进入派发状态");
	if (task.worktree) {
		if (
			task.target ||
			!task.repo ||
			!folder ||
			!isAbsolute(folder) ||
			folder.includes("\0") ||
			!folder.isWellFormed() ||
			resolve(folder) === resolve(task.repo)
		) {
			throw new Error("缺少有效的临时子代理工作树目录");
		}
	}
	const location = task.worktree ? folder : undefined;
	const message = messageFor(task, session, api.conversationId, location);
	if (task.target) {
		if (!session || session === task.target) throw new Error("总管会话或目标会话无效");
		const result = await invoke(task, api, ctx, sendBot, { session: task.target, message });
		if (result.as !== "message" && result.as !== "reply") throw new DeliveryUnknown();
		return {};
	}
	if (task.conversation) {
		const agent = await verifyAgent(task, api, ctx, "send", location);
		checkTools(task, agent.tools);
		const result = await invoke(task, api, ctx, `${subagents}send`, { to: task.workerName, message });
		if (result.sent !== true) throw new DeliveryUnknown();
		return { conversation: task.conversation };
	}
	if (task.round !== 1 || !task.workerName || task.workerName === "main") throw new Error("临时子代理身份无效");
	const result = await invoke(task, api, ctx, `${subagents}spawn`, {
		name: task.workerName,
		task: message,
		context: "fresh",
		...(location ? { location: { folder: location } } : {}),
		...(task.model ? { model: task.model } : {}),
		...(readOnly(task) ? { tools: ["read"] } : {}),
	});
	if (
		result.name !== task.workerName ||
		typeof result.conversation !== "string" ||
		!/^[1-9]\d*$/.test(result.conversation) ||
		result.note !== undefined
	) {
		throw new DeliveryUnknown();
	}
	try {
		checkTools(task, result.tools);
	} catch {
		throw new DeliveryUnknown();
	}
	return { conversation: result.conversation };
}

export async function stop(task: Assignment, api: ToolExecutionApi, ctx: Context): Promise<void> {
	if (!awaiting(task)) throw new Error("任务已结束或尚未派发");
	await verifyAgent(task, api, ctx, "stop");
	const result = await invoke(task, api, ctx, `${subagents}stop`, { name: task.workerName });
	if (result.stopped !== true) throw new Error("Pi 未确认子代理已停止");
}

function parse(task: Assignment, text: string, outcome?: JsonValue): { status: Status; text: string } | undefined {
	if (task.status === "uncertain" && (!text.startsWith(prefix) || (outcome !== undefined && outcome !== "answered")))
		return;
	if (outcome === "failed" || outcome === "stopped") {
		// Native failure and stop entries lack a round. Only the first round is unambiguous.
		return task.round === 1 ? { status: outcome, text } : undefined;
	}
	if (outcome !== undefined && outcome !== "answered") return;
	if (!text.startsWith("RB-BUNNY/")) {
		return outcome === "answered" && task.round === 1 ? { status: "reported", text } : undefined;
	}
	const newline = text.indexOf("\n");
	if (newline < 0) return;
	const header = text.slice(0, newline).trimEnd();
	const body = text.slice(newline + 1);
	const status = statuses.find((value) => header === `${prefix}${task.id} ${task.round} ${value}`);
	if (status && body.trim()) return { status, text: body };
}

function readReport(entry: EntryRecord, task: Assignment, since: number) {
	const author = object(object(entry.data)?.author);
	const message = entry.model?.[0];
	if (!author || message?.role !== "user" || !Array.isArray(message.content) || !(message.timestamp >= since)) return;
	// Pi inputDraft places a sender block first and the actual words second.
	const words = message.content[1];
	if (words?.type !== "text" || typeof words.text !== "string") return;
	// Match Queue's required text before parsing, so malformed input cannot block the next report.
	if (!words.text.trim() || words.text.includes("\0") || !words.text.isWellFormed()) return;
	if (task.target && author.kind === "agent" && author.session === task.target) return parse(task, words.text);
	if (
		!task.target &&
		task.conversation &&
		author.kind === "subagent" &&
		author.conversation === task.conversation &&
		author.name === task.workerName &&
		author.outcome !== undefined
	) {
		return parse(task, words.text, author.outcome);
	}
}

function awaiting(task: Assignment) {
	return ["running", "waiting_approval", "waiting_answer"].includes(task.status);
}

function candidates(queue: Queue) {
	return [...queue.awaitingReports(), ...queue.uncertainReports()];
}

function match(entry: EntryRecord, active: ReturnType<typeof candidates>) {
	for (const { task, since } of active) {
		const report = readReport(entry, task, since);
		if (report) return { task, report, entryId: entry.id };
	}
}

function record(queue: Queue, conversation: string, found: NonNullable<ReturnType<typeof match>>) {
	const { task: initial, report, entryId } = found;
	const task = queue.get(initial.id);
	if (task.round !== initial.round || (task.status !== initial.status && !awaiting(task))) return 0;
	// Keep scanning past same-round replies, including after an interrupted page is replayed.
	if (task.status === "waiting_approval") return 0;
	if (task.status === "waiting_answer" && report.status.startsWith("waiting_")) return 0;
	const source = task.target ?? task.conversation;
	if (!source) return 0;
	if (task.status === "uncertain") {
		queue.sent(task.id, task.round, task.conversation, "已从原生渠道收到匹配回报");
	}
	const eventId = `pi:${conversation}:${entryId}`;
	queue.report({ id: task.id, round: task.round, source, eventId, ...report });
	return 1;
}

export async function collect(
	queue: Queue,
	api: Pick<HookApi, "entries" | "conversationId">,
	ctx: Context,
): Promise<number> {
	const active = candidates(queue);
	if (!active.length) return 0;
	const conversation = String(api.conversationId);
	const previous = queue.cursor(conversation);
	const initial = previous === undefined;
	const query = initial
		? { order: "descending" as const }
		: { order: "ascending" as const, minEntryId: (previous + 1) as EntryId };
	const earliest = Math.min(...active.map((item) => item.since));
	const reports: NonNullable<ReturnType<typeof match>>[] = [];
	let cursor: Parameters<HookApi["entries"]>[2];
	let last = previous ?? 0;
	let count = 0;
	do {
		const page = await api.entries(query, 100, cursor, ctx);
		if (ctx.abortSignal?.aborted) throw new Error("读取回报已中断");
		cursor = page.next;
		for (const entry of page.items) {
			if (entry.conversationId !== api.conversationId || entry.id <= (previous ?? 0)) continue;
			last = Math.max(last, entry.id);
			if (entry.kind !== "pi.harness.input") continue;
			if (initial && (entry.model?.[0]?.timestamp ?? Infinity) < earliest) {
				cursor = undefined;
				break;
			}
			const found = match(entry, active);
			if (!found) continue;
			if (initial) reports.push(found);
			else count += record(queue, conversation, found);
		}
	} while (cursor);
	for (const found of reports.reverse()) count += record(queue, conversation, found);

	// A send may finish while entries() is in flight. Keep the old position until its round has been scanned.
	const changed = candidates(queue).some(({ task }) => {
		const before = active.find((item) => item.task.id === task.id && item.task.round === task.round);
		return !before || (before.task.status === "uncertain" && task.status === "running");
	});
	if (!changed && !queue.deliveryPending() && last > (previous ?? 0)) queue.advance(conversation, last);
	return count;
}
