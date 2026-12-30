import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { waitFor } from "@testing-library/dom";
import { type ReactNode, useState } from "react";
import { toneClass } from "../shared/index.ts";
import { Panels } from "./web.tsx";

function setup() {
	return pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things"],
		},
		ctx,
	);
}

function hasRecipe(selector: string, recipe: string) {
	const node = document.querySelector(selector);
	return Boolean(
		node &&
			toneClass(recipe)
				.split(/\s+/u)
				.every((token) => node.classList.contains(token)),
	);
}

function Pane({ part, children, phone = false }: { part: string; children: ReactNode; phone?: boolean }) {
	const view = <div data-coding-view={`side:${part}`}>{children}</div>;
	return (
		<div data-pane-body="" data-pane={`side:${part}`}>
			{phone ? view : <div data-pane-element="">{view}</div>}
		</div>
	);
}

function Lists({ reveal }: { reveal: (item: string) => void }) {
	const [file, setFile] = useState("a");
	const [show, setShow] = useState(true);
	const [enabled, setEnabled] = useState(true);
	return (
		<div data-coding-app="desktop">
			{enabled && <Panels />}
			<button type="button" onClick={() => setEnabled(false)}>
				停用面板
			</button>
			<div data-coding-area="">
				<button type="button" onClick={() => setShow(!show)}>
					切换文件
				</button>
				{show && (
					<Pane part="pi.files.pane">
						<section data-files-path="folder">
							<div>
								<nav data-files-crumbs="">
									<ol>
										<li>folder</li>
									</ol>
								</nav>
								<button type="button" data-files-folder-menu="">
									目录操作
								</button>
							</div>
							<section data-files-rows="">
								<div role="tree">
									{["a", "b"].map((name) => (
										<div
											key={name}
											role="treeitem"
											tabIndex={file === name ? 0 : -1}
											data-files-entry={name}
											data-current={file === name ? "" : undefined}
											ref={(node) => {
												if (node) node.scrollIntoView = () => reveal(name);
											}}
										>
											{name}
										</div>
									))}
								</div>
							</section>
						</section>
						<button type="button" onClick={() => setFile("b")}>
							第二项
						</button>
						<button type="button" onClick={() => setFile("")}>
							取消选择
						</button>
					</Pane>
				)}
				<Pane part="pi.terminals.pane">
					<section data-terminals-pane="">
						<div>
							<div data-terminal="t">
								<div data-terminal-screen="" />
							</div>
							<div data-terminals-splitter="" />
							<nav data-terminals-list="">
								<div>
									<button type="button" data-terminals-new="">
										新终端
									</button>
								</div>
								<div role="tree">
									<div
										role="treeitem"
										tabIndex={0}
										data-current=""
										data-terminals-item="t"
										ref={(node) => {
											if (node) node.scrollIntoView = () => reveal("t");
										}}
									>
										终端
									</div>
								</div>
							</nav>
						</div>
					</section>
				</Pane>
			</div>
		</div>
	);
}

