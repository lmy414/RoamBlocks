import type { ConversationView, LiveState } from "@earendil-works/pi-roam/v1/web";

type Visibility = { hidden?: boolean; redacted?: boolean; masked?: boolean; visible?: boolean };
type Block = Visibility & {
	type: string;
	id?: string;
	name?: string;
	arguments?: Record<string, unknown>;
	text?: string;
	thinking?: string;
};
type Message = Visibility & {
	timestamp: number;
	content: Block[];
	toolCallId?: string;
	isError?: boolean;
	stopReason?: string;
};
export type Step = { id: string; title: string; input: string; output: string; status: string };
export type Scope = { key: string; last: string; active: boolean; single: boolean; boundaries: ReadonlySet<string> };
function visible(part: Visibility) {
	return !part.hidden && !part.redacted && !part.masked && part.visible !== false;
}
function visibleEntry(entry: ConversationView["entries"][number]) {
	return visible(entry as Visibility) && visible((entry.data ?? {}) as Visibility);
}
function subject(call: Block) {
	const args = call.arguments;
	if (!args || !visible(args as Visibility)) return "";
	if (call.name === "codemode" && typeof args.code === "string") return args.code;
	for (const key of ["command", "cmd", "path", "file", "file_path", "filename"]) {
		const value = args?.[key];
		if (typeof value === "string" && value.trim()) return value.trim();
	}
	return "";
}
export function brief(value: string) {
	const line = value.trim().split("\n", 1)[0]?.trim() ?? "";
	return line.length > 72 ? `${line.slice(0, 71)}…` : line;
}

// Activity keys name their preceding row. Build forward from that boundary; a
// stale end anchor or a leaving ticker item can never increase the lookback.
export function records(view: ConversationView, scope: Scope): Step[] {
	const { key, last, active, single, boundaries } = scope;
	if (!last || (!single && !key.startsWith("act:"))) return [];
	const live = view.docs["pi.live"] as LiveState | undefined;
	const draft = live?.generation?.message as unknown as Message | undefined;
	const results = new Map<string, { message: Message; code: string; diagnostics: boolean }>();
	const hiddenResults = new Set<string>();
	const ids = new Set<string>();
	const duplicates = new Set<string>();
	const groups = new Map<string, Step[]>();
	let before = "edge";
	const add = (step: Step) => {
		if (ids.has(step.id)) duplicates.add(step.id);
		ids.add(step.id);
		const group = groups.get(before) ?? [];
		group.push(step);
		groups.set(before, group);
	};
	const times = new Set<number>();
	for (const entry of view.entries) {
		if (entry.kind !== "pi.tool-result") continue;
		const message = entry.model?.[0] as unknown as Message | undefined;
		if (!message?.toolCallId) continue;
		if (!visible(message) || !visibleEntry(entry)) {
			hiddenResults.add(message.toolCallId);
			continue;
		}
		const diagnostics = (entry.data as { diagnostics?: { code: string }[] })?.diagnostics;
		if (results.has(message.toolCallId)) duplicates.add(message.toolCallId);
		results.set(message.toolCallId, {
			message,
			code: diagnostics?.at(-1)?.code ?? "",
			diagnostics: !!diagnostics?.length,
		});
	}
	function answer(message: Message, entry: string, streaming: boolean) {
		const at = message.timestamp;
		times.add(at);
		const parts = message.content.filter(visible);
		const calls = parts.filter((p) => p.type === "toolCall");
		const thinking = parts
			.filter((p) => p.type === "thinking")
			.map((p) => p.thinking)
			.join("\n")
			.trim();
		const text = parts
			.filter((p) => p.type === "text")
			.map((p) => p.text)
			.join("\n")
			.trim();
		const status = streaming ? "生成中" : "已完成";
		if (boundaries.has(`th:${entry}`)) before = `th:${entry}`;
		else if (thinking) add({ id: `t:${at}`, title: "思考", input: "", output: thinking, status });
		if (text) {
			const answerKey = `a:${at}`;
			if (boundaries.has(`${answerKey}:${entry}`)) before = `${answerKey}:${entry}`;
			else if (!calls.length || boundaries.has(answerKey) || streaming) before = answerKey;
			else add({ id: `w:${at}`, title: "说明", input: "", output: text, status });
		}
		for (const call of calls) {
			const id = call.id;
			if (!id) continue;
			const result = results.get(id);
			const slot = hiddenResults.has(id) ? undefined : live?.tools?.find((s) => s.callId === id);
			const state = result
				? result.code === "interrupted"
					? "已中断"
					: result.code === "abandoned" || result.code === "aborted"
						? "已取消"
						: result.message.isError
							? "失败"
							: "已完成"
				: streaming
					? "生成中"
					: slot?.status === "running"
						? "运行中"
						: slot?.status === "done"
							? "已完成"
							: live?.run
								? "等待中"
								: "已中断";
			// The final diagnostics block is for the model, not part of the visible result.
			const content = result?.message.content ?? [];
			const output = result
				? (result.diagnostics ? content.slice(0, -1) : content)
						.filter((p) => visible(p) && p.type === "text")
						.map((p) => p.text)
						.join("\n")
				: (slot?.output ?? "");
			if (boundaries.has(`c:${id}`) || boundaries.has(`s:${id}`)) before = `c:${id}`;
			add({ id, title: call.name ?? "工具", input: subject(call), output, status: state });
			for (const prefix of ["r", "rn"]) if (boundaries.has(`${prefix}:${id}`)) before = `${prefix}:${id}`;
		}
		if ((!calls.length && !text) || message.stopReason === "aborted" || message.stopReason === "error")
			before = `end:${entry}`;
	}
	for (const entry of view.entries) {
		if (entry.kind === "pi.tool-result" || entry.kind === "pi.system") continue;
		const message = entry.model?.[0] as unknown as Message | undefined;
		if (entry.kind === "pi.assistant" && message && visibleEntry(entry) && visible(message))
			answer(message, String(entry.id), false);
		else before = `e:${entry.id}`;
	}
	if (active && draft && visible(draft) && !times.has(draft.timestamp)) answer(draft, "draft", true);
	if (duplicates.has(last)) return [];
	if (single) return [...groups.values()].flat().filter((step) => step.id === last);
	const group = groups.get(key.slice(4));
	if (!group || group.some((step) => duplicates.has(step.id))) return [];
	const end = group.findIndex((step) => step.id === last);
	if (end < 0) return [];
	return active ? group : group.slice(0, end + 1);
}
