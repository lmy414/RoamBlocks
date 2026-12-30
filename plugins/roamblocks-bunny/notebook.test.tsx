import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useState } from "react";
import type { Command, Dashboard, Memory } from "./contract.ts";
import { Notebook } from "./notebook.tsx";

const session = ids.session("11111111-1111-7111-8111-111111111111");
const other = ids.session("22222222-2222-7222-8222-222222222222");
const first: Memory = {
	id: "a",
	title: "个人偏好",
	text: "<b>纯文本</b>",
	tags: ["习惯"],
	pinned: true,
	revision: 2,
	createdAt: 1,
	updatedAt: 3,
	source: "explicit",
};
const second: Memory = {
	...first,
	id: "b",
	title: "个人笔记",
	text: "简洁",
	tags: ["习惯", "写作"],
	pinned: false,
	revision: 1,
};
const project: Memory = { ...second, id: "c", title: "项目规划", space: "project" };
const data: Dashboard = {
	enabled: true,
	memories: [second, project, first],
	spaces: [{ id: "project", name: "研发", context: "", sessions: [], revision: 1, createdAt: 1, updatedAt: 1 }],
	tasks: [],
	events: {},
	trees: [],
};

type Page = Awaited<ReturnType<typeof pageStandIns>>;
type Options = { data?: Dashboard; layout?: "A" | "B" | "C"; session?: typeof session; busy?: boolean };
async function panel(
	test: (page: Page, calls: Command[], update: (options: Options) => void) => Promise<void>,
	fail = false,
) {
	const page = await pageStandIns({ builtIns: ["things", "transcript", "mentions", "preferences", "sessions"] }, ctx);
	const calls: Command[] = [];
	let update: (options: Options) => void = () => {};
	async function run(command: Command) {
		calls.push(command);
		if (fail) throw new Error("记忆版本冲突，请重新读取");
	}
	function Probe() {
		const [options, setOptions] = useState<Options>({});
		update = setOptions;
		return <Notebook session={session} data={data} layout="A" busy={false} run={run} {...options} />;
	}
	try {
		page.render(<Probe />);
		await page.screen.findByText("新增记忆");
		await test(page, calls, update);
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
}

it("三种布局按范围隔离，搜索标签和正文，纯文本显示", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		const search = screen.getByRole("searchbox");
		assert.ok(screen.getByText("<b>纯文本</b>"));
		assert.equal(Boolean(document.querySelector("b")), false);
		assert.ok(screen.getByText("来源 明确记录 · 版本 2"));
		assert.equal(Boolean(screen.queryByText("项目规划")), false);
		await user.type(search, "写作");
		assert.equal(Boolean(screen.queryByText("<b>纯文本</b>")), false);
		await user.clear(search);
		await user.type(search, "纯文本");
		assert.equal(Boolean(screen.queryByText("简洁")), false);
		await user.clear(search);
		update({ layout: "B" });
		await user.click(await screen.findByText("个人笔记 · 版本 1"));
		assert.ok(document.querySelector("details[open]"));
		update({ layout: "C" });
		await user.click(await screen.findByRole("button", { name: "个人笔记" }));
		assert.ok(screen.getByText("简洁"));
		await user.selectOptions(screen.getByLabelText("范围"), "project");
		assert.equal(Boolean(screen.queryByText("个人笔记")), false);
		assert.ok(screen.getByRole("button", { name: "项目规划" }));
		assert.equal(calls.length, 0);
	});
});

it("空状态、未启用、取消和切换会话隔离草稿", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		update({ data: { ...data, memories: [] } });
		await screen.findByText("此范围暂无记忆");
		await user.click(screen.getByText("新增记忆"));
		await user.type(screen.getByLabelText("标题"), "未保存");
		await user.click(screen.getByText("取消"));
		await user.click(screen.getByText("保留草稿"));
		assert.equal((screen.getByLabelText("标题") as HTMLInputElement).value, "未保存");
		update({ session: other, data: { ...data, enabled: false, memories: [] } });
		await screen.findByText("请先在主会话启用总管。");
		assert.equal(Boolean(screen.queryByLabelText("标题")), false);
		update({ session: other, busy: true });
		assert.ok((await screen.findByRole<HTMLButtonElement>("button", { name: "新增记忆" })).disabled);
		assert.equal(calls.length, 0);
	});
});

