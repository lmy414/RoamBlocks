import assert from "node:assert/strict";
import { it } from "node:test";
import { allow, constant, BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { type PageStandIns, pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { waitFor } from "@testing-library/dom";
import { Approvals } from "./board.tsx";
import { type Assignment, type Command, type Dashboard, Manager } from "./contract.ts";
import web, { Desk } from "./web.tsx";

const session = ids.session("11111111-1111-7111-8111-111111111111");
const other = ids.session("22222222-2222-7222-8222-222222222222");
const stamp = { createdAt: 1000, updatedAt: 2000 };

function fixture(): Dashboard {
	const task: Assignment = {
		id: "t1",
		space: "s1",
		title: "检查接口",
		role: "worker",
		workerName: "rb-test",
		content: "核对参数",
		userWords: "请先核实",
		doneWhen: ["检查通过"],
		status: "waiting_approval",
		round: 2,
		report: "申请扩大检查范围",
		target: other,
		...stamp,
	};
	return {
		enabled: true,
		spaces: [{ id: "s1", name: "接口", context: "只用假数据", sessions: [], revision: 1, ...stamp }],
		tasks: [
			task,
			{
				...task,
				id: "t2",
				space: "s2",
				title: "核验记录",
				status: "reported",
				target: undefined,
				report: "核验完成",
				worktree: true,
				repo: "repo",
			},
		],
		events: {
			t1: [
				{ seq: 2, round: 2, status: "waiting_approval", createdAt: 2000, data: { text: task.report } },
				{ seq: 1, round: 1, status: "approved", createdAt: 1000, data: { person: "站长", note: "上轮依据" } },
			],
		},
		trees: [
			{
				id: "t2",
				repo: "repo",
				folder: "path",
				base: "base",
				branch: "test",
				status: "ready",
				changes: ["改动文件"],
			},
		],
		memories: [],
	};
}

async function setup(data: Dashboard, run: (command: Command) => Promise<void>, beforeRead?: () => Promise<void>) {
	const page = await pageStandIns(
		{
			tree: {
				workspace: ids.workspace("pi"),
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				children: [
					{ workspace: session, kind: SessionWorkspace.name, name: "总管" },
					{ workspace: other, kind: SessionWorkspace.name, name: "开发" },
				],
			},
			workspaceKinds: [SessionWorkspace],
			address: `/w/${session}`,
			builtIns: [
				"things",
				"transcript",
				"mentions",
				"preferences",
				"coding",
				"chrome",
				"commands",
				"layout",
				"sessions",
			],
			facets: [{ name: "dev.roamblocks.bunny", facet: web }],
			serve: [
				{
					serve(host) {
						host.serve(
							Manager,
							({ session: current }) => ({
								read: async () => {
									await beforeRead?.();
									return current === session
										? data
										: { enabled: false, tasks: [], spaces: [], memories: [], trees: [], events: {} };
								},
								run: async (command) => {
									await run(command);
									return null;
								},
							}),
							{ admit: () => constant(allow({})) },
						);
					},
				},
			],
		},
		ctx,
	);
	return page;
}

function checkErrors(page: PageStandIns) {
	const details = page.errors.slice(0, 5).map((error) => {
		const entries = Array.isArray(error) ? error.slice(0, 4) : [error];
		return entries
			.map((value) => {
				if (value instanceof Error) return `${value.name}: ${value.message.slice(0, 240)}`;
				return typeof value === "string" ? value.slice(0, 240) : typeof value;
			})
			.join(" ");
	});
	assert.equal(page.errors.length, 0, details.join("\n"));
}

function click(page: PageStandIns, name: string) {
	return page.user.click(page.screen.getByRole("button", { name }));
}

it("工作台按会话隔离，筛选、查看事件和工作树，切换三种布局", async () => {
	const page = await setup(fixture(), async () => assert.fail("只读操作"));
	try {
		page.render(<Desk session={session} />);
		const { screen, user } = page;
		await screen.findByText("检查接口");
		assert.equal(screen.getByRole("button", { name: "A 分组" }).getAttribute("aria-pressed"), "true");
		await user.selectOptions(screen.getByLabelText("事项"), "s1");
		await user.selectOptions(screen.getByLabelText("状态"), "waiting_approval");
		await user.type(screen.getByLabelText("查找任务"), "上轮依据");
		assert.equal(!!screen.queryByText("核验记录"), false);
		await user.click(screen.getByText("检查接口"));
		await user.click(screen.getByText("事件时间线 · 2 条"));
		assert.ok(screen.getByText("上轮依据"));
		assert.equal(screen.getAllByText("完整事件数据").length, 2);
		assert.ok(screen.getByText(/决定人\s+站长/));
		assert.equal(
			screen
				.getByText("上轮依据")
				.closest("li")
				?.parentElement?.firstElementChild?.textContent?.includes("上轮依据"),
			true,
		);

		await click(page, "清除筛选");
		await click(page, "B 紧凑");
		await user.click(screen.getByText("核验记录"));
		await user.click(screen.getByText(/工作树 · 可用/));
		assert.ok(screen.getByText("改动文件"));
		await click(page, "C 分栏");
		await user.click(screen.getByRole("button", { name: /核验记录/ }));
		assert.ok(screen.getByText("核验完成"));
		await click(page, "个人记忆");
		await click(page, "新增记忆");
		await user.type(screen.getByLabelText("正文"), "记忆草稿");
		await click(page, "项目 BOT");
		await screen.findByRole("link", { name: "打开会话 开发" });
		assert.equal(!!screen.queryByRole("textbox", { name: "正文" }), false);
		assert.equal(document.activeElement?.closest("[inert]") == null, true);
		assert.equal(!!document.querySelector("[inert] textarea"), true);
		await user.tab();
		assert.equal(document.activeElement?.closest("[inert]") == null, true);
		checkErrors(page);
		await click(page, "个人记忆");
		assert.equal((screen.getByLabelText("正文") as HTMLTextAreaElement).value, "记忆草稿");
		await click(page, "审批中心");
		await user.type(screen.getByLabelText("审批依据（必填）"), "私有草稿");
		await click(page, "批准");
		assert.ok(screen.getByRole("button", { name: "确认批准" }));
		await click(page, "任务看板");
		await click(page, "审批中心");
		assert.equal(!!screen.queryByRole("button", { name: "确认批准" }), false);
		assert.equal((screen.getByLabelText("审批依据（必填）") as HTMLTextAreaElement).value, "");
		await user.type(screen.getByLabelText("审批依据（必填）"), "私有草稿");
		await click(page, "批准");
		page.render(<Desk session={other} />);
		await screen.findByText(/当前会话尚未启用总管/);
		assert.equal(!!screen.queryByText("私有草稿"), false);
		assert.equal(!!screen.queryByRole("button", { name: "确认批准" }), false);
		assert.equal(!!screen.queryByText("检查接口"), false);
		page.render(<Desk session={session} />);
		await screen.findByText("检查接口");
		assert.equal(screen.getByRole("button", { name: "A 分组" }).getAttribute("aria-pressed"), "true");
		await click(page, "个人记忆");
		assert.equal(!!screen.queryByLabelText("正文"), false);
		checkErrors(page);
	} finally {
		await page.close(ctx);
	}
});

it("刷新期间切换审批中心，操作区保持原位并防止提交", async () => {
	const pending = Promise.withResolvers<void>();
	let refreshing = false;
	const page = await setup(
		fixture(),
		async () => assert.fail("禁止提交"),
		async () => {
			if (refreshing) await pending.promise;
		},
	);
	try {
		page.render(<Desk session={session} />);
		const { screen } = page;
		await screen.findByText("检查接口");
		const title = screen.getByText("总管工作台").closest("header");
		const approval = screen.getByRole("button", { name: "审批中心" });
		const layout = screen.getByRole("button", { name: "B 紧凑" });
		refreshing = true;
		await click(page, "刷新");
		assert.equal(screen.getByText("正在同步…").closest("header") === title, true);
		assert.equal(screen.getByRole("button", { name: "审批中心" }) === approval, true);
		assert.equal(screen.getByRole("button", { name: "B 紧凑" }) === layout, true);
		await page.user.click(approval);
		assert.equal(approval.getAttribute("aria-pressed"), "true");
		assert.equal(layout.getAttribute("aria-pressed"), "false");
		const approve = screen.getByRole("button", { name: "批准" });
		assert.equal(approve.hasAttribute("disabled"), true);
		pending.resolve();
		await waitFor(() => assert.equal(approve.hasAttribute("disabled"), false));
		assert.equal(!!screen.queryByText("正在同步…"), false);
		checkErrors(page);
	} finally {
		pending.resolve();
		await page.close(ctx);
	}
});

it("仅待批任务能提交，依据与二次确认必填，冲突可恢复，刷新后显示审批记录", async () => {
	const data = fixture();
	const calls: Command[] = [];
	const page = await setup(data, async (command) => {
		calls.push(command);
		if (calls.length === 1) throw new Error("冲突");
		assert.equal(command.kind, "decide");
		data.tasks[0].status = "denied";
		data.events.t1.push({
			seq: 3,
			round: 2,
			status: "denied",
			createdAt: 3000,
			data: { ...command, person: "站长" },
		});
	});
	try {
		page.render(<Desk session={session} />);
		const { screen, user } = page;
		await screen.findByText("检查接口");
		await click(page, "审批中心");
		assert.ok(screen.getAllByText("申请扩大检查范围")[0]);
		assert.equal(!!screen.queryByText("核验记录"), false);
		await click(page, "批准");
		assert.match(screen.getByRole("alert").textContent ?? "", /依据/);
		await user.type(screen.getByLabelText("审批依据（必填）"), "范围过大");
		await click(page, "批准");
		await waitFor(() => assert.equal(document.activeElement?.getAttribute("aria-label"), "确认审批"));
		await user.tab();
		assert.equal(document.activeElement?.textContent, "取消");
		await user.keyboard("{Escape}");
		assert.equal(document.activeElement?.tagName, "TEXTAREA");
		await click(page, "批准");
		await click(page, "取消");
		assert.equal(calls.length, 0);
		await click(page, "批准");
		await click(page, "确认批准");
		await screen.findByText(/请核对任务状态和轮次/);
		await waitFor(() => assert.equal(screen.getByRole("button", { name: "拒绝" }).hasAttribute("disabled"), false));
		await click(page, "拒绝");
		await click(page, "确认拒绝");
		await screen.findByText("当前没有等待站长决定的委托。");
		assert.deepEqual(
			calls,
			[true, false].map((approve) => ({ kind: "decide", id: "t1", round: 2, approve, note: "范围过大" })),
		);
		await user.click(screen.getByText("审批记录 · 2"));
		assert.ok(screen.getByText("范围过大"));
		assert.equal(!!screen.queryByRole("button", { name: "拒绝" }), false);
		checkErrors(page);
	} finally {
		await page.close(ctx);
	}
});

it("审批面板切换轮次后清空旧确认，忙碌时禁用提交", async () => {
	const page = await setup(fixture(), async () => assert.fail("禁止提交"));
	const data = fixture();
	const props = { session, data, layout: "A" as const, run: async () => assert.fail("禁止提交") };
	try {
		page.render(<Approvals {...props} busy={false} />);
		await page.user.type(await page.screen.findByLabelText("审批依据（必填）"), "依据");
		await click(page, "批准");
		page.render(<Approvals {...props} busy={true} />);
		await waitFor(() => assert.ok(page.screen.getByRole("button", { name: "确认批准" }).hasAttribute("disabled")));
		data.tasks[0].round++;
		page.render(<Approvals {...props} busy={false} />);
		await waitFor(() => assert.equal(!!page.screen.queryByRole("button", { name: "确认批准" }), false));
		await waitFor(() =>
			assert.equal((page.screen.getByLabelText("审批依据（必填）") as HTMLTextAreaElement).value, ""),
		);
		checkErrors(page);
	} finally {
		await page.close(ctx);
	}
});
