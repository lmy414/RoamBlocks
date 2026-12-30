import assert from "node:assert/strict";
import { type TestContext, test } from "node:test";
import { allow, BACKGROUND_CONTEXT, constant, forbidden } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { waitFor, within } from "@testing-library/dom";
import { useState } from "react";
import type { Contact } from "./contacts.ts";
import type { IsolatedRun } from "./contract.ts";
import {
	Bots,
	type ListenerView,
	ProjectNavigation,
	Projects,
	RunConversation,
	type Snapshot,
	type Task,
} from "./contract.ts";
import { IsolatedConversation } from "./isolated-conversation.tsx";
import {
	ListenerPage,
	lastActivity,
	linkedFor,
	RUN_STATES,
	runReason,
	scheduleNote,
	suspendedIssues,
	TaskAccess,
	taskRows,
	taskSchedule,
	treeName,
	treeStatus,
	useIsolatedRuns,
	validBinding,
} from "./navigation.tsx";
import { Rail } from "./people.tsx";

const pi = ids.workspace("pi");
const project = ids.workspace("project");
const otherProject = ids.workspace("other");
const botId = ids.workspace("bot");
const T0 = Date.UTC(2026, 11, 29, 16, 0, 0);
const MIN = 60_000;

const bot: Contact = {
	id: botId,
	direct: botId,
	name: "工程 Bot",
	note: "负责实现",
	folders: [{ project, label: "Demo" }],
};

function task(id: string, over: Partial<Task> = {}): Task {
	return {
		id,
		usesContact: true,
		botId,
		projectId: project,
		botName: "工程 Bot",
		projectName: "RoamBlocks",
		brief: `任务 ${id}`,
		round: 1,
		worker: `worker-${id}`,
		state: "running",
		write: true,
		steps: [],
		...over,
	};
}

const delivered = { issues: [0], automation: { request: "r" }, branch: "bunny/base" };
const tasks: Task[] = [
	task("task-review", {
		brief: "修复侧栏监听",
		state: "review",
		delivery: { ...delivered, issues: [10], branch: "bunny/10", room: { phase: "active", session: "sess-review" } },
	}),
	task("task-ci", {
		brief: "整理工作树",
		state: "review",
		delivery: { ...delivered, issues: [11], branch: "bunny/11", room: { phase: "active", session: "sess-ci" } },
	}),
	task("task-rework", {
		brief: "补充测试",
		round: 2,
		state: "running",
		delivery: { ...delivered, issues: [12], branch: "bunny/12", room: { phase: "active", session: "sess-rework" } },
	}),
	task("task-failed", {
		brief: "执行失败任务",
		state: "running",
		delivery: { ...delivered, issues: [13], branch: "bunny/13", room: { phase: "active", session: "sess-failed" } },
	}),
	task("task-hold", {
		brief: "待决任务",
		state: "blocked",
		delivery: { ...delivered, issues: [14], branch: "bunny/14", room: { phase: "active", session: "sess-hold" } },
	}),
	task("task-archived", {
		brief: "已归档待回收",
		state: "closed",
		delivery: {
			...delivered,
			issues: [15],
			branch: "bunny/15",
			merged: "abc123",
			room: { phase: "archived", session: "sess-archived" },
		},
	}),
	task("task-released", {
		brief: "已回收任务",
		state: "closed",
		delivery: { ...delivered, issues: [16], branch: "bunny/16", released: true },
	}),
	task("task-other", {
		brief: "其他项目任务",
		projectId: otherProject,
		delivery: { ...delivered, issues: [17], branch: "bunny/17", room: { phase: "active", session: "sess-other" } },
	}),
	task("task-legacy", {
		brief: "旧工作树",
		branch: "bunny/legacy",
		treeId: "tree-legacy",
		worker: "legacy-worker",
	}),
];

const log: NonNullable<ListenerView["log"]> = {
	heartbeat: T0 + 5 * MIN,
	lastPoll: T0 + 4 * MIN,
	failures: 0,
	error: "",
	pending: 1,
	events: [
		{
			seq: 1,
			at: T0 + MIN,
			kind: "Issue",
			action: "新建",
			number: 21,
			issue: 0,
			phase: "",
			decision: "派单",
			basis: "Issue 开放，核准范围 2 个文件",
			result: "已处理",
			pending: false,
		},
		{
			seq: 2,
			at: T0 + 3 * MIN,
			kind: "任务受阻",
			action: "",
			number: 0,
			issue: 14,
			phase: "受阻",
			decision: "暂缓",
			basis: "独立审查暂缓",
			result: "待人工决策",
			pending: true,
		},
	],
	jobs: [
		{
			issue: 10,
			round: 1,
			pr: 0,
			phase: "独立审查",
			state: "待验收",
			report: "已回报",
			review: "",
			checks: 0,
			task: "task-review",
			reportedAt: T0 + MIN,
			steps: [
				{ at: T0 + MIN, phase: "执行" },
				{ at: T0 + 2 * MIN, phase: "独立审查" },
			],
		},
		{
			issue: 11,
			round: 1,
			pr: 41,
			phase: "PR 门禁",
			gate: "等 CI",
			state: "待验收",
			report: "已回报",
			review: "",
			checks: 2,
			task: "task-ci",
			steps: [
				{ at: T0 + MIN, phase: "执行" },
				{ at: T0 + 2 * MIN, phase: "PR 门禁" },
			],
		},
		{
			issue: 12,
			round: 2,
			pr: 0,
			phase: "返工",
			state: "执行中",
			report: "已回报",
			review: "返工",
			checks: 0,
			task: "task-rework",
			steps: [
				{ at: T0 + MIN, phase: "执行" },
				{ at: T0 + 2 * MIN, phase: "返工" },
			],
		},
		{
			issue: 13,
			round: 1,
			pr: 0,
			phase: "执行",
			state: "受阻",
			report: "执行失败",
			review: "",
			checks: 0,
			task: "task-failed",
			steps: [{ at: T0 + MIN, phase: "执行" }],
		},
		{
			issue: 14,
			round: 1,
			pr: 0,
			phase: "独立审查",
			state: "受阻",
			report: "已回报",
			review: "暂缓",
			checks: 0,
			task: "task-hold",
			steps: [
				{ at: T0 + MIN, phase: "执行" },
				{ at: T0 + 2 * MIN, phase: "独立审查" },
			],
		},
		{
			issue: 15,
			round: 1,
			pr: 40,
			phase: "已完成",
			state: "已验收",
			report: "已回报",
			review: "通过",
			checks: 1,
			task: "task-archived",
			steps: [
				{ at: T0 + MIN, phase: "执行" },
				{ at: T0 + 2 * MIN, phase: "已完成" },
			],
		},
	],
};

