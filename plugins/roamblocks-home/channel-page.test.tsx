import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { allow, BACKGROUND_CONTEXT, constant, forbidden } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useState } from "react";
import { taskFeed } from "./channel-feed.ts";
import { ChannelPanel } from "./channel-panel.tsx";
import { Bots, type Change, ChannelRecords, Home, Projects } from "./contract.ts";
import { Conversation, TaskProgress } from "./web.tsx";

function stubDialog(t: TestContext) {
	// jsdom has no top layer. Exercise the real panel with only dialog open/close stubbed.
	const proto = window.HTMLDialogElement.prototype;
	if (!proto.showModal) {
		Object.assign(proto, {
			showModal(this: HTMLDialogElement) {
				this.open = true;
			},
			close(this: HTMLDialogElement) {
				this.open = false;
			},
		});
		t.after(() => {
			Reflect.deleteProperty(proto, "showModal");
			Reflect.deleteProperty(proto, "close");
		});
	}
}

function Demo() {
	const [open, show] = useState(false);
	return (
		<>
			<textarea aria-label="草稿" />
			<button type="button" onClick={() => show(true)}>
				运行记录
			</button>
			{open && <ChannelPanel root="desk" botId="bot" projectId="project" close={() => show(false)} />}
		</>
	);
}