it("文件与终端分别定位当前行，跟随原生选中状态和分栏挂载，停用后收回入口", async () => {
	const page = await setup();
	const revealed: string[] = [];
	try {
		page.render(<Lists reveal={(item) => revealed.push(item)} />);
		const { screen, user } = page;
		const click = async (name: string) => user.click(await screen.findByRole("button", { name }));
		await click("定位当前文件");
		assert.equal(hasRecipe("[data-files-rows]", "scroll-area"), true);
		assert.equal(document.activeElement?.getAttribute("data-files-entry"), "a");
		await click("查找文件");
		const input = await screen.findByRole("searchbox", { name: "筛选已加载的文件" });
		await user.type(input, "missing");
		await screen.findByText("无匹配项");
		await user.keyboard("{Escape}");
		assert.equal(document.activeElement?.getAttribute("aria-label"), "查找文件");
		await click("查找文件");
		await user.keyboard("{ArrowDown}{Enter}");
		assert.equal(document.activeElement?.getAttribute("data-files-entry"), "b");
		await click("第二项");
		await click("定位当前文件");
		assert.equal(document.activeElement?.getAttribute("data-files-entry"), "b");
		await click("定位当前终端");
		assert.equal(document.activeElement?.getAttribute("data-terminals-item"), "t");
		assert.deepEqual(revealed, ["a", "b", "b", "t"]);
		const wrapper = document.querySelector('[data-pane="side:pi.terminals.pane"] > [data-pane-element]');
		if (!wrapper) assert.fail("缺少终端分栏");
		wrapper.setAttribute("data-pane-kept", "side:pi.terminals.pane");
		await waitFor(() => assert.equal(Boolean(screen.queryByRole("button", { name: "定位当前终端" })), false));
		wrapper.removeAttribute("data-pane-kept");
		await screen.findByRole("button", { name: "定位当前终端" });
		await click("取消选择");
		await waitFor(() => assert.equal(Boolean(screen.queryByRole("button", { name: "定位当前文件" })), false));
		await click("切换文件");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-panel]").length, 1));
		await click("切换文件");
		await waitFor(() => {
			assert.equal(document.querySelectorAll('[data-rb-panel="files"] [data-files-entry]').length, 2);
			assert.equal(document.querySelectorAll("[data-files-entry][data-current]").length, 0);
			assert.equal(Boolean(screen.queryByRole("button", { name: "定位当前文件" })), false);
		});
		await click("第二项");
		await click("定位当前文件");
		assert.equal(document.activeElement?.getAttribute("data-files-entry"), "b");
		assert.deepEqual(revealed, ["a", "b", "b", "t", "b"]);
		const row = document.querySelector('[data-files-entry="a"]');
		const enhanced = row?.className;
		assert.equal(Boolean(enhanced), true);
		await click("停用面板");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-panel]").length, 0));
		assert.equal(screen.queryAllByRole("button", { name: /定位当前|查找/ }).length, 0);
		assert.equal(row?.className, "");
		assert.equal(hasRecipe("[data-files-rows]", "scroll-area"), false);
		assert.equal(
			document.querySelectorAll(
				"[data-terminals-splitter], [data-terminal-screen], [data-terminals-new], [data-files-folder-menu]",
			).length,
			4,
		);
	} finally {
		await page.close(ctx);
	}
});

it("仅接管当前会话的真实侧视图，保留主对话、隐藏标签、未知面板与全局侧栏", async () => {
	const page = await setup();
	try {
		page.render(
			<>
				<Panels />
				<aside className="shell-side">
					<Pane part="pi.files.pane">侧栏</Pane>
				</aside>
				<div data-coding-area="">
					<div data-pane-body="" data-pane="transcript">
						<div data-transcript="" />
					</div>
					<div data-pane-kept="side:pi.files.pane">
						<div data-coding-view="side:pi.files.pane" />
					</div>
					<div data-pane-body="" data-pane="other">
						<div data-coding-view="side:pi.files.pane" />
					</div>
					<div data-pane-body="" data-pane="side:pi.files.pane">
						<div data-pane-element="" data-pane-kept="side:pi.files.pane">
							<div data-coding-view="side:pi.files.pane" />
						</div>
					</div>
					<Pane part="pi.files.file-extra">其他插件</Pane>
					<Pane part="pi.files.file/report" phone>
						<section data-files-pane-file="folder/report.md">
							<div data-files-file="">
								<div data-files-shown="markdown">正文</div>
								<div data-files-foot="">
									<button type="button" data-files-download="">
										下载
									</button>
								</div>
							</div>
						</section>
					</Pane>
					<Pane part="pi.transcript.summary/entry">
						<article data-transcript-context="" />
					</Pane>
					<Pane part="pi.subagents.pane/agent">
						<div data-subagents-pane="">
							<div data-transcript-scroller="" />
						</div>
					</Pane>
				</div>
			</>,
		);
		await page.screen.findByText("report.md");
		await page.user.click(await page.screen.findByRole("button", { name: "展开完整路径" }));
		await page.screen.findByText("folder/report.md");
		assert.deepEqual(
			Array.from(document.querySelectorAll("[data-rb-panel]"), (node) => node.getAttribute("data-rb-panel")),
			["preview", "context", "agent"],
		);
		assert.equal(document.querySelectorAll("[data-files-foot] [data-files-download]").length, 1);
		assert.equal(document.querySelectorAll("[data-transcript-scroller]").length, 1);
	} finally {
		await page.close(ctx);
	}
	await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-panel]").length, 0));
});

