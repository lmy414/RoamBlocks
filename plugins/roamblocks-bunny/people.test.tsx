import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx, MyMarks } from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { fireEvent, getByRole, waitFor, within } from "@testing-library/dom";
import type { Command, Dashboard } from "./contract.ts";
import { People } from "./people.tsx";

const pi = ids.workspace("pi");
const lead = ids.session("11111111-1111-7111-8111-111111111111");
const first = ids.session("22222222-2222-7222-8222-222222222222");
const second = ids.session("33333333-3333-7333-8333-333333333333");
const third = ids.session("44444444-4444-7444-8444-444444444444");
const mark = "dev.roamblocks.lead.bot";
const kind = SessionWorkspace.name;
const tree = {
	workspace: pi,
	kind: ids.kind("pi.things.pi"),
	name: "Pi",
	children: [
		{ workspace: first, name: "开发", kind, marks: { [mark]: true } },
		{
			workspace: ids.workspace("55555555-5555-7555-8555-555555555555"),
			name: "产品",
			kind: Project.name,
			children: [
				{ workspace: second, name: "设计", kind },
				{ workspace: third, name: "验收", kind },
			],
		},
	],
};

function dashboard(): Dashboard {
	return {
		enabled: true,
		spaces: [{ id: "one", name: "迁移", context: "", sessions: [], revision: 1, createdAt: 1, updatedAt: 1 }],
		tasks: [],
		events: {},
		memories: [],
		trees: [],
	};
}

async function open(empty = false) {
	return pageStandIns(
		{
			tree: empty ? { ...tree, children: [] } : tree,
			workspaceKinds: [Project, SessionWorkspace],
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
			address: `/w/${lead}`,
		},
		ctx,
	);
}

function control(name: string, parent = document.body) {
	return getByRole(parent, "button", { name }) as HTMLButtonElement;
}

it("三种布局读取原生会话与实时标记，搜索项目并回到原会话", async () => {
	const page = await open();
	const props = { session: lead, data: dashboard(), busy: false, run: async () => {} };
	try {
		page.behavior.setViewport({ width: 320, height: 720, phone: true }, "dark");
		for (const layout of ["A", "B", "C"] as const) {
			page.render(<People {...props} layout={layout} />);
			await waitFor(() => assert.equal(document.querySelectorAll("a").length, 3));
			await waitFor(() => assert.equal(document.querySelector(`[data-layout="${layout}"]`) !== null, true));
			const bots = getByRole(document.body, "region", { name: "项目 BOT" });
			assert.match(bots.textContent ?? "", /开发/);
			assert.ok(getByRole(bots, "link").getAttribute("href")?.endsWith(`/w/${first}`));
		}
		const search = getByRole(document.body, "searchbox");
		fireEvent.change(search, { target: { value: "产品" } });
		await waitFor(() => assert.equal(document.querySelectorAll("a").length, 2));
		fireEvent.change(search, { target: { value: "无结果" } });
		await waitFor(() => assert.match(document.body.textContent ?? "", /没有匹配/));
		fireEvent.change(search, { target: { value: "设计" } });
		await waitFor(() => assert.ok(control("设为 BOT")));
		control("设为 BOT").focus();
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.ok(control("取消 BOT")));
		assert.deepEqual(
			page.log.calls.filter((call) => call.contract === MyMarks.name).map((call) => call.args),
			[{ workspace: second, row: second, mark, value: true }],
		);
		await page.user.click(control("取消 BOT"));
		await page.user.click(control("返回"));
		assert.equal(page.log.calls.filter((call) => call.contract === MyMarks.name).length, 1);
		await page.user.click(control("取消 BOT"));
		await page.user.click(control("确认取消 BOT"));
		await waitFor(() => assert.ok(control("设为 BOT")));
		assert.deepEqual(page.log.calls.filter((call) => call.contract === MyMarks.name)[1].args, {
			workspace: second,
			row: second,
			mark,
			value: false,
		});
		page.behavior.setMark(second, mark, true);
		await waitFor(() => assert.ok(control("取消 BOT")));
		page.render(<People {...props} session={third} layout="C" />);
		await waitFor(() => assert.equal(document.querySelectorAll("a").length, 2));
		assert.equal((getByRole(document.body, "searchbox") as HTMLInputElement).value, "");
		await page.user.click(getByRole(document.body, "link", { name: "打开会话 开发" }));
		await waitFor(() => assert.ok(page.history.url.includes(`/w/${first}`)));
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});