test("按需查看渠道、切换任务与事件，撤权刷新清空结果，关闭后保留草稿", async (t) => {
	let reads = 0;
	const page = await pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ChannelRecords,
							() => ({
								read: async (input) => {
									assert.deepEqual({ ...input }, { root: "desk", botId: "bot", projectId: "project" });
									if (++reads > 1) throw forbidden("private");
									return {
										heartbeat: Date.now(),
										lastPoll: 0,
										failures: 2,
										error: "GitHub 同步失败",
										pending: 1,
										events: [
											{
												seq: 2,
												at: 0,
												kind: "Issue",
												action: "新建",
												number: 21,
												issue: 0,
												phase: "",
												decision: "暂缓",
												basis: "",
												result: "待人工决策",
												pending: true,
											},
											{
												seq: 1,
												at: 0,
												kind: "CI",
												action: "失败",
												number: 42,
												issue: 20,
												phase: "已完成",
												decision: "忽略",
												basis: "",
												result: "已处理",
												pending: false,
											},
										],
										jobs: [
											{
												issue: 20,
												round: 2,
												pr: 42,
												phase: "已完成",
												state: "已验收",
												report: "已回报",
												review: "通过",
												checks: 2,
												steps: [{ at: 1, phase: "执行" }],
											},
										],
									};
								},
							}),
							{ admit: () => constant(allow({})) },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	stubDialog(t);
	page.render(<Demo />);
	const { screen, user } = page;
	const click = async (name: string) => user.click(await screen.findByRole("button", { name }));
	const draft = (await screen.findByRole("textbox")) as HTMLTextAreaElement;
	await user.type(draft, "demo");
	assert.equal(reads, 0);
	await click("运行记录");
	await screen.findByText(/连续同步失败/);
	await click("待决策");
	await screen.findByText(/暂缓 · 待人工决策/);
	assert.equal(screen.queryByText(/CI #42/), null);
	await click("PR / CI");
	await screen.findByText(/CI #42 失败/);
	await click("任务报告");
	await screen.findByText(/已回报/);
	await user.click(await screen.findByText("Issue #20"));
	await screen.findByText("执行");
	assert.equal(reads, 1);
	await click("刷新");
	await screen.findByText(/暂时无法读取/);
	assert.equal(screen.queryByText(/private|已回报/), null);
	await click("关闭运行记录");
	assert.equal(screen.queryByRole("dialog"), null);
	assert.equal(screen.getByRole("textbox"), draft);
	assert.equal(draft.value, "demo");
	assert.deepEqual(page.errors, []);
});

test("同 Issue 调度暂缓与正式任务状态并存显示，不替换原状态", async (t) => {
	const page = await pageStandIns(
		{ tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Test" } },
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const rows = taskFeed(
		{
			tasks: [
				{
					id: "task",
					usesContact: true,
					worker: "worker",
					round: 1,
					state: "review",
					brief: "简报",
					write: true,
					delivery: { issues: [20], automation: { request: "request" } },
					steps: [{ at: 1, round: 1, text: "执行回报\n测试回报" }],
				},
			],
			messages: [],
		},
		"all",
	);
	page.render(
		<TaskProgress
			card={rows[0].card!}
			quote={() => {}}
			saving={false}
			open={false}
			setOpen={() => {}}
			disabled={false}
			review={() => {}}
			suspended={true}
		/>,
	);
	const { screen } = page;
	await screen.findByText("测试回报");
	assert.ok(screen.getByText("调度暂缓"));
	assert.ok(screen.getByText("待验收"));
	assert.deepEqual(page.errors, []);
});

test("核对中心监听未知时自动单保留原状态并明示调度未知", async (t) => {
	const page = await pageStandIns(
		{ tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Test" } },
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const rows = taskFeed(
		{
			tasks: [
				{
					id: "task",
					usesContact: true,
					worker: "worker",
					round: 1,
					state: "review",
					brief: "简报",
					write: true,
					delivery: { issues: [20], automation: { request: "request" } },
					steps: [{ at: 1, round: 1, text: "执行回报\n测试回报" }],
				},
			],
			messages: [],
		},
		"all",
	);
	page.render(
		<TaskProgress
			card={rows[0].card!}
			quote={() => {}}
			saving={false}
			open={false}
			setOpen={() => {}}
			disabled={false}
			review={() => {}}
			scheduleUnknown={true}
		/>,
	);
	const { screen } = page;
	await screen.findByText("测试回报");
	assert.ok(screen.getByText("调度未知"));
	assert.ok(screen.getByText("待验收"));
	assert.equal(screen.queryByText("调度暂缓"), null);
	assert.deepEqual(page.errors, []);
});

test("运行记录的任务报告在同 Issue 暂缓时同时显示调度暂缓和原阶段", async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ChannelRecords,
							() => ({
								read: async () => ({
									heartbeat: Date.now(),
									lastPoll: Date.now(),
									failures: 0,
									error: "",
									pending: 1,
									events: [
										{
											seq: 1,
											at: 1700000000000,
											kind: "任务受阻",
											action: "",
											number: 0,
											issue: 20,
											phase: "PR 门禁",
											decision: "暂缓",
											basis: "",
											result: "待人工决策",
											pending: true,
										},
									],
									jobs: [
										{
											issue: 20,
											round: 1,
											pr: 41,
											phase: "PR 门禁",
											gate: "等 CI",
											state: "待验收",
											report: "已回报",
											review: "",
											checks: 2,
											steps: [{ at: 1700000000000, phase: "PR 门禁" }],
										},
									],
								}),
							}),
							{ admit: () => constant(allow({})) },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	stubDialog(t);
	page.render(<ChannelPanel root="desk" botId="bot" projectId="project" close={() => {}} />);
	const { screen, user } = page;
	await user.click(await screen.findByRole("button", { name: "任务报告" }));
	await screen.findByText("Issue #20");
	assert.ok(screen.getByText("调度暂缓"));
	assert.ok(screen.getByText("PR 门禁"));
	// The read-only event view of the isolated run is separate; nothing opens a session here.
	assert.equal(screen.queryByRole("link"), null);
	assert.deepEqual(page.errors, []);
});

for (const automatic of [false, true]) {
	test(
		automatic
			? "自动单仅显示回报，不提供手工验收或退回"
			: "手动单在进度下显示一次回报，保留复制、下载、引用和验收操作",
		async (t) => {
			const page = await pageStandIns(
				{ tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Test" } },
				BACKGROUND_CONTEXT,
			);
			t.after(() => page.close(BACKGROUND_CONTEXT));
			const rows = taskFeed(
				{
					tasks: [
						{
							id: "task",
							usesContact: true,
							worker: "worker",
							round: 1,
							state: "review",
							brief: "简报",
							write: true,
							delivery: { issues: [20], automation: automatic ? { request: "request" } : undefined },
							steps: [
								{ at: 1, round: 1, text: "执行回报\n测试回报" },
								{ at: 2, round: 1, text: "已回报" },
							],
						},
					],
					messages: automatic ? [] : [{ at: 0, author: "owner", task: "task", text: "交办" }],
				},
				automatic ? "all" : "",
			);
			let quoted = "";
			page.render(
				<TaskProgress
					card={rows[0].card!}
					quote={(text) => {
						quoted = text;
					}}
					saving={false}
					open={false}
					disabled={false}
					setOpen={() => {}}
					review={() => {}}
				/>,
			);
			const { screen, user } = page;
			await screen.findByText("测试回报");
			assert.equal(screen.getAllByText(/测试回报/).length, 1);
			for (const name of ["验收", "退回补证"]) assert.equal(!!screen.queryByRole("button", { name }), !automatic);
			for (const name of ["复制回答", "下载 Markdown", "引用"])
				assert.equal(screen.getAllByRole("button", { name }).length, 1);
			if (!automatic) {
				const copied = t.mock.method(navigator.clipboard, "writeText", async (_text: string) => {});
				await user.click(screen.getByRole("button", { name: "复制回答" }));
				assert.equal(copied.mock.calls[0].arguments[0], "测试回报");
				const download = t.mock.method(window.HTMLAnchorElement.prototype, "click", () => {});
				await user.click(screen.getByRole("button", { name: "下载 Markdown" }));
				assert.equal(download.mock.callCount(), 1);
			}
			await user.click(screen.getByRole("button", { name: "引用" }));
			assert.equal(quoted, "测试回报");
			assert.deepEqual(page.errors, []);
		},
	);
}

test("底部交办从空白开始，取消和提交成功恢复聊天草稿，重试不发送原私聊", { timeout: 15000 }, async (t) => {
	const pi = ids.workspace("pi");
	const project = ids.workspace("project");
	const bot = ids.workspace("bot");
	const unused = async () => assert.fail("未预期的工作台调用");
	const page = await pageStandIns(
		{
			tree: {
				workspace: pi,
				kind: ids.kind("pi.things.pi"),
				name: "Test",
				children: [
					{
						workspace: project,
						kind: ids.kind("pi.coding.project"),
						name: "Demo",
						children: [{ workspace: bot, kind: ids.kind("pi.sessions.session"), name: "Bot" }],
					},
				],
			},
			selections: [
				{ selection: Bots, workspace: pi, rows: [bot] },
				{ selection: Projects, workspace: pi, rows: [project] },
			],
			serve: [
				{
					serve: (host) =>
						host.serve(
							Home,
							() => ({
								tree: async () => ({ rows: [] }),
								read: unused,
								create: unused,
								memory: unused,
								ready: unused,
								send: unused,
								install: unused,
							}),
							{ admit: () => constant(allow({})) },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	stubDialog(t);
	const key = "roamblocks:desk";
	const chat = { kind: "chat", request: "original", text: "仅供私聊\n> 引用\n" };
	sessionStorage.setItem(key, JSON.stringify(chat));
	const stored = () => JSON.parse(sessionStorage.getItem(key)!);
	const sent: Change[] = [];
	const mount = (id: string) =>
		page.render(
			<Conversation
				key={id}
				pi={pi}
				leave={() => {}}
				install={() => {}}
				error=""
				send={async (command) => sent.push(command) === 2}
				view={{
					root: "desk",
					busy: false,
					messages: [],
					tasks: [],
					folder: "Demo",
					version: "test",
					notes: "",
					errors: 0,
					directory: {
						bots: [
							{ id: bot, sessions: [], engineering: true, name: "Bot", folders: [{ project, label: "Demo" }] },
						],
					},
				}}
			/>,
		);
	mount("chat");
	const { screen, user } = page;
	const click = async (name: string) => user.click(await screen.findByRole("button", { name }));
	const field = (await screen.findByRole("textbox", { name: "给 Bunny 写消息" })) as HTMLTextAreaElement;
	assert.equal(field.value, chat.text);
	await screen.findByText("Bot");
	await click("交办");
	assert.equal(field.value, "");
	assert.deepEqual(stored().previous, chat);
	assert.equal(((await screen.findByLabelText("交办给")) as HTMLSelectElement).value, bot);
	await user.type(field, "取消任务");
	await click("交办 · RoamBlocks");
	assert.equal(field.value, chat.text);
	assert.deepEqual(stored(), chat);
	assert.equal(sent.length, 0);
	await click("交办");
	await screen.findByLabelText("交办工作树");
	assert.equal(field.value, "");
	await user.type(field, "测试任务");
	await click("确认交办");
	assert.equal(field.value, "测试任务");
	assert.deepEqual(stored().previous, chat);
	await click("确认交办");
	assert.equal(sent.length, 2);
	assert.deepEqual(sent[0], sent[1]);
	assert.deepEqual(sent[0], {
		kind: "assign",
		request: sent[0].request,
		text: "测试任务",
		treeId: "default",
		botId: bot,
		projectId: project,
	});
	assert.notEqual(sent[0].request, chat.request);
	assert.equal(field.value, chat.text);
	assert.deepEqual(stored(), chat);

	// Before separate drafts, cancelling returned the existing task text to the composer.
	const legacy = { kind: "assign", request: "old", text: "未完成的旧草稿" };
	sessionStorage.setItem(key, JSON.stringify(legacy));
	mount("legacy");
	await screen.findByDisplayValue(legacy.text);
	await click("交办 · RoamBlocks");
	assert.equal(stored().kind, "chat");
	assert.equal(stored().text, legacy.text);
	assert.equal(sent.length, 2);
	assert.deepEqual(page.errors, []);
});