it("在差异和步骤中定位首尾，工作台与总管回到原有选项，保留原生操作", async () => {
	const page = await setup();
	const calls: string[] = [];
	const record = (name: string) => (node: HTMLElement | null) => {
		if (node) node.scrollIntoView = () => calls.push(name);
	};
	try {
		page.render(
			<>
				<Panels />
				<div data-coding-area="">
					<Pane part="pi.vcs.changes">
						<div data-vcs-pane="">
							<header>
								<div>
									<span data-vcs-branch="">main</span>
									<button type="button" data-vcs-refresh="">
										刷新
									</button>
								</div>
							</header>
							<div data-vcs-diffs="">
								{["a", "b"].map((name) => (
									<section data-vcs-file={name} ref={record(name)} key={name}>
										<header>
											<button type="button" aria-expanded="true">
												{name}
											</button>
										</header>
									</section>
								))}
							</div>
						</div>
					</Pane>
					<Pane part="pi.transcript.steps">
						<div data-transcript-steps="">
							<div>
								{["s1", "s2"].map((name) => (
									<div key={name} ref={record(name)} data-transcript-step={name}>
										<h3>
											<button type="button" aria-expanded="false">
												{name}
											</button>
										</h3>
									</div>
								))}
							</div>
						</div>
					</Pane>
					<Pane part="dev.roamblocks.bunny.desk">
						<section aria-label="总管工作台">
							<nav aria-label="工作台面板">
								<button type="button" aria-pressed="true">
									任务看板
								</button>
							</nav>
						</section>
					</Pane>
					<Pane part="dev.roamblocks.lead.lead">
						<div data-lead="">
							<div data-lead-view="A">
								<section className="native-profile">档案</section>
							</div>
							<div>
								<button type="button" data-lead-layout="B" aria-pressed="true">
									B
								</button>
							</div>
						</div>
					</Pane>
				</div>
			</>,
		);
		const { screen, user } = page;
		for (const name of ["跳到首个文件差异", "跳到最后一个文件差异", "跳到首个步骤", "跳到最后一个步骤"]) {
			await user.click(await screen.findByRole("button", { name }));
		}
		assert.deepEqual(calls, ["a", "b", "s1", "s2"]);
		assert.equal(hasRecipe("[data-transcript-steps]", "scroll-area"), true);
		assert.equal(hasRecipe(".native-profile", "card"), true);
		for (const [noun, key] of [
			["文件差异", "b"],
			["步骤", "s1"],
		]) {
			await user.click(await screen.findByRole("button", { name: `查找${noun}` }));
			await user.type(await screen.findByRole("searchbox", { name: `筛选已加载的${noun}` }), key);
			await user.keyboard("{Enter}");
			assert.equal(document.activeElement?.textContent, key);
		}
		assert.deepEqual(calls, ["a", "b", "s1", "s2", "b", "s1"]);
		assert.equal(
			document
				.querySelector("[data-transcript-steps]")
				?.lastElementChild?.lastElementChild?.getAttribute("data-transcript-step"),
			"s2",
		);
		const buttons = await screen.findAllByRole("button", { name: "返回顶部" });
		assert.equal(buttons.length, 2);
		for (const [index, button] of buttons.entries()) {
			const panel = button.closest<HTMLElement>("[data-lead], section");
			if (!panel) assert.fail("缺少回顶目标");
			panel.scrollTop = 50;
			await user.click(button);
			assert.equal(panel.scrollTop, 0);
			assert.equal(document.activeElement?.textContent, index === 0 ? "任务看板" : "B");
		}
		assert.equal(document.querySelectorAll("[data-vcs-refresh]").length, 1);
	} finally {
		await page.close(ctx);
	}
});

function WorkbenchFixture() {
	const [current, setCurrent] = useState("任务看板");
	const [blocked, setBlocked] = useState(false);
	const [enabled, setEnabled] = useState(true);
	return (
		<div data-coding-app="desktop">
			{enabled && <Panels />}
			<button type="button" onClick={() => setBlocked(true)}>
				禁用选项
			</button>
			<button type="button" onClick={() => setEnabled(false)}>
				停用
			</button>
			<div data-coding-area="">
				<Pane part="dev.roamblocks.bunny.desk">
					<section aria-label="总管工作台">
						<nav aria-label="工作台面板">
							{["任务看板", "审批中心"].map((name) => (
								<button
									type="button"
									key={name}
									aria-pressed={current === name}
									disabled={blocked}
									onClick={() => setCurrent(name)}
								>
									{name}
								</button>
							))}
						</nav>
						<output>{current}</output>
						<div inert={current !== "审批中心"}>
							<div data-notebook-layout="B">
								<article className="native-card">
									<label>
										范围
										<select disabled={blocked}>
											<option>当前</option>
										</select>
									</label>
									<label>
										标题
										<input className={blocked ? "disabled-title" : "native-title"} disabled={blocked} />
									</label>
									<label>
										正文
										<textarea disabled={blocked} />
									</label>
									<label>
										<input type="checkbox" disabled={blocked} />
										置顶
									</label>
									<input type="hidden" className="native-hidden" />
									{!blocked && <input type="search" aria-label="筛选" />}
								</article>
							</div>
						</div>
					</section>
				</Pane>
			</div>
		</div>
	);
}

