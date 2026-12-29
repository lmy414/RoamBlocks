import assert from "node:assert/strict";
import { test } from "node:test";
import { allow, BACKGROUND_CONTEXT, constant, forbidden } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useState } from "react";
import { taskFeed } from "./channel-feed.ts";
import { ChannelPanel } from "./channel-panel.tsx";
import { ChannelRecords } from "./contract.ts";
import { TaskProgress } from "./web.tsx";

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