it("明确新增事项记忆、编辑并提交完整版本和置顶设置", async () => {
	await panel(async ({ screen, user }, calls) => {
		await user.selectOptions(screen.getByLabelText("范围"), "project");
		await user.click(screen.getByText("新增记忆"));
		await user.type(screen.getByLabelText("标题"), "进展");
		await user.type(screen.getByLabelText("正文"), "已完成");
		await user.type(screen.getByLabelText("标签"), "进度");
		await user.keyboard("{Enter}");
		assert.ok(screen.getByLabelText("移除标签 进度"));
		await user.click(screen.getByLabelText("置顶"));
		await user.click(screen.getByText("保存记忆"));
		await screen.findByText("已新增记忆");
		assert.deepEqual(calls[0], {
			kind: "remember",
			space: "project",
			title: "进展",
			text: "已完成",
			tags: ["进度"],
			pinned: true,
			requestId: cryptoId(calls[0]),
		});
		await user.click(screen.getByText("编辑"));
		await user.click(screen.getByLabelText("移除标签 写作"));
		await user.click(screen.getByLabelText("置顶"));
		await user.type(screen.getByLabelText("正文"), "更新");
		await user.click(screen.getByText("保存记忆"));
		assert.deepEqual(calls[1], {
			kind: "edit",
			id: "c",
			revision: 1,
			title: "项目规划",
			text: "简洁更新",
			tags: ["习惯"],
			pinned: true,
		});
	});
});

function cryptoId(command: Command) {
	assert.ok("requestId" in command);
	assert.match(command.requestId, /^[\da-f-]{36}$/);
	return command.requestId;
}

it("忘记前核对范围和全部版本，取消无写入", async () => {
	await panel(async ({ screen, user }, calls) => {
		await user.selectOptions(screen.getByLabelText("范围"), "project");
		await user.click(screen.getByText("忘记"));
		assert.ok(screen.getByText(/全部历史版本/));
		assert.ok(screen.getByText("项目规划"));
		await user.click(screen.getByText("取消"));
		assert.equal(calls.length, 0);
		await user.click(screen.getByText("忘记"));
		await user.click(screen.getByText("确认忘记"));
		assert.deepEqual(calls, [{ kind: "forget", id: "c", revision: 1 }]);
	});
});

it("归并限定同一事项或个人，预览可返回编辑，确认时才写入", async () => {
	await panel(async ({ screen, user }, calls) => {
		await user.click(screen.getByLabelText("选择归并 个人偏好"));
		await user.selectOptions(screen.getByLabelText("范围"), "project");
		await user.click(screen.getByLabelText("选择归并 项目规划"));
		assert.equal(Boolean(screen.queryByText("归并所选（2）")), false);
		await user.selectOptions(screen.getByLabelText("范围"), "");
		await user.click(screen.getByLabelText("选择归并 个人偏好"));
		await user.click(screen.getByLabelText("选择归并 个人笔记"));
		await user.click(screen.getByText("归并所选（2）"));
		await user.click(screen.getByText("预览归并"));
		assert.ok(screen.getByText("归并后的记忆 · 置顶"));
		assert.ok(screen.getByText(/全部历史版本/));
		await user.click(screen.getByText("返回编辑"));
		await user.clear(screen.getByLabelText("正文"));
		await user.type(screen.getByLabelText("正文"), "汇总");
		await user.click(screen.getByText("预览归并"));
		assert.ok(screen.getByText("汇总"));
		assert.equal(calls.length, 0);
		await user.click(screen.getByText("确认归并"));
		assert.deepEqual(calls[0], {
			kind: "merge",
			ids: ["a", "b"],
			revisions: [2, 1],
			title: "个人偏好",
			text: "汇总",
			tags: ["习惯", "写作"],
			requestId: cryptoId(calls[0]),
		});
	});
});

