import type { JsonObject, SessionId } from "@earendil-works/pi-roam/v1";
import type { ConversationView, EntryRecord, LiveState } from "@earendil-works/pi-roam/v1/web";
import type { CallStatus, ToolCall, ToolCard, ToolDiagnostic } from "@earendil-works/pi-roam/v1/web/transcript";

export type Scope = {
	session: SessionId;
	conversation: string;
	key: string;
	last: string;
	single: boolean;
	boundaries: ReadonlySet<string>;
};

type Block = { type: string; id?: string; name?: string; arguments?: JsonObject; text?: string };
type Message = {
	role: string;
	timestamp: number;
	content: Block[];
	toolCallId?: string;
	toolName?: string;
	isError?: boolean;
	stopReason?: string;
	details?: unknown;
};
type Result = { entry: EntryRecord; message: Message };

function object(value: unknown): value is Record<string, unknown> {
	return value !== null && typeof value === "object" && !Array.isArray(value);
}

function nonempty(value: unknown): value is string {
	return typeof value === "string" && value.trim().length > 0;
}

function visible(value: unknown) {
	if (!value || typeof value !== "object") return true;
	const flags = value as Record<string, unknown>;
	return (
		!flags.hidden && !flags.redacted && !flags.masked && !flags.private && !flags.sensitive && flags.visible !== false
	);
}

// 结构化字段和常见凭据赋值采用保守回退。任意自由文本仍按 Pi 的可读范围处理。
const sensitiveField =
	/^(?:_|hidden|private|redacted|masked|thinking|reasoning|signature)|secret|password|passwd|token|api[_-]?key|access[_-]?key|credential|authorization|cookie|private[_-]?key|sensitive/i;