function listenerView(): ListenerView {
	return {
		status: "监听中",
		stages: log.jobs.flatMap((j) =>
			j.task && j.round ? [{ task: j.task, round: j.round, status: j.gate ?? j.phase }] : [],
		),
		log,
	};
}

function snapshot(over: Partial<Snapshot> = {}): Snapshot {
	return {
		root: "desk",
		busy: false,
		messages: [],
		tasks,
		folder: "Demo",
		version: "test",
		notes: "",
		errors: 0,
		directory: {
			bots: [
				{ id: botId, sessions: [], engineering: true, name: "工程 Bot", folders: [{ project, label: "Demo" }] },
			],
		},
		...over,
	};
}

function stubDialog(t: TestContext) {
	const proto = window.HTMLDialogElement.prototype;
	if (!proto.showModal) {
		Object.assign(proto, {
			showModal(this: HTMLDialogElement) {
				this.open = true;
			},
			show(this: HTMLDialogElement) {
				this.open = true;
			},
			close(this: HTMLDialogElement) {
				this.open = false;
			},
		});
		t.after(() => {
			Reflect.deleteProperty(proto, "showModal");
			Reflect.deleteProperty(proto, "show");
			Reflect.deleteProperty(proto, "close");
		});
	}
}

test("任务状态按真实阶段映射，覆盖待审查、等 CI、返工、异常、待决策和待回收", () => {
	const view = listenerView();
	const status = (id: string) => treeStatus(tasks.find((t) => t.id === id)!, view);
	assert.equal(status("task-review"), "待审查");
	assert.equal(status("task-ci"), "等 CI");
	assert.equal(status("task-rework"), "返工中");
	assert.equal(status("task-failed"), "异常");
	assert.equal(status("task-hold"), "待决策");
	assert.equal(status("task-archived"), "待回收");
	// Without a live listener snapshot only the ledger state is known; do not invent a stage.
	assert.equal(treeStatus(tasks.find((t) => t.id === "task-rework")!), "返工中");
	assert.equal(treeStatus(task("manual-review", { state: "review" })), "待验收");
	assert.equal(treeStatus(task("manual-closed", { state: "closed" })), "已验收");
	assert.equal(treeStatus(task("manual-blocked", { state: "blocked" })), "异常");
	assert.equal(treeStatus(task("manual-queue", { state: "queued" })), "排队中");
	assert.equal(treeStatus(task("manual-run", { state: "running" })), "开发中");
	// Completed or merged work stays listed as waiting for safe reclamation.
	assert.equal(
		treeStatus(
			task("done", {
				state: "closed",
				delivery: { ...delivered, issues: [18], branch: "bunny/18", room: { phase: "active", session: "s" } },
			}),
			{ status: "监听中", stages: [{ task: "done", round: 1, status: "已完成" }] },
		),
		"待回收",
	);
	assert.equal(
		treeStatus(
			task("ship", {
				state: "running",
				delivery: { ...delivered, issues: [19], branch: "bunny/19", room: { phase: "active", session: "s2" } },
			}),
			{ status: "监听中", stages: [{ task: "ship", round: 1, status: "交付核验" }] },
		),
		"交付中",
	);
});

test("每棵任务工作树一行，按项目隔离并隐藏已回收记录", () => {
	const rows = taskRows(tasks, bot);
	assert.deepEqual(
		rows.map((t) => t.id),
		["task-review", "task-ci", "task-rework", "task-failed", "task-hold", "task-archived", "task-legacy"],
	);
	assert.equal(taskRows(tasks, { ...bot, direct: ids.workspace("other") }).length, 0);
	assert.equal(treeName(tasks[0]), "工作树 #10 修复侧栏监听");
	assert.equal(lastActivity(log), T0 + 5 * MIN);
	assert.equal(lastActivity(undefined), 0);
	assert.equal(lastActivity({ ...log, heartbeat: 0, lastPoll: 0, events: [], jobs: [log.jobs[0]] }), T0 + 2 * MIN);
});

function rail(
	over: {
		selected?: string[];
		listened?: Contact[];
		focused?: Task[];
		linked?: () => { key: string; project: string; session?: string; name: string; status: string; at?: number }[];
		openLinked?: (row: { key: string }) => void;
		listening?: boolean;
	} = {},
) {
	return (
		<Rail
			id="rail"
			view={snapshot()}
			projects={[project]}
			leave={() => {}}
			install={() => {}}
			list={[bot]}
			active={bot}
			chat={() => {}}
			direct={bot.direct}
			select={() => {}}
			focusTask={(value) => over.focused?.push(value)}
			pickRun={(_bot, run) => (binding) => over.selected?.push(run.id + ":" + binding)}
			listen={(value) => over.listened?.push(value)}
			listening={over.listening ?? false}
			linked={over.linked}
			openLinked={over.openLinked}
			loading={false}
		/>
	);
}