it("冲突与刷新保留草稿，用户核对后才改用新版本", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		await user.click(screen.getAllByText("编辑")[0]);
		await user.clear(screen.getByLabelText("正文"));
		await user.type(screen.getByLabelText("正文"), "草稿内容");
		await user.click(screen.getByText("保存记忆"));
		await screen.findByText("记忆版本冲突，请重新读取");
		update({ layout: "C", data: { ...data, memories: [{ ...first, text: "新内容", revision: 3 }] } });
		await screen.findByText("新内容");
		assert.equal((screen.getByLabelText("正文") as HTMLTextAreaElement).value, "草稿内容");
		await user.click(screen.getByText("保存记忆"));
		assert.equal(calls.length, 1);
		await user.click(screen.getByText("沿用草稿，改用版本 3"));
		await user.click(screen.getByText("保存记忆"));
		assert.deepEqual(calls[1], {
			kind: "edit",
			id: "a",
			revision: 3,
			title: "个人偏好",
			text: "草稿内容",
			tags: ["习惯"],
			pinned: true,
		});
	}, true);
});

it("新增失败保留正文，重试同一内容复用请求标识，修改后使用新标识", async () => {
	await panel(async ({ screen, user }, calls) => {
		await user.click(screen.getByText("新增记忆"));
		await user.type(screen.getByLabelText("标题"), "偏好");
		await user.type(screen.getByLabelText("正文"), "正文原稿");
		await user.click(screen.getByText("保存记忆"));
		await screen.findByRole("alert");
		await user.click(screen.getByText("保存记忆"));
		assert.deepEqual(calls[0], calls[1]);
		assert.equal("space" in calls[0], false);
		await user.type(screen.getByLabelText("正文"), "修改");
		await user.click(screen.getByText("保存记忆"));
		assert.notEqual(cryptoId(calls[0]), cryptoId(calls[2]));
	}, true);
});

const candidate = { id: "candidate", title: "写作偏好", text: "<b>简短</b>", createdAt: 1 };
const capture = { enabled: true, available: true, candidates: [candidate] };
const withCapture = { ...data, capture };

it("旧快照、权限不足和停用时隔离候选，普通记忆可用", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		assert.equal(Boolean(screen.queryByText("开启提取")), false);
		update({ data: { ...data, capture: { ...capture, available: false } } });
		await screen.findByText(/仅站长/);
		assert.equal(Boolean(screen.queryByText("写作偏好")), false);
		assert.equal(Boolean(screen.queryByText("关闭提取")), false);
		await user.click(screen.getAllByText("编辑")[0]);
		assert.ok(screen.getByLabelText("正文"));
		update({ data: { ...withCapture, enabled: false } });
		await screen.findByText("请先在主会话启用总管。");
		assert.equal(Boolean(screen.queryByText("写作偏好")), false);
		assert.equal(calls.length, 0);
	});
});

it("三种布局共用提取开关，开启和清空候选均需确认", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		for (const layout of ["A", "B", "C"] as const) {
			update({ layout, data: { ...data, capture: { ...capture, enabled: false } } });
			await user.click(await screen.findByText("开启提取"));
			assert.ok(screen.getByText(/本地规则只分析开启后/));
			assert.ok(screen.getByText(/每条候选都要由你确认/));
			await user.click(screen.getByText("取消"));
			assert.equal(calls.length, 0);
		}
		await user.click(screen.getByText("开启提取"));
		await user.click(screen.getByText("确认开启"));
		await screen.findByText("已开启候选提取");
		update({ data: withCapture });
		await user.click(await screen.findByText("关闭提取"));
		assert.ok(screen.getByText(/清空所有待确认候选/));
		await user.click(screen.getByText("取消"));
		assert.equal(calls.length, 1);
		await user.click(screen.getByText("关闭提取"));
		await user.click(screen.getByText("确认关闭"));
		assert.deepEqual(calls, [
			{ kind: "capture", enabled: true },
			{ kind: "capture", enabled: false },
		]);
	});
});