it("工作台切换调用原按钮，权限变化或停用时恢复原组", async () => {
	const page = await setup();
	try {
		page.render(<WorkbenchFixture />);
		const { screen, user } = page;
		const selector = "nav [data-rb-tools] button[aria-pressed]";
		const fields: [string, string][] = [
			["[data-notebook-layout] article", "card"],
			["[data-notebook-layout] select", "select-trigger"],
			["[data-notebook-layout] input:not([type])", "input"],
			["[data-notebook-layout] input[type=search]", "input"],
			["[data-notebook-layout] textarea", "textarea"],
			["[data-notebook-layout] label:has(> input[type=checkbox])", "checkbox"],
			["[data-notebook-layout] input[type=checkbox]", "checkbox-box"],
		];
		await waitFor(() => assert.equal(document.querySelectorAll(selector).length, 2));
		assert.equal(hasRecipe("[data-notebook-layout] article", "card"), false);
		const proxy = document.querySelector<HTMLButtonElement>(`${selector}[aria-pressed="false"]`);
		if (!proxy) assert.fail("缺少面板切换");
		await user.click(proxy);
		await waitFor(() => assert.equal(document.querySelector("output")?.textContent, "审批中心"));
		await waitFor(() =>
			assert.equal(
				fields.every(([target, recipe]) => hasRecipe(target, recipe)),
				true,
			),
		);
		assert.equal(document.querySelector("[data-notebook-layout] input[type=hidden]")?.className, "native-hidden");
		const checkbox = await screen.findByRole("checkbox", { name: "置顶" });
		await user.click(checkbox);
		assert.equal(checkbox.matches(":checked"), true);
		const filter = document.querySelector("[data-notebook-layout] input[type=search]");
		assert.equal(document.querySelector('nav > button[aria-pressed="true"]')?.textContent, "审批中心");
		await user.click(await screen.findByRole("button", { name: "禁用选项" }));
		await waitFor(() => assert.equal(document.querySelectorAll(selector).length, 0));
		assert.equal(document.querySelectorAll("nav > button:disabled").length, 2);
		assert.equal(document.querySelectorAll("[data-notebook-layout] :disabled").length, 4);
		assert.equal(filter?.className, "");
		assert.equal(hasRecipe(".disabled-title", "input"), true);
		await user.click(checkbox);
		assert.equal(checkbox.matches(":checked"), true);
		await user.click(await screen.findByRole("button", { name: "停用" }));
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-panel]").length, 0));
		assert.equal(
			fields.some(([target, recipe]) => hasRecipe(target, recipe)),
			false,
		);
		assert.equal(document.querySelector("[data-notebook-layout] article")?.className, "native-card");
		assert.equal(document.querySelector("[data-notebook-layout] input:not([type])")?.className, "disabled-title");
		assert.equal(checkbox.matches(":checked:disabled"), true);
	} finally {
		await page.close(ctx);
	}
});

it("仅切换可用终端，查找时排除终端输出和失效行，窄屏退回 Pi", async () => {
	const page = await setup();
	const calls: string[] = [];
	try {
		page.render(
			<div data-coding-app="desktop">
				<Panels />
				<div data-coding-area="">
					<Pane part="pi.terminals.pane">
						<section data-terminals-pane="">
							<div>
								<div data-terminal="">终端输出</div>
								<nav data-terminals-list="">
									<button type="button" data-current="" data-terminals-item="a">
										甲
									</button>
									<button
										type="button"
										data-terminals-item="b"
										onClick={() => calls.push("b")}
										ref={(node) => {
											if (node) node.scrollIntoView = () => calls.push("scroll");
										}}
									>
										乙
									</button>
									<button type="button" data-terminals-item="c" disabled>
										丙
									</button>
								</nav>
							</div>
						</section>
					</Pane>
				</div>
			</div>,
		);
		const { screen, user } = page;
		await user.click(await screen.findByRole("button", { name: "查找终端" }));
		const field = await screen.findByRole("searchbox", { name: "筛选已加载的终端" });
		await user.type(field, "丙");
		await screen.findByText("无匹配项");
		await user.clear(field);
		await user.type(field, "乙{Enter}");
		assert.deepEqual(calls, ["scroll", "b"]);
		document.querySelector("[data-coding-app]")?.setAttribute("data-coding-app", "phone");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-panel], [data-rb-tools]").length, 0));
		assert.equal(document.querySelectorAll("[data-terminals-item]").length, 3);
	} finally {
		await page.close(ctx);
	}
});