test("侧栏固定监听行显示真实状态和最近活动，任务行覆盖各阶段且只读边界清晰", async (t) => {
	const called: unknown[] = [];
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async (input: unknown) => {
									called.push(input);
									return listenerView();
								},
								task: async () => true,
								runs: async () => [],
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const listened: Contact[] = [];
	const focused: Task[] = [];
	page.render(rail({ listened, focused }));
	const { screen, user } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	await within(list).findByRole("button", { name: /^项目监听 · 监听中 · 最近活动 \d{2}:\d{2}$/ });
	const buttons = within(list).getAllByRole("button");
	// The listener row is fixed as the first indented child: server status plus log timestamps.
	const listener = buttons[0];
	assert.match(listener.getAttribute("aria-label") ?? "", /^项目监听 · 监听中 · 最近活动 \d{2}:\d{2}$/);
	assert.equal(listener.querySelector("time")?.getAttribute("datetime"), new Date(T0 + 5 * MIN).toISOString());
	assert.equal(listener.getAttribute("data-live"), "true");
	assert.ok(called.some((input) => JSON.stringify(input).includes('"detail":true')));
	const labels = buttons.map((b) => b.getAttribute("aria-label") ?? "");
	assert.ok(labels.some((name) => /进入任务会话 工作树 #10 修复侧栏监听 · 待审查/.test(name)));
	assert.ok(labels.some((name) => /工作树 #11 整理工作树 · 等 CI/.test(name)));
	assert.ok(labels.some((name) => /工作树 #12 补充测试 · 返工中/.test(name)));
	assert.ok(labels.some((name) => /工作树 #13 执行失败任务 · 异常/.test(name)));
	assert.ok(labels.some((name) => /工作树 #14 待决任务 · 待决策/.test(name)));
	// Archived trees stay visible as waiting for reclamation, without a session click target.
	assert.equal(within(list).queryByRole("button", { name: /工作树 #15/ }), null);
	const archived = within(list).getByText("已归档待回收");
	const archivedRow = archived.closest("p");
	assert.match(archivedRow?.textContent ?? "", /本机工作树 #15/);
	assert.match(archivedRow?.textContent ?? "", /待回收/);
	// Visible task rows prefer the brief, put the linked issue in the source line once, and keep a full title.
	const reviewTitle = buttons.find((b) => /工作树 #10/.test(b.getAttribute("aria-label") ?? ""))!;
	assert.match(reviewTitle.textContent ?? "", /修复侧栏监听/);
	assert.match(reviewTitle.textContent ?? "", /本机工作树 #10/);
	assert.equal((reviewTitle.textContent?.match(/#10/g) ?? []).length, 1);
	// Legacy running worktree stays visible; released and other-project tasks stay hidden.
	const legacyRow = within(list).getByText("旧工作树").closest("p");
	assert.match(legacyRow?.textContent ?? "", /本机工作树/);
	assert.equal(within(list).queryByText(/#16/), null);
	assert.equal(within(list).queryByText(/#17/), null);
	await user.click(listener);
	assert.deepEqual(
		listened.map((c) => c.id),
		[botId],
	);
	const reviewRow = buttons.find((b) => /工作树 #10/.test(b.getAttribute("aria-label") ?? ""))!;
	await user.click(reviewRow);
	assert.deepEqual(
		focused.map((value) => value.id),
		["task-review"],
	);
	assert.deepEqual(page.errors, []);
});

test("多实例关联行预留接入点：只显示本项目行，打开器接入时回调，不接入时不伪造点击", async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async () => [],
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const opened: string[] = [];
	const source = () => [
		{ key: "ext-1", project, session: "sess-ext", name: "外部会话 甲", status: "待审查", at: T0 + 2 * MIN },
		{ key: "ext-2", project: otherProject, name: "外部会话 乙", status: "待同步" },
	];
	page.render(rail({ linked: source, openLinked: (row) => opened.push(row.key) }));
	const { screen, user } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	const row = await within(list).findByRole("button", { name: /外部会话 甲 · 待审查 · 最近活动/ });
	assert.equal(within(list).queryByText(/外部会话 乙/), null);
	await user.click(row);
	assert.deepEqual(opened, ["ext-1"]);
	assert.deepEqual(
		linkedFor(bot, source).map((r) => r.key),
		["ext-1"],
	);
	assert.deepEqual(linkedFor(bot), []);
	assert.deepEqual(page.errors, []);
});

test("侧栏未接入打开器时，外部关联行只读展示为不可点击文本", async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async () => [],
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	page.render(
		rail({ linked: () => [{ key: "ext", project, session: "sess-ext", name: "外部会话 甲", status: "待审查" }] }),
	);
	const { screen } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	await within(list).findByText(/外部会话 甲/);
	assert.equal(within(list).queryByRole("button", { name: /外部会话 甲/ }), null);
	assert.deepEqual(page.errors, []);
});

test("只在 task 服务授权通过后进入原执行会话，失权后收回内容", { timeout: 20000 }, async (t) => {
	const calls: unknown[] = [];
	let denied = false;
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => listenerView(),
								runs: async () => [],
								openRun: async () => false,
								task: async (input: unknown) => {
									calls.push(input);
									if (denied) throw forbidden("已失权");
									return true;
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const { screen } = page;
	page.render(
		<TaskAccess root="desk" task={tasks[0]}>
			<output>任务会话正文</output>
		</TaskAccess>,
	);
	await screen.findByText("任务会话正文");
	assert.deepEqual(JSON.parse(JSON.stringify(calls[0])), {
		root: "desk",
		botId,
		projectId: project,
		task: "task-review",
		round: 1,
		session: "sess-review",
	});
	// Losing the grant removes the session content and states why.
	denied = true;
	await screen.findByText(/无法核对任务会话/, undefined, { timeout: 8000 });
	assert.equal(screen.queryByText("任务会话正文"), null);
	assert.deepEqual(page.errors, []);
});

test("task 服务拒绝时挂载告警而不渲染会话；归档任务不发 RPC", async (t) => {
	const calls: unknown[] = [];
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => listenerView(),
								runs: async () => [],
								openRun: async () => false,
								task: async (input: unknown) => {
									calls.push(input);
									throw forbidden("拒绝");
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const { screen } = page;
	page.render(
		<TaskAccess root="desk" task={tasks[1]}>
			<output>不应出现的正文</output>
		</TaskAccess>,
	);
	await screen.findByText(/无法核对任务会话/);
	assert.equal(screen.queryByText("不应出现的正文"), null);
	const before = calls.length;
	assert.equal(before, 1);
	page.render(
		<TaskAccess root="desk" task={tasks[5]}>
			<output>归档正文</output>
		</TaskAccess>,
	);
	await screen.findByText(/任务会话不可用/);
	assert.equal(screen.queryByText("归档正文"), null);
	assert.equal(calls.length, before);
	assert.deepEqual(page.errors, []);
});

test("只读监听详情展示脱敏事件、决策依据、派单、回报和关联工作树入口", async (t) => {
	const page = await pageStandIns(
		{ tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" } },
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const focused: Task[] = [];
	const pageView = listenerView();
	page.render(
		<ListenerPage monitor={pageView} rows={taskRows(tasks, bot)} focusTask={(value) => focused.push(value)} />,
	);
	const { screen, user } = page;
	await screen.findByText(/最近活动 \d{2}:\d{2}/);
	assert.ok(screen.getByText("监听中"));
	assert.ok(screen.getByText("GitHub · 只读"));
	assert.ok(screen.getByText("待决策 1 项"));
	await screen.findByText("Issue #21 新建");
	assert.ok(screen.getByText(/决策：派单/));
	assert.ok(screen.getByText(/Issue 开放，核准范围 2 个文件/));
	assert.ok(screen.getByText(/Issue #11 · 第 1 轮 · 已回报/));
	assert.ok(screen.getByText(/PR #41/));
	await screen.findByText(/2 项检查/);
	// Read-only: the only buttons are explicit jumps to the related worktree session.
	assert.equal(screen.queryByRole("textbox"), null);
	for (const button of screen.getAllByRole("button")) assert.match(button.textContent ?? "", /^查看工作树/);
	await user.click(screen.getByRole("button", { name: /查看工作树 #11 整理工作树 的会话/ }));
	assert.deepEqual(
		focused.map((value) => value.id),
		["task-ci"],
	);
	assert.deepEqual(page.errors, []);
});

test("监听详情区分核对中、不可用、状态未知、未启动和同步异常", async (t) => {
	const page = await pageStandIns(
		{ tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" } },
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const { screen } = page;
	page.render(
		<>
			<ListenerPage monitor={{ status: "不可用" }} rows={[]} focusTask={() => {}} />
			<ListenerPage monitor={{ status: "状态未知" }} rows={[]} focusTask={() => {}} />
			<ListenerPage monitor={{ status: "等待启动" }} rows={[]} focusTask={() => {}} />
			<ListenerPage monitor={{ status: "核对中" }} rows={[]} focusTask={() => {}} />
			<ListenerPage
				monitor={{ status: "异常", log: { ...log, error: "GitHub 同步失败", failures: 2 } }}
				rows={[]}
				focusTask={() => {}}
			/>
		</>,
	);
	await screen.findByText(/无法核对监听会话/);
	await screen.findByText(/监听状态暂时无法确认/);
	await screen.findByText(/监听会话尚未启动/);
	await screen.findByText(/正在核对监听会话/);
	await screen.findByText(/GitHub 同步失败 · 连续失败 2 次/);
	assert.deepEqual(page.errors, []);
});

test("隔离会话换版仅显式重连可重新核验，失权拒绝，迟到回执不串写草稿和请求", async (t) => {
	const selected = { root: "desk", botId, projectId: project, id: "dev", binding: runBinding, label: "开发" };
	const reads: (string | undefined)[] = [];
	const sends: { revision: string; requestId: string; text: string }[] = [];
	let current = "first";
	let allowed = true;
	const late = Promise.withResolvers<void>();
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							RunConversation,
							({ root, botId: bot, projectId, id, binding }) => ({
								read: async ({ revision }) => {
									reads.push(revision);
									assert.deepEqual({ root, botId: bot, projectId, id, binding, label: "开发" }, selected);
									if (!allowed || (revision && revision !== current)) throw forbidden("拒绝");
									return {
										revision: current,
										messages: [{ role: "assistant" as const, text: current }],
										canSend: true,
										canStop: false,
										busy: true,
									};
								},
								send: async (input) => {
									sends.push(input);
									if (sends.length === 1) await late.promise;
									return null;
								},
								stop: async () => null,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	t.after(() => late.resolve());
	const { screen, user } = page;
	page.render(<IsolatedConversation selected={selected} drafts={new Map()} />);
	await screen.findByText("first");
	const input = screen.getByRole("textbox") as HTMLTextAreaElement;
	const send = () => user.click(screen.getByRole("button", { name: "发送消息" }));
	const reconnect = () => user.click(screen.getByRole("button", { name: "重新连接" }));
	await user.type(input, "跟进");
	await send();
	await waitFor(() => assert.equal(sends.length, 1));
	current = "second";
	await screen.findByRole("button", { name: "重新连接" }, { timeout: 4000 });
	assert.equal(reads.at(-1), "first");
	assert.equal(input.value, "");
	assert.ok(input.readOnly);
	late.resolve();
	allowed = false;
	const count = reads.length;
	await reconnect();
	await waitFor(() => assert.deepEqual(reads.slice(count), [undefined]));
	await screen.findByRole("button", { name: "重新连接" });
	assert.ok(input.readOnly && !input.value && !screen.queryByText("second"));
	allowed = true;
	await reconnect();
	await screen.findByText("second");
	assert.equal(reads[count + 1], undefined);
	assert.ok(!input.readOnly && !input.value && !screen.queryByText(/未确认送达/));
	assert.equal(sends.length, 1);
	await user.type(input, "跟进");
	await send();
	await waitFor(() => assert.equal(sends.length, 2));
	assert.equal(sends[1].revision, "second");
	assert.ok(sends[1].requestId && sends[1].requestId !== sends[0].requestId);
	current = "first";
	await screen.findByRole("button", { name: "重新连接" }, { timeout: 4000 });
	assert.equal(reads.at(-1), "second");
	await reconnect();
	await screen.findByText(/未确认送达/);
	assert.equal(input.value, "跟进");
	assert.equal(sends.length, 2);
	await send();
	await waitFor(() => assert.equal(input.value, ""));
	assert.deepEqual(sends[2], sends[0]);
	assert.deepEqual(page.errors, []);
});

test("从主聊进入隔离会话、监听和任务会话后返回主聊与 Bunny，草稿保留且校验失败有边界", async (t) => {
	const calls: { requestId: string; revision: string }[] = [];
	let stopped = "";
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
						children: [{ workspace: botId, kind: ids.kind("pi.sessions.session"), name: "工程 Bot" }],
					},
				],
			},
			builtIns: ["things"],
			selections: [
				{ selection: Bots, workspace: pi, rows: [botId] },
				{ selection: Projects, workspace: pi, rows: [project] },
			],
			serve: [
				{
					serve: (host) =>
						host.serve(
							RunConversation,
							({ id, binding }) => ({
								read: async () => {
									if (binding !== (id === "dev" ? runBinding : "c".repeat(64))) throw forbidden("已变更");
									return {
										revision: `revision-${id}`,
										messages: [
											{ role: "assistant" as const, text: id === "dev" ? "开发消息" : "集成消息" },
											{ role: "tool" as const, text: "check · 执行中" },
										],
										canSend: true,
										canStop: true,
										busy: true,
									};
								},
								send: async (input) => {
									calls.push(input);
									if (calls.length === 1) throw forbidden("回执不明");
									return null;
								},
								stop: async ({ revision }) => {
									stopped = revision;
									return null;
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => listenerView(),
								runs: async () => [
									{
										id: "dev",
										label: "开发",
										state: "working" as const,
										issue: 33,
										canOpen: true,
										binding: runBinding,
									},
									{
										id: "integration",
										label: "集成",
										state: "working" as const,
										issue: 33,
										canOpen: true,
										binding: "c".repeat(64),
									},
								],
								openRun: async () => true,
								task: async (input: { session?: string }) => {
									if (input.session === "sess-review") return true;
									throw forbidden("拒绝");
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	stubDialog(t);
	const { Conversation } = await import("./web.tsx");
	const { screen, user } = page;
	page.render(
		<Conversation pi={pi} leave={() => {}} install={() => {}} error="" send={async () => true} view={snapshot()} />,
	);
	const draft = (await screen.findByRole("textbox", { name: "给 Bunny 写消息" })) as HTMLTextAreaElement;
	await user.type(draft, "未发送的草稿");
	const stored = () => JSON.parse(sessionStorage.getItem("roamblocks:desk") ?? "null");
	assert.equal(stored().text, "未发送的草稿");
	// Re-select an exact registered target, keeping a failed delivery retryable once.
	const choose = async (name: string) => {
		await user.click(await screen.findByRole("button", { name: new RegExp(`^隔离会话 ${name} ·`) }));
		await screen.findByRole("heading", { name: `${name} · 隔离 Pi` });
		return (await screen.findByRole("textbox", { name: `给${name}发送消息` })) as HTMLTextAreaElement;
	};
	const first = await choose("开发");
	await screen.findByText("开发消息");
	await screen.findByText("check · 执行中");
	await user.type(first, "跟进文本");
	await user.click(screen.getByRole("button", { name: "发送消息" }));
	await screen.findByText(/未确认送达/);
	const second = await choose("集成");
	await screen.findByText("集成消息");
	assert.equal(second.value, "");
	assert.equal(screen.queryByText("开发消息"), null);
	await user.type(second, "集成草稿");
	const again = await choose("开发");
	await screen.findByText(/未确认送达/);
	assert.equal(again.value, "跟进文本");
	await user.click(screen.getByRole("button", { name: "发送消息" }));
	await waitFor(() => assert.equal(again.value, ""));
	assert.equal(calls.length, 2);
	assert.deepEqual(calls[1], calls[0]);
	assert.ok(calls[0].requestId);
	assert.equal(calls[0].revision, "revision-dev");
	await user.click(screen.getByRole("button", { name: "停止" }));
	await waitFor(() => assert.equal(stopped, "revision-dev"));
	const back = await choose("集成");
	await screen.findByText("集成消息");
	assert.equal(back.value, "集成草稿");
	assert.equal(stored().text, "未发送的草稿");
	// Enter the fixed listener row; Bunny's draft is kept in storage and the composer is restored on return.
	await user.click(await screen.findByRole("button", { name: /^项目监听 · 监听中/ }));
	await screen.findByRole("heading", { name: "项目监听" });
	assert.ok(screen.getByRole("button", { name: "返回主聊" }));
	assert.equal(stored().text, "未发送的草稿");
	// Clicking a task row is gated by the task RPC: denied sessions never show their content.
	await user.click(await screen.findByRole("button", { name: /进入任务会话 工作树 #11/ }));
	await screen.findByText(/无法核对任务会话/);
	// An authorized task session shows its own header and can return to the main chat.
	await user.click(await screen.findByRole("button", { name: /进入任务会话 工作树 #10/ }));
	await screen.findByText(/工作树 #10 修复侧栏监听 · 待审查/);
	assert.ok(document.querySelector("[data-rb-direct]"));
	assert.ok(screen.getByRole("button", { name: "返回主聊" }));
	await user.click(screen.getByRole("button", { name: "返回主聊" }));
	await waitFor(() => assert.equal(screen.queryByText(/工作树 #10 修复侧栏监听 · 待审查/), null));
	// Return to Bunny: the composer draft is restored and the session highlight clears.
	await user.click(screen.getByRole("button", { name: "返回 Bunny" }));
	const restored = (await screen.findByRole("textbox", { name: "给 Bunny 写消息" })) as HTMLTextAreaElement;
	assert.equal(restored.value, "未发送的草稿");
	assert.deepEqual(page.errors, []);
});

const runBinding = "b".repeat(64);

test("隔离运行只接受关联标识，拒绝跳转地址，状态和原因按真实值展示", () => {
	assert.equal(validBinding(runBinding), true);
	for (const bad of [
		null,
		undefined,
		"",
		"http://127.0.0.1:4321/at/w/x",
		"file:///x",
		"https://example.org",
		"x".repeat(64),
	]) {
		assert.equal(validBinding(bad), false);
	}
	assert.deepEqual(RUN_STATES, {
		working: "执行中",
		verifying: "验证中",
		reviewing: "审查中",
		waiting: "等待中",
		decision: "待决策",
		stalled: "停滞",
		failed: "失败",
		idle: "空闲",
		offline: "离线",
		unknown: "状态未知",
	});
	const base: IsolatedRun = { id: "a", issue: 1, label: "甲", state: "working", canOpen: true };
	assert.equal(runReason(base), "");
	assert.match(runReason({ ...base, state: "offline", canOpen: false }), /心跳过期/);
	assert.match(runReason({ ...base, state: "unknown", canOpen: false }), /无有效状态/);
	assert.match(runReason({ ...base, canOpen: false }), /不可打开/);
	assert.deepEqual([...suspendedIssues(log)], [14]);
	assert.deepEqual([...suspendedIssues(undefined)], []);
});

test("隔离执行按会话分行显示真实短名、状态、最近活动、来源，离线行停用并显示原因", async (t) => {
	const scopeCalls: unknown[] = [];
	const selected: string[] = [];
	const openCalls: unknown[] = [];
	const runs: IsolatedRun[] = [
		{
			id: "run-a",
			issue: 20,
			label: "隔离甲",
			state: "working",
			lastActivity: T0 + 2 * MIN,
			canOpen: true,
			binding: runBinding,
		},
		{
			id: "run-b",
			issue: 20,
			label: "隔离乙",
			state: "reviewing",
			lastActivity: T0 + MIN,
			canOpen: true,
			binding: "a".repeat(64),
		},
		{ id: "run-c", issue: 21, label: "隔离丙", state: "decision", canOpen: true, binding: "d".repeat(64) },
		{ id: "run-off", issue: 22, label: "隔离丁", state: "offline", lastActivity: T0 + MIN, canOpen: false },
		{ id: "run-unk", issue: 23, label: "隔离戊", state: "unknown", canOpen: false },
		{
			id: "run-fail",
			issue: 24,
			label: "隔离己",
			state: "failed",
			lastActivity: T0 + 3 * MIN,
			canOpen: true,
			binding: "e".repeat(64),
		},
	];
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => listenerView(),
								task: async () => true,
								runs: async (input: unknown) => {
									scopeCalls.push(input);
									return runs;
								},
								openRun: async (input: unknown) => {
									openCalls.push(input);
									return true;
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const opened = t.mock.method(window, "open", () => null);
	page.render(rail({ selected }));
	const { screen, user } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	const first = await within(list).findByRole("button", {
		name: /隔离会话 隔离甲 · Issue #20 · 执行中 · 来源 隔离 Pi · 最近活动 \d{2}:\d{2}/,
	});
	assert.deepEqual(JSON.parse(JSON.stringify(scopeCalls[0])), { root: "desk", botId, projectId: project });
	// Same Issue keeps separate rows; every row shows source, state, last activity and short name.
	assert.ok(within(list).getByRole("button", { name: /隔离会话 隔离乙 · Issue #20 · 审查中 · 来源 隔离 Pi/ }));
	assert.ok(within(list).getByRole("button", { name: /隔离会话 隔离丙 · Issue #21 · 待决策 · 来源 隔离 Pi/ }));
	assert.ok(within(list).getByRole("button", { name: /隔离会话 隔离己 · Issue #24 · 失败 · 来源 隔离 Pi/ }));
	assert.ok(first.querySelector("time"));
	assert.match(first.textContent ?? "", /隔离甲/);
	assert.match(first.textContent ?? "", /隔离 Pi #20/);
	assert.equal((first.textContent?.match(/#20/g) ?? []).length, 1);
	// Offline and unknown rows are disabled with the real reason, never a clickable dead end.
	assert.equal(within(list).queryByRole("button", { name: /隔离丁/ }), null);
	const offline = within(list)
		.getByText(/心跳过期，无法打开/)
		.closest("p");
	assert.match(offline?.textContent ?? "", /隔离丁/);
	assert.match(offline?.textContent ?? "", /离线/);
	assert.match(offline?.textContent ?? "", /隔离 Pi/);
	assert.equal(within(list).queryByRole("button", { name: /隔离戊/ }), null);
	const unknown = within(list)
		.getByText(/无有效状态，无法打开/)
		.closest("p");
	assert.match(unknown?.textContent ?? "", /隔离戊/);
	assert.match(unknown?.textContent ?? "", /状态未知/);
	// The listener row stays above every other row.
	assert.match(within(list).getAllByRole("button")[0].getAttribute("aria-label") ?? "", /^项目监听/);
	// A fresh resolution selects the original run in the desk. Never navigate to a signed-out origin.
	await user.click(first);
	await waitFor(() => assert.deepEqual(selected, ["run-a:" + runBinding]));
	assert.deepEqual(JSON.parse(JSON.stringify(openCalls[0])), {
		root: "desk",
		botId,
		projectId: project,
		id: "run-a",
		binding: runBinding,
	});
	assert.equal(opened.mock.callCount(), 0);
	assert.deepEqual(page.errors, []);
});

test("点击 openRun 拒绝旧标识时不打开，清掉旧行并显示真实原因", async (t) => {
	let cleared = false;
	let runsCalls = 0;
	let openCalls = 0;
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async () => {
									runsCalls++;
									return cleared
										? []
										: [
												{
													id: "run-a",
													issue: 20,
													label: "隔离甲",
													state: "working",
													canOpen: true,
													binding: runBinding,
												},
											];
								},
								openRun: async () => {
									openCalls++;
									cleared = true;
									return false;
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const opened = t.mock.method(window, "open", () => null);
	page.render(rail());
	const { screen, user } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	const row = await within(list).findByRole("button", { name: /隔离会话 隔离甲/ });
	const before = runsCalls;
	await user.click(row);
	await within(list).findByText(/无法打开：隔离端离线或已失权/);
	assert.equal(opened.mock.callCount(), 0);
	assert.equal(openCalls, 1);
	// Refresh after a failed open drops the stale green row; the reason stays visible.
	await waitFor(() => assert.ok(runsCalls > before));
	await waitFor(() => assert.equal(within(list).queryByText(/隔离甲/), null));
	assert.ok(within(list).getByText(/无法打开：隔离端离线或已失权/));
	assert.deepEqual(page.errors, []);
});

test("登记行标识不合法时不打开并显示原因，行可再次尝试", async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async () => [
									{ id: "run-a", issue: 20, label: "隔离甲", state: "working", canOpen: true, binding: "bad" },
								],
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const opened = t.mock.method(window, "open", () => null);
	page.render(rail());
	const { screen, user } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	await user.click(await within(list).findByRole("button", { name: /隔离会话 隔离甲/ }));
	await within(list).findByText(/隔离会话标识无效，未打开/);
	assert.equal(opened.mock.callCount(), 0);
	// Nothing opened, but a later fresh read may still retry instead of locking the row forever.
	await within(list).findByRole("button", { name: /隔离会话 隔离甲/ });
	assert.deepEqual(page.errors, []);
});

test("隔离运行刷新失败或切换项目时清除旧状态，不保留上一个项目的绿灯", async () => {
	let mode: "ok" | "fail" | "wait" = "ok";
	let release: (() => void) | undefined;
	const otherBot: Contact = {
		...bot,
		id: ids.workspace("bot-2"),
		direct: ids.workspace("bot-2"),
		folders: [{ project: otherProject, label: "Other" }],
	};
	function Probe({ root, current, interval }: { root: string; current: Contact; interval: number }) {
		const view = useIsolatedRuns(root, current, interval);
		const label =
			view.status === "ready"
				? view.rows.map((r) => r.id).join(",")
				: view.status === "unavailable"
					? view.reason
					: "loading";
		return <output data-status={view.status}>{label}</output>;
	}
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async (scope: { projectId?: string }) => {
									if (scope.projectId === otherProject) {
										if (mode === "wait") {
											await new Promise<void>((resolve) => {
												release = resolve;
											});
											return [{ id: "run-other", issue: 30, label: "隔离他", state: "idle", canOpen: true }];
										}
										if (mode === "fail") throw forbidden("失权");
										return [{ id: "run-a", issue: 20, label: "隔离甲", state: "working", canOpen: true }];
									}
									if (mode === "fail") throw forbidden("失权");
									return [{ id: "run-a", issue: 20, label: "隔离甲", state: "working", canOpen: true }];
								},
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	try {
		const { screen, user } = page;
		function Host() {
			const [current, pick] = useState(bot);
			return (
				<>
					<button type="button" onClick={() => pick(otherBot)}>
						切换
					</button>
					<Probe root="desk" current={current} interval={40} />
				</>
			);
		}
		page.render(<Host />);
		await waitFor(() => assert.equal(document.querySelector("output")?.textContent, "run-a"));
		// A failed periodic refresh removes the old rows instead of keeping the previous state.
		mode = "fail";
		await waitFor(
			() => {
				assert.equal(document.querySelector("output")?.getAttribute("data-status"), "unavailable");
				assert.equal(document.querySelector("output")?.textContent, "无法核对隔离运行，已隐藏旧状态");
			},
			{ timeout: 3000 },
		);
		mode = "ok";
		await waitFor(() => assert.equal(document.querySelector("output")?.textContent, "run-a"), { timeout: 3000 });
		// Switching project must not paint the previous project's rows while the new read waits.
		mode = "wait";
		await user.click(screen.getByRole("button", { name: "切换" }));
		assert.equal(document.querySelector("output")?.getAttribute("data-status"), "loading");
		assert.equal(document.querySelector("output")?.textContent, "loading");
		release?.();
		await waitFor(() => assert.equal(document.querySelector("output")?.textContent, "run-other"));
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(BACKGROUND_CONTEXT);
	}
});

test("暂缓匹配绑定 Bot、项目与 Issue，监听未知时自动单保留本地状态并标调度未知", () => {
	const view = listenerView();
	const scope = { botId, projectId: project };
	const held = tasks.find((t) => t.id === "task-hold")!;
	const normal = tasks.find((t) => t.id === "task-review")!;
	assert.equal(taskSchedule(held, scope, view), "suspended");
	// Same issue in another project or Bot never inherits this project's hold.
	assert.equal(taskSchedule(held, { ...scope, projectId: otherProject }, view), "unknown");
	assert.equal(taskSchedule(held, { ...scope, botId: ids.workspace("other-bot") }, view), "unknown");
	assert.equal(taskSchedule(held, undefined, view), "unknown");
	assert.equal(taskSchedule(normal, scope, view), "known");
	// An unhealthy or unrefreshed listener is unknown, never a normal green automatic task.
	assert.equal(taskSchedule(held, scope, { ...view, status: "异常" }), "unknown");
	assert.equal(taskSchedule(held, scope, { ...view, status: "心跳超时" }), "unknown");
	assert.equal(taskSchedule(held, scope, { status: "状态未知" }), "unknown");
	assert.equal(taskSchedule(held, scope, { status: "未启用" }), "unknown");
	// Manual tasks are not scheduled by the loop and keep their local state alone.
	const manual = task("manual", {
		state: "running",
		delivery: { issues: [14], branch: "bunny/manual", room: { phase: "active", session: "sess-manual" } },
	});
	assert.equal(taskSchedule(manual, scope, view), "known");
	assert.equal(taskSchedule(manual, scope, { status: "不可用" }), "known");
	assert.equal(scheduleNote(held, view), "调度暂缓");
	assert.equal(scheduleNote(normal, view), "");
	assert.equal(scheduleNote(held, { status: "不可用" }), "调度未知");
	assert.equal(scheduleNote(held, undefined), "调度未知");
	assert.equal(scheduleNote(manual, { status: "不可用" }), "");
});

test("监听不可用时侧栏自动单保留本地执行状态并明确调度未知", async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => {
									throw forbidden("监听不可用");
								},
								task: async () => true,
								runs: async () => [],
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	page.render(rail());
	const { screen } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	// The listener row keeps its full title, status, source and a readable missing-activity default.
	const listener = await within(list).findByRole("button", { name: /^项目监听 · 不可用 · 暂无活动记录$/ });
	assert.match(listener.textContent ?? "", /项目监听/);
	assert.match(listener.textContent ?? "", /无法核对监听会话/);
	assert.match(listener.textContent ?? "", /GitHub/);
	assert.match(listener.textContent ?? "", /暂无活动记录/);
	// The local review state remains, and the unknown schedule is stated instead of looking normal.
	await within(list).findByRole("button", { name: /工作树 #11 整理工作树 · 待审查 · 调度未知/ });
	const legacy = within(list).getByText("旧工作树").closest("p");
	assert.match(legacy?.textContent ?? "", /本机工作树/);
	assert.match(legacy?.textContent ?? "", /开发中/);
	assert.doesNotMatch(legacy?.textContent ?? "", /调度/);
	assert.equal(within(list).queryByRole("button", { name: /调度暂缓/ }), null);
	assert.deepEqual(page.errors, []);
});

test("openRun 失败后新一轮读取恢复可点时，行不再被旧结果永久禁用", async (t) => {
	let openCalls = 0;
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async () => [
									{
										id: "run-a",
										issue: 20,
										label: "隔离甲",
										state: "working",
										canOpen: true,
										binding: runBinding,
									},
								],
								openRun: async () => {
									openCalls++;
									return openCalls > 1;
								},
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	const opened = t.mock.method(window, "open", () => null);
	const selected: string[] = [];
	page.render(rail({ selected }));
	const { screen, user } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	const row = await within(list).findByRole("button", { name: /隔离会话 隔离甲/ });
	await user.click(row);
	await waitFor(() => assert.equal(openCalls, 1));
	await within(list).findByText(/无法打开：隔离端离线或已失权/);
	// The next fresh read still reports canOpen, so the row stays clickable without switching project.
	const again = await within(list).findByRole("button", { name: /隔离会话 隔离甲/ });
	await user.click(again);
	await waitFor(() => assert.deepEqual(selected, ["run-a:" + runBinding]));
	assert.equal(opened.mock.callCount(), 0);
	await waitFor(() => assert.equal(within(list).queryByText(/无法打开：隔离端离线或已失权/), null));
	assert.deepEqual(page.errors, []);
});

test("仅外部关联行时联系人也提供 aria-controls 指向对应列表", async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: pi, kind: ids.kind("pi.things.pi"), name: "Test" },
			serve: [
				{
					serve: (host) =>
						host.serve(
							ProjectNavigation,
							() => ({
								listener: async () => ({ status: "未启用" }),
								task: async () => true,
								runs: async () => [],
								openRun: async () => false,
							}),
							{ admit: () => constant(allow({})), untraced: true },
						),
				},
			],
		},
		BACKGROUND_CONTEXT,
	);
	t.after(() => page.close(BACKGROUND_CONTEXT));
	page.render(
		<Rail
			id="rail"
			view={snapshot({ tasks: [], directory: { bots: [] } })}
			leave={() => {}}
			install={() => {}}
			list={[bot]}
			active={bot}
			chat={() => {}}
			direct={bot.direct}
			select={() => {}}
			focusTask={() => {}}
			listen={() => {}}
			listening={false}
			linked={() => [{ key: "ext", project, name: "外部会话 甲", status: "待审查" }]}
			loading={false}
		/>,
	);
	const { screen } = page;
	const list = await screen.findByRole("list", { name: "工程 Bot 的会话" });
	assert.ok(list.id);
	const contact = screen.getAllByRole("button").find((el) => el.getAttribute("aria-controls") === list.id);
	assert.ok(contact, "联系人按钮应通过 aria-controls 指向仅含外部关联行的列表");
	assert.deepEqual(page.errors, []);
});