it("候选单独展示，逐条选择事项、修改后入库或忽略", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		const otherCandidate = { ...candidate, id: "other", title: "待忽略" };
		update({ data: { ...data, capture: { ...capture, candidates: [candidate, otherCandidate] } } });
		await user.click(await screen.findByText("待确认候选（2）"));
		assert.ok(screen.getByText("写作偏好"));
		assert.equal(Boolean(document.querySelector("b")), false);
		await user.click(screen.getAllByText("编辑并确认")[0]);
		assert.equal(screen.getByRole<HTMLSelectElement>("combobox").value, "");
		await user.selectOptions(screen.getByLabelText("范围"), "project");
		await user.type(screen.getByLabelText("标题"), "更新");
		await user.clear(screen.getByLabelText("正文"));
		await user.type(screen.getByLabelText("正文"), "短句");
		assert.equal(calls.length, 0);
		await user.click(screen.getByText("确认入库"));
		await screen.findByText("已将候选存为记忆");
		update({ data: { ...data, capture: { ...capture, candidates: [otherCandidate] } } });
		await user.click(await screen.findByText("待确认候选（1）"));
		await user.click(screen.getByText("忽略"));
		await user.click(screen.getByText("取消"));
		assert.equal(calls.length, 1);
		await user.click(screen.getByText("待确认候选（1）"));
		await user.click(screen.getByText("忽略"));
		await user.click(screen.getByText("确认忽略"));
		assert.deepEqual(calls, [
			{ kind: "acceptCandidate", id: "candidate", title: "写作偏好更新", text: "短句", space: "project" },
			{ kind: "discardCandidate", id: "other" },
		]);
	});
});

it("候选提交失败保留草稿，权限撤销和切换会话后清空", async () => {
	await panel(async ({ screen, user }, calls, update) => {
		update({ data: withCapture });
		await user.click(await screen.findByText("待确认候选（1）"));
		await user.click(screen.getByText("编辑并确认"));
		await user.type(screen.getByLabelText("标题"), "草稿");
		await user.click(screen.getByText("确认入库"));
		await screen.findByRole("alert");
		update({ data: { ...withCapture, capture: { ...capture } }, layout: "C" });
		assert.equal(screen.getByRole<HTMLInputElement>("textbox", { name: "标题" }).value, "写作偏好草稿");
		assert.deepEqual(calls, [
			{ kind: "acceptCandidate", id: "candidate", title: "写作偏好草稿", text: "<b>简短</b>" },
		]);
		update({ data: { ...data, capture: { ...capture, available: false } } });
		await screen.findByText(/仅站长/);
		assert.equal(Boolean(screen.queryByLabelText("标题")), false);
		update({ data: withCapture });
		await user.click(await screen.findByText("待确认候选（1）"));
		await user.click(screen.getByText("编辑并确认"));
		await user.type(screen.getByLabelText("标题"), "旧会话");
		update({ session: other, data: { ...data, capture: { ...capture, candidates: [] } } });
		await screen.findByText("待确认候选（0）");
		assert.equal(Boolean(screen.queryByLabelText("标题")), false);
		assert.equal(Boolean(screen.queryByText("写作偏好")), false);
	}, true);
});

it("记忆来源显示中文，保留未知来源", async () => {
	await panel(async ({ screen }, calls, update) => {
		update({
			data: {
				...data,
				memories: ["owner", "merge", "capture", "自定义"].map((source, i) => ({ ...first, id: String(i), source })),
			},
		});
		for (const label of ["站长手动记录", "记忆归并", "对话候选确认", "自定义"])
			await screen.findByText(`来源 ${label} · 版本 2`);
		assert.equal(calls.length, 0);
	});
});
