import assert from "node:assert/strict";
import { it } from "node:test";
import { allow, BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import type { ConversationKey } from "@earendil-works/pi-roam/v1/harness";
import { AgentConversation, type EntriesQuery } from "@earendil-works/pi-roam/v1/sessions";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns, type StandIn, standInValue } from "@earendil-works/pi-roam/v1/testing/page";
import type { ConversationView } from "@earendil-works/pi-roam/v1/web";
import { useComponent } from "@earendil-works/pi-roam/v1/web";
import { SessionSideProvider, Transcript } from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { userEvent } from "@testing-library/user-event";
import { records } from "./records.ts";
import web from "./web.tsx";

const session = ids.session("11111111-1111-7111-8111-111111111111");
function view(key: string, offset = 0) {
	const calls = ["one", "two"].map((suffix) => ({
		type: "toolCall",
		id: `${key}-${suffix}`,
		name: "shell",
		arguments: { command: `command-${key}-${suffix}` },
	}));
	const entries = [
		{ role: "assistant", content: calls },
		...calls.map(({ id }, index) => ({
			role: "toolResult",
			toolCallId: id,
			toolName: "shell",
			isError: index === 1,
			content: [{ type: "text", text: `output-${id}` }],
		})),
		{ role: "assistant", content: [{ type: "text", text: "after" }] },
		{
			role: "assistant",
			content: [
				{ type: "thinking", thinking: `thought-${key}` },
				{ type: "text", text: "end" },
			],
		},
	].map((message, i) => ({
		id: offset + i + 1,
		kind: message.role === "assistant" ? "pi.assistant" : "pi.tool-result",
		data: {},
		model: [{ ...message, timestamp: offset + i + 1 }],
	}));
	return { conversation: { id: Number(key) }, entries, docs: {} };
}
function feed(history?: {
	source: ReturnType<typeof standInValue>;
	read: (conversation: ConversationKey, query: EntriesQuery) => { items: unknown[]; more: boolean };
}): StandIn {
	return {
		session,
		serve(host) {
			host.serve(
				AgentConversation,
				({ conversation }, _, _grant, self) => ({
					view: () =>
						(history?.source ?? standInValue(JSON.parse(JSON.stringify(view(conversation))))).watch(self),
					returned: () => {
						throw Error();
					},
					entries: async (query) => history?.read(conversation, query) ?? { items: [], more: false },
					image: async () => new Uint8Array(),
					async submit() {
						return null;
					},
					withdraw() {
						throw Error();
					},
					take: async () => false,
					async abort() {
						return null;
					},
					async compact() {
						return null;
					},
					async cancelCompaction() {
						return null;
					},
				}),
				{ admit: (_p, _who, self) => self.derive([], () => allow({ granted: ["read"] })) },
			);
		},
	};
}
function Probe({ conversations, open }: { conversations: string[]; open: () => void }) {
	const Chat = useComponent(Transcript);
	if (!Chat) return null;
	return (
		<div data-coding-session={session}>
			<SessionSideProvider value={{ area: "files", open }}>
				{conversations.map((key) => (
					<Chat key={key} session={session} conversation={key as ConversationKey} />
				))}
			</SessionSideProvider>
			<aside>Files</aside>
		</div>
	);
}
for (const enabled of [true, false])
	it(enabled ? "主会话和子对话的真实摘要各自展开收起，不调用右栏" : "关闭插件恢复内置步骤入口", async () => {
		const page = await pageStandIns(
			{
				serve: [feed()],
				builtIns: ["things", "transcript", "mentions", "preferences", "sessions"],
				facets: enabled ? [{ name: "dev.roamblocks.steps", facet: web }] : [],
			},
			ctx,
		);
		let opened = 0;
		try {
			page.render(
				<Probe
					conversations={["1", "2"]}
					open={() => {
						opened++;
					}}
				/>,
			);
			const buttons = () => document.querySelectorAll<HTMLButtonElement>("button[data-transcript-activity]");
			await waitFor(() => assert.equal(buttons().length, 4), { timeout: 1500 });
			const [first, second, child] = buttons();
			assert.ok(first && second && child);
			async function click(button: HTMLButtonElement) {
				button.focus();
				await waitFor(() => assert.ok(button.querySelectorAll("[data-semantic]").length > 1));
				button.click();
			}
			const row = (b: HTMLElement) => b.closest("[data-row-key]")!;
			assert.equal(document.querySelector("[data-layout]"), null);
			if (!enabled) {
				first.click();
				assert.equal(opened, 1);
				assert.equal(document.querySelector("[data-layout]"), null);
				return;
			}
			const anchor = row(first).getAttribute("data-scroll-anchor");
			row(first).removeAttribute("data-scroll-anchor");
			first.click();
			assert.equal(opened, 1);
			assert.equal(document.querySelector("[data-layout]"), null);
			row(first).setAttribute("data-scroll-anchor", anchor!);
			opened = 0;
			first.click();
			await waitFor(() => assert.match(row(first).textContent, /output-1-two/));
			assert.equal(row(first).querySelectorAll("details").length, 2);
			assert.match(row(first).textContent, /失败/);
			const summaries = row(first).querySelectorAll("summary");
			assert.match(summaries[0]!.textContent, /shell.*已完成.*command-1-one/);
			assert.match(summaries[1]!.textContent, /shell.*失败.*command-1-two/);
			assert.equal(first.getAttribute("aria-expanded"), "true");
			assert.equal(document.getElementById(first.getAttribute("aria-controls")!)?.parentElement, row(first));
			const selector = row(first).querySelector("select")!;
			for (const value of ["B", "C", "A"]) {
				selector.value = value;
				selector.dispatchEvent(new Event("change", { bubbles: true }));
				await waitFor(() =>
					assert.equal(row(first).querySelector("[data-layout]")?.getAttribute("data-layout"), value),
				);
			}
			const detail = row(first).querySelector("details")!;
			detail.querySelector("summary")!.click();
			assert.ok(detail.open);
			assert.match(detail.textContent, /command-1-one/);
			await click(child);
			await waitFor(() => assert.match(row(child).textContent, /output-2-two/));
			await click(second);
			await waitFor(() => assert.match(row(second).textContent, /thought-1/));
			first.click();
			assert.equal(first.getAttribute("aria-expanded"), "false");
			assert.equal(row(first).querySelector("details"), null);
			assert.ok(row(child).querySelector("details"));
			assert.ok(row(second).querySelector("details"));
			first.focus();
			const user = userEvent.setup({ document });
			await user.keyboard("{Enter}");
			await waitFor(() => assert.equal(first.getAttribute("aria-expanded"), "true"));
			await user.keyboard(" ");
			assert.equal(first.getAttribute("aria-expanded"), "false");
			assert.equal(opened, 0);
			assert.equal(document.querySelector("aside")?.textContent, "Files");
			assert.deepEqual(page.errors, []);
		} finally {
			await page.close(ctx);
		}
	});