it("绑定失败保留选择，解除绑定需要确认，操作独立于个人标记", async () => {
	const page = await open();
	const commands: Command[] = [];
	const data = dashboard();
	data.tasks.push({
		id: "task",
		space: "one",
		title: "整理回归结果",
		target: first,
		role: "worker",
		workerName: "BOT",
		content: "",
		userWords: "",
		doneWhen: [],
		status: "reported",
		round: 1,
		createdAt: 1,
		updatedAt: 1,
	});
	const run = async (command: Command) => {
		commands.push(command);
		if (commands.length === 1) throw new Error("无权绑定");
		if (command.kind === "link") data.spaces[0].sessions = command.remove ? [] : [command.session];
	};
	try {
		page.render(<People session={lead} data={data} layout="A" busy={false} run={run} />);
		const bots = await waitFor(() => getByRole(document.body, "region", { name: "项目 BOT" }));
		assert.match(bots.textContent ?? "", /迁移 · 整理回归结果/);
		const picker = within(bots).getByRole("combobox") as HTMLSelectElement;
		fireEvent.change(picker, { target: { value: "one" } });
		await page.user.click(control("绑定事项", bots));
		await waitFor(() => assert.match(getByRole(document.body, "alert").textContent ?? "", /无权绑定/));
		assert.equal(picker.value, "one");
		await page.user.click(control("绑定事项", bots));
		await waitFor(() => assert.ok(control("解除绑定", bots)));
		await page.user.click(control("解除绑定", bots));
		assert.equal(commands.length, 2);
		await page.user.click(control("确认解除绑定", bots));
		await waitFor(() => assert.ok(control("绑定事项", bots)));
		const link = { kind: "link", id: "one", session: first, remove: false };
		assert.deepEqual(commands, [link, link, { ...link, remove: true }]);
		assert.ok(control("取消 BOT", bots));
		assert.equal(page.log.calls.filter((call) => call.contract === MyMarks.name).length, 0);
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});

it("未启用、空目录和标记不可用时给出反馈，创建失败重试沿用请求编号", async () => {
	const page = await open(true);
	const data = dashboard();
	const calls: Command[] = [];
	const run = async (command: Command) => {
		calls.push(command);
		if (calls.length === 1) throw new Error("创建失败");
	};
	const props = { session: lead, layout: "B" as const, busy: false, run };
	try {
		page.behavior.failHolds(MyMarks, "拒绝访问");
		page.render(<People {...props} data={{ ...data, enabled: false }} />);
		await waitFor(() => assert.match(document.body.textContent ?? "", /未启用/));
		assert.equal(page.log.calls.length, 0);
		page.render(<People {...props} data={data} />);
		await waitFor(() => assert.match(document.body.textContent ?? "", /暂无可访问的会话/));
		await waitFor(() => assert.match(document.body.textContent ?? "", /个人标记不可用/));
		const field = getByRole(document.body, "textbox", { name: "事项名称" }) as HTMLInputElement;
		fireEvent.change(field, { target: { value: "新事项" } });
		await page.user.click(control("创建事项"));
		await waitFor(() => assert.match(getByRole(document.body, "alert").textContent ?? "", /创建失败/));
		assert.equal(field.value, "新事项");
		await page.user.click(control("创建事项"));
		await waitFor(() => assert.equal(field.value, ""));
		assert.equal(calls.length, 2);
		assert.deepEqual(calls[0], calls[1]);
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});