const credential =
	/(?:\b(?:api[_-]?key|access[_-]?key|password|passwd|secret|token|authorization|cookie|credential)["']?\s*[:=]|\bBearer\s+\S+|-----BEGIN [A-Z ]*PRIVATE KEY-----)/i;

function safeArguments(value: unknown, depth = 0): boolean {
	if (typeof value === "string") return !credential.test(value);
	if (value === null || typeof value === "boolean") return true;
	if (typeof value === "number") return Number.isFinite(value);
	if (typeof value !== "object" || depth > 12 || !visible(value)) return false;
	return Object.entries(value).every(
		([field, child]) => !sensitiveField.test(field) && safeArguments(child, depth + 1),
	);
}

function validBlock(part: unknown): part is Block {
	if (!object(part) || !visible(part)) return false;
	if (part.type === "text") return typeof part.text === "string";
	if (part.type === "thinking") return typeof part.thinking === "string";
	return part.type === "toolCall" && nonempty(part.id) && nonempty(part.name) && object(part.arguments);
}

function validDiagnostic(note: unknown): note is ToolDiagnostic {
	return (
		object(note) &&
		visible(note) &&
		typeof note.message === "string" &&
		(note.code === undefined || typeof note.code === "string") &&
		(note.severity === "error" || note.severity === "warn" || note.severity === "info")
	);
}

function status(message: Message, diagnostics: readonly ToolDiagnostic[]): CallStatus {
	const reason = diagnostics.at(-1)?.code;
	if (reason === "interrupted") return "interrupted";
	if (reason === "aborted" || reason === "abandoned") return "cancelled";
	return message.isError ? "error" : "done";
}

function tool(
	block: Block,
	result: Result | undefined,
	live: LiveState | undefined,
	session: SessionId,
): ToolCall | undefined {
	const { id, name, arguments: args } = block;
	if (
		!id ||
		!name ||
		!args ||
		typeof args !== "object" ||
		Array.isArray(args) ||
		!visible(block) ||
		!safeArguments(args)
	)
		return;
	const base = { session, name, toolCall: id, args: { kind: "object" as const, value: args }, images: [] };
	if (!result) {
		const slots = live?.tools;
		if (!Array.isArray(slots) || !slots.every((item) => object(item) && nonempty(item.callId))) return;
		const matches = slots.filter((item) => item.callId === id);
		if (matches.length !== 1) return;
		const slot = matches[0];
		if (
			!slot ||
			slot.name !== name ||
			!visible(slot) ||
			!visible(slot.details) ||
			(slot.status !== "pending" &&
				slot.status !== "running" &&
				slot.status !== "sleeping" &&
				slot.status !== "waiting") ||
			(slot.output !== undefined && (typeof slot.output !== "string" || credential.test(slot.output))) ||
			(slot.diagnostics !== undefined &&
				(!Array.isArray(slot.diagnostics) || !slot.diagnostics.every(validDiagnostic))) ||
			slot.entry !== undefined
		)
			return;
		const state = slot.status === "sleeping" || slot.status === "waiting" ? "parked" : slot.status;
		return {
			...base,
			status: state,
			...(state === "parked" ? { parked: true as const } : {}),
			output: slot.output ?? "",
			diagnostics: [],
		};
	}
	const { entry, message } = result;
	if (
		!visible(entry) ||
		!visible(entry.data) ||
		!visible(message) ||
		!visible(message.details) ||
		message.role !== "toolResult" ||
		message.toolName !== name ||
		typeof message.isError !== "boolean" ||
		!Array.isArray(message.content) ||
		!message.content.every(validBlock) ||
		message.content.some((part) => part.type !== "text")
	)
		return;
	const notes = (entry.data as { diagnostics?: ToolDiagnostic[] })?.diagnostics;
	const diagnostics = notes === undefined ? [] : notes;
	if (
		!Array.isArray(diagnostics) ||
		!diagnostics.every(validDiagnostic) ||
		(diagnostics.length && !message.content.length)
	)
		return;
	// Durable 把诊断附在模型消息末尾。原生卡片单独处理诊断。
	const parts = diagnostics.length ? message.content.slice(0, -1) : message.content;
	if (
		parts.some((part) => credential.test(part.text ?? "")) ||
		diagnostics.some((note) => credential.test(note.message))
	)
		return;
	return {
		...base,
		status: status(message, diagnostics),
		diagnostics,
		output: parts.map((part) => part.text).join("\n"),
	};
}

// 只用当前窗口的记录。活动行的键指向前一行，滚动锚点指向本组最后一步。
export function records(view: ConversationView, scope: Scope): ToolCall[] {
	const { key, last, single, boundaries } = scope;
	if (
		!last ||
		!object(view) ||
		!visible(view) ||
		!object(view.conversation) ||
		!visible(view.conversation) ||
		!Number.isSafeInteger(view.conversation.id) ||
		String(view.conversation.id) !== scope.conversation ||
		!Array.isArray(view.entries) ||
		!object(view.docs) ||
		!visible(view.docs)
	)
		return [];
	if (single && key !== `s:${last}` && key !== `c:${last}`) return [];
	const start = key.slice(4);
	if (!single && (!key.startsWith("act:") || (start === "edge" && view.before !== undefined))) return [];
	const results = new Map<string, Result>();
	const callEntries = new Map<string, number>();
	const live = view.docs?.["pi.live"] as LiveState | undefined;
	if (live !== undefined && (!object(live) || !visible(live))) return [];
	let previous = 0;
	for (const entry of view.entries) {
		if (
			!entry ||
			typeof entry !== "object" ||
			Array.isArray(entry) ||
			!visible(entry) ||
			!visible(entry.data) ||
			!nonempty(entry.kind) ||
			!Number.isSafeInteger(entry.id) ||
			entry.id <= previous ||
			(entry.conversationId !== undefined && entry.conversationId !== view.conversation.id)
		)
			return [];
		previous = entry.id;
		if (entry.kind !== "pi.tool-result" && entry.kind !== "pi.assistant") continue;
		if (entry.data !== undefined && !object(entry.data)) return [];
		if (
			!Array.isArray(entry.model) ||
			entry.model.length !== 1 ||
			!object(entry.model[0]) ||
			!visible(entry.model[0])
		)
			return [];
		if (entry.kind !== "pi.tool-result") continue;
		const message = entry.model?.[0] as unknown as Message | undefined;
		if (!nonempty(message?.toolCallId) || results.has(message.toolCallId)) return [];
		results.set(message.toolCallId, { entry, message });
	}
	let before = "edge";
	let found = false;
	const selected: Block[] = [];
	for (const entry of view.entries) {
		if (entry.kind === "pi.system" || entry.kind === "pi.tool-result") continue;
		if (entry.kind !== "pi.assistant") {
			before = `e:${entry.id}`;
			continue;
		}
		const message = entry.model?.[0] as unknown as Message | undefined;
		if (
			!message ||
			message.role !== "assistant" ||
			!Number.isFinite(message.timestamp) ||
			!Array.isArray(message.content) ||
			!message.content.every(validBlock)
		)
			return [];
		const calls = message.content.filter((part) => part.type === "toolCall");
		const thought = `th:${entry.id}`;
		if (boundaries.has(thought)) before = thought;
		if (message.content.some((part) => part.type === "text" && part.text?.trim())) {
			const answer = `a:${message.timestamp}`;
			const unique = `${answer}:${entry.id}`;
			if (boundaries.has(unique)) before = unique;
			else if (boundaries.has(answer) || !calls.length) before = answer;
		}
		for (const call of calls) {
			const id = call.id;
			if (!id || callEntries.has(id)) return [];
			callEntries.set(id, entry.id);
			const own = boundaries.has(`c:${id}`) || boundaries.has(`s:${id}`);
			if (single ? id === last : before === start && !found && !own) {
				selected.push(call);
				if (id === last) found = true;
			}
			if (own) before = boundaries.has(`c:${id}`) ? `c:${id}` : `s:${id}`;
			for (const prefix of ["r", "rn"]) {
				const next = `${prefix}:${id}`;
				if (boundaries.has(next)) before = next;
			}
		}
		if (!calls.length || message.stopReason === "aborted" || message.stopReason === "error") {
			before =
				message.stopReason === "aborted"
					? `stop:${entry.id}`
					: message.stopReason === "error"
						? `fail:${entry.id}`
						: `end:${entry.id}`;
		}
	}
	if (!found || selected.length > 100) return [];
	const tools: ToolCall[] = [];
	for (const call of selected) {
		const result = results.get(call.id!);
		if (result && result.entry.id <= (callEntries.get(call.id!) ?? 0)) return [];
		const item = tool(call, result, live, scope.session);
		if (!item) return [];
		tools.push(item);
	}
	return tools;
}

// 卡片返回 null 时隐藏参数。专用详情接管输出，避免同时展示原始结果。
export function visibleParts(call: ToolCall, card?: ToolCard) {
	const input = card?.input
		? card.input(call)?.code
		: call.args.kind === "object" && Object.keys(call.args.value).length
			? JSON.stringify(call.args.value, null, 2)
			: undefined;
	const file = card?.file?.(call);
	const failed = call.status === "error" || call.status === "interrupted";
	const output = card?.detail
		? undefined
		: call.output.trimEnd() ||
			(failed
				? call.diagnostics
						.filter((note) => note.severity === "error")
						.map((note) => note.message)
						.join("\n")
				: "");
	return {
		input: typeof input === "string" ? input : undefined,
		file: typeof file === "string" ? file : undefined,
		output,
	};
}