it("摘要留在列表中时，按需读取窗口外的旧步骤，只显示选中轮次", async () => {
	const current = view("1", 10);
	const older = [...view("2").entries, ...view("3", 5).entries];
	// The transcript keeps its loaded rows when the live view advances past them.
	const source = standInValue(JSON.parse(JSON.stringify({ ...current, entries: [...older, ...current.entries] })));
	const reads: { conversation: ConversationKey; query: EntriesQuery }[] = [];
	const page = await pageStandIns(
		{
			serve: [
				feed({
					source,
					read(conversation, query) {
						reads.push({ conversation, query });
						return { items: older.filter((entry) => entry.id <= (query.maxEntry ?? Infinity)), more: false };
					},
				}),
			],
			builtIns: ["things", "transcript", "mentions", "preferences", "sessions"],
			facets: [{ name: "dev.roamblocks.steps", facet: web }],
		},
		ctx,
	);
	try {
		page.render(<Probe conversations={["1"]} open={() => assert.fail("不应打开右栏")} />);
		const button = await waitFor(
			() => {
				const summary = document.querySelector<HTMLButtonElement>(
					'[data-scroll-anchor="run:3-two"] button[data-transcript-activity]',
				);
				assert.ok(summary);
				return summary;
			},
			{ timeout: 1500 },
		);
		source.set(JSON.parse(JSON.stringify({ ...current, before: 10 })));
		button.click();
		const panel = document.getElementById(button.getAttribute("aria-controls")!)!;
		const load = await waitFor(
			() => {
				const action = panel.querySelector("button");
				assert.ok(action);
				assert.equal(action.textContent, "读取更早步骤");
				return action;
			},
			{ timeout: 1500 },
		);
		assert.deepEqual(reads, []);
		load.click();
		await waitFor(() => assert.equal(panel.querySelectorAll("details").length, 2));
		assert.deepEqual(reads, [{ conversation: "1", query: { maxEntry: 10, order: "descending", limit: 100 } }]);
		assert.deepEqual(
			[...panel.querySelectorAll("pre")].map((pre) => pre.textContent),
			["command-3-one", "output-3-one", "command-3-two", "output-3-two"],
		);
		assert.doesNotMatch(panel.textContent, /(?:command|output|thought)-[12]/);
		assert.equal(panel.querySelector("button"), null);
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});
it("相邻两轮，旧锚点下追加流式命令再落盘，单步和不明归属", () => {
	const call = (id: string) => ({
		type: "toolCall",
		id,
		name: "shell",
		arguments: { command: id, hidden: "not-for-display" },
	});
	const draft = { timestamp: 7, content: [call("next")] };
	const entries = [
		...view("1").entries,
		{ kind: "pi.assistant", id: 6, model: [{ timestamp: 6, content: [call("current")] }] },
	];
	const live = {
		entries,
		docs: { "pi.live": { run: {}, generation: { message: draft } } },
	} as unknown as ConversationView;
	const scope = { key: "act:a:5", last: "current", single: false, active: true, boundaries: new Set(["a:4", "a:5"]) };
	const steps = records(live, scope);
	assert.deepEqual(
		steps.map((s) => s.id),
		["current", "next"],
	);
	assert.equal(steps[1]?.status, "生成中");
	const done = {
		entries: [
			...entries,
			{ kind: "pi.assistant", id: 7, model: [draft] },
			{
				kind: "pi.tool-result",
				id: 8,
				data: { diagnostics: [{ code: "note" }] },
				model: [
					{
						toolCallId: "next",
						content: [
							{ type: "text", text: "done" },
							{ type: "text", text: "not-for-display" },
						],
					},
				],
			},
		],
		docs: {},
	} as unknown as ConversationView;
	const settled = { ...scope, last: "next", active: false };
	const finished = records(done, settled);
	assert.deepEqual(
		finished.map((s) => s.id),
		["current", "next"],
	);
	assert.equal(finished[1]?.output, "done");
	assert.doesNotMatch(JSON.stringify(finished), /not-for-display/);
	assert.deepEqual(
		records(done, { ...settled, single: true, key: "s:next" }).map((s) => s.id),
		["next"],
	);
	assert.deepEqual(records(live, { ...scope, last: "1-two" }), []);
});
it("脚本保留原始换行，隐藏和遮蔽内容不进入步骤", () => {
	const code = '  const value = "test";\n  return value;';
	const calls = [
		{ id: "script", arguments: { code, hiddenField: "private" } },
		{ id: "masked", arguments: { code: "private", masked: true } },
		{ id: "hidden", arguments: { code: "private" }, hidden: true },
	];
	const data = {
		docs: { "pi.live": { tools: [{ callId: "masked", output: "private" }] } },
		entries: [
			{
				id: 1,
				kind: "pi.assistant",
				model: [{ timestamp: 1, content: calls.map((call) => ({ type: "toolCall", name: "codemode", ...call })) }],
			},
			{
				id: 2,
				kind: "pi.tool-result",
				model: [
					{
						toolCallId: "script",
						content: [
							{ type: "text", text: "test" },
							{ type: "text", text: "private", masked: true },
							{ type: "text", text: "private", redacted: true },
						],
					},
				],
			},
			{
				id: 3,
				kind: "pi.tool-result",
				data: { hidden: true },
				model: [{ toolCallId: "masked", content: [{ type: "text", text: "private" }] }],
			},
		],
	} as unknown as ConversationView;
	const steps = records(data, {
		key: "act:edge",
		last: "masked",
		single: false,
		active: false,
		boundaries: new Set(),
	});
	assert.deepEqual(
		steps.map(({ id, input, output }) => [id, input, output]),
		[
			["script", code, "test"],
			["masked", "", ""],
		],
	);
});
it("说明归属由本轮文本行决定，不读隐藏思考", () => {
	const data = {
		docs: {},
		entries: [
			{
				kind: "pi.assistant",
				id: 1,
				model: [
					{
						timestamp: 1,
						content: [
							{ type: "thinking", thinking: "private", redacted: true },
							{ type: "text", text: "note" },
							{ type: "toolCall", id: "file", name: "read", arguments: { path: "index.ts" } },
						],
					},
				],
			},
		],
	} as unknown as ConversationView;
	const scope = { key: "act:edge", last: "file", single: false, active: false, boundaries: new Set<string>() };
	assert.deepEqual(
		records(data, scope).map((s) => s.id),
		["w:1", "file"],
	);
	const split = records(data, { ...scope, key: "act:a:1", boundaries: new Set(["a:1", "act:w:9"]) });
	assert.deepEqual(
		split.map((s) => s.input),
		["index.ts"],
	);
});
