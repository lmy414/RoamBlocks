import assert from "node:assert/strict";
import { it } from "node:test";
import { Message, Meter } from "@earendil-works/elanor-react";
import { BACKGROUND_CONTEXT as ctx, NO_TIME } from "@earendil-works/pi-roam/v1";
import { CodingApp, Project } from "@earendil-works/pi-roam/v1/coding";
import { AgentKind, ROOT_MAIN, SessionWorkspace, type SubagentRow } from "@earendil-works/pi-roam/v1/sessions";
import { ids, targetPath } from "@earendil-works/pi-roam/v1/testing";
import { insertText, pageStandIns, standIn, standInValue } from "@earendil-works/pi-roam/v1/testing/page";
import { FolderIcon, namedContext, PageView, Popover, usePageView, usePopup } from "@earendil-works/pi-roam/v1/web";
import type { SessionTabs } from "@earendil-works/pi-roam/v1/web/coding";
import {
	applyPaneEdit,
	closePanes,
	type PaneId,
	PaneLayout,
	PaneTabBar,
	paneTree,
	splitPane,
} from "@earendil-works/pi-roam/v1/web/layout";
import { PreferenceChoice } from "@earendil-works/pi-roam/v1/web/preferences";
import { ConversationPicker } from "@earendil-works/pi-roam/v1/web/sessions";
import {
	AnswerFoot,
	Composer,
	ComposerFooterView,
	type OpenConversation,
	OpenConversationProvider,
	SenderLine,
	TranscriptDock,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { useRef, useState } from "react";
import activity from "../activity/web.tsx";
import composer from "../composer/web.tsx";
import conversation from "../conversation/web.tsx";
import dock from "../dock/web.tsx";
import frame from "../frame/web.tsx";
import menus from "../menus/web.tsx";
import panels from "../panels/web.tsx";
import recipes from "../shared/recipes.module.css";
import { Recent } from "../sidebar/plugin.ts";
import sidebar from "../sidebar/web.tsx";
import start from "../start/web.tsx";

const root = ids.workspace("pi");
const project = ids.workspace("11111111-1111-7111-8111-111111111111");
const session = ids.session("22222222-2222-7222-8222-222222222222");

function setup(landing: boolean, withAgent = false) {
	return pageStandIns(
		{
			tree: {
				workspace: root,
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				role: "editor",
				makes: [SessionWorkspace.name, Project.name],
				children: [
					{
						workspace: project,
						kind: Project.name,
						name: "观测项目",
						makes: [SessionWorkspace.name],
						children: [
							{
								workspace: session,
								kind: SessionWorkspace.name,
								name: "星轨分析",
								facts: { attention: "working" },
								things: withAgent
									? [{ thing: sampleAgent, kind: AgentKind.name, name: "本地观测", ticks: ["read"] }]
									: [],
							},
						],
					},
				],
			},
			workspaceKinds: [Project, SessionWorkspace],
			serve: withAgent ? [sampleRegistry()] : [],
			selections: [root, project].map((workspace) => ({ selection: Recent, workspace, rows: [session] })),
			address: landing
				? "/"
				: targetPath(
						[root, project, session],
						{ kind: "workspace", workspace: session },
						{ kind: "app", app: CodingApp },
					),
			defaultApp: CodingApp,
			language: "zh-Hans",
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
				"translations",
				"files",
				"environments",
				"harness",
				"providers",
			],
			facets: [
				{ name: "dev.roamblocks.navigation", facet: sidebar },
				{ name: "dev.roamblocks.conversation", facet: conversation },
				{ name: "dev.roamblocks.composer", facet: composer },
				{ name: "dev.roamblocks.dock", facet: dock },
				{ name: "dev.roamblocks.frame", facet: frame },
				{ name: "dev.roamblocks.activity", facet: activity },
				{ name: "dev.roamblocks.start", facet: start },
				{ name: "dev.roamblocks.panels", facet: panels },
				{ name: "dev.roamblocks.menus", facet: menus },
			],
		},
		ctx,
	);
}

// Pi 模拟页把 CSS module 的每个属性映射为同名类。这里检查实际挂载，像素位置需在桌面核验。
function expectRecipe(selector: string, recipe: string) {
	const node = document.querySelector(selector);
	assert.equal(node?.classList.contains(recipes[`tone-${recipe}`]), true, `${selector} 缺少 ${recipe}`);
}

function Landing() {
	const page = usePageView();
	return (
		<>
			<div className="shell-strip-end" />
			{page.kind === "app" && <PageView page={page} current />}
		</>
	);
}

it("工作台联测 · 侧栏筛选、起始页写入、切排版和搜索返回保留草稿", { timeout: 25000 }, async () => {
	const page = await setup(true);
	try {
		page.render(<Landing />);
		const click = async (name: string) => page.user.click(await page.screen.findByRole("button", { name }));
		await waitFor(() => expectRecipe("[data-rb-recent] [data-rb-session]", "list-cell"));
		await waitFor(() => expectRecipe("aside > [data-rb-sidebar-bottom] [data-rb-controls] fieldset", "segmented"));
		assert.equal(document.querySelectorAll("[data-rb-controls]").length, 1);
		const width = () => document.querySelector("[data-rb-width]")?.getAttribute("aria-pressed");
		await waitFor(() => assert.equal(width(), "true"));
		await click("恢复原侧栏宽度");
		await waitFor(() => assert.equal(width(), "false"));
		await click("侧栏参考宽度 271 px");
		await waitFor(() => assert.equal(width(), "true"));
		const filter = async (name: string) => {
			await click("筛选会话");
			const option = await page.screen.findByRole("menuitem", { name });
			expectRecipe('[role="menu"][aria-label="筛选会话"]', "menu-content");
			await page.user.click(option);
			await waitFor(() => assert.equal(document.querySelector("[data-rb-filter]")?.getAttribute("title"), name));
		};
		await filter("未读");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-recent] [data-rb-session]").length, 0));
		await filter("工作中");
		await waitFor(() => expectRecipe("[data-rb-recent] [data-rb-session]", "list-cell"));
		await click("项目");
		await waitFor(() =>
			assert.equal(document.querySelector("[data-rb-view]")?.getAttribute("data-rb-view"), "projects"),
		);
		await click("会话");
		await waitFor(() => assert.equal(document.querySelector("[data-rb-filter]")?.getAttribute("title"), "工作中"));
		await click("写消息");
		expectRecipe("[data-rb-start]", "empty-state");
		const field = document.querySelector<HTMLElement>("[data-message]");
		assert.ok(field);
		assert.equal(document.activeElement === field, true);
		insertText(field, "保留已有草稿");
		await click("工作台排版 · A 标准");
		const item = await page.screen.findByRole("menuitem", { name: /B ·/ });
		expectRecipe('[role="menu"][aria-label="工作台排版"]', "menu-content");
		await page.user.click(item);
		await waitFor(() => assert.equal(document.documentElement.dataset.rbLayout, "B"));
		await waitFor(() => expectRecipe("[data-coding-rail-actions] [data-rb-controls] fieldset", "segmented"));
		assert.equal(document.querySelectorAll("[data-rb-sidebar-bottom]").length, 0);
		assert.equal(document.querySelector("[data-rb-filter]")?.getAttribute("title"), "工作中");
		await waitFor(() => assert.equal(width(), "false"));
		const search = document.querySelector<HTMLButtonElement>("[data-rb-search]");
		assert.ok(search);
		expectRecipe("[data-rb-search]", "btn");
		await page.user.click(search);
		await waitFor(() => expectRecipe("[data-command-menu]", "dialog-content"));
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-command-menu]").length, 0));
		assert.equal(field.isConnected, true);
		assert.equal(field.textContent, "保留已有草稿");
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.documentElement.dataset.rbLayout, undefined);
});

it("工作台联测 · 从起始页选择真实项目，分组、快捷行和编辑器同时可用", { timeout: 25000 }, async () => {
	const page = await setup(true);
	try {
		page.render(<Landing />);
		await page.user.click(await page.screen.findByRole("button", { name: "写消息" }));
		const field = document.querySelector<HTMLElement>("[data-message]");
		assert.ok(field);
		insertText(field, "草稿留在当前页面");
		await waitFor(() => expectRecipe("[data-rb-attach]", "btn"));
		assert.equal(document.querySelectorAll("[data-composer-attach][data-rb-attach-source][hidden]").length, 1);
		await page.user.click(await page.screen.findByRole("button", { name: "选项目" }));
		const group = "[data-command-menu] [data-command-group][data-rb-command-group]";
		await waitFor(() => expectRecipe(`${group} > [data-rb-command-heading]`, "empty-state-title"));
		const title = document.querySelector(`${group} > [data-rb-command-heading]`);
		assert.ok(title?.id);
		assert.equal(title.parentElement?.getAttribute("aria-labelledby"), title.id);
		const projectRow = `${group} > [data-command-row="观测项目"]`;
		await waitFor(() => expectRecipe(projectRow, "list-cell"));
		assert.equal(document.querySelectorAll("[data-command-menu] [role=listbox]").length, 1);
		const input = document.querySelector<HTMLInputElement>("[data-command-menu] form input");
		assert.ok(input);
		await page.user.type(input, "观测");
		await waitFor(() => assert.equal(Boolean(document.querySelector(`${projectRow}[data-highlighted]`)), true));
		await page.user.keyboard("{Enter}");
		await waitFor(() =>
			assert.equal(document.querySelector("[data-coding-where]")?.getAttribute("data-coding-where"), project),
		);
		await waitFor(() => assert.equal(document.querySelectorAll("[data-command-menu]").length, 0));
		await waitFor(() =>
			assert.equal(document.querySelector("[data-rb-start] a")?.textContent?.includes("星轨分析"), true),
		);
		assert.equal(field.isConnected, true);
		assert.equal(field.textContent, "草稿留在当前页面");
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(
		document.querySelectorAll("[data-rb-sidebar-bottom],[data-rb-command-group],[data-rb-attach-source]").length,
		0,
	);
});

const Tabs = namedContext<SessionTabs | undefined>("pi.coding.session-tabs", undefined);
const chat = "transcript" as PaneId;
const part = "pi.files.pane";
const file = `side:${part}` as PaneId;

// 用 Pi 实际的标签栏渲染每个分栏，在同一组数据上验证顶栏、工具栏和面板操作。
function Band({ tabs, pane }: { tabs: SessionTabs; pane: PaneId }) {
	const view = tabs.views.find((item) => item.pane === pane);
	if (!view) return null;
	return (
		<PaneTabBar
			band={{ "data-pane-tabs": "", "data-top-band": "", ref: undefined }}
			tabs={[{ ...view, active: true, mark: { "data-pane-tab": pane } }]}
			focused={tabs.shown === pane}
			insertBefore={undefined}
			end={<button type="button">添加视图</button>}
			actions={{ show: tabs.show, close: tabs.close, keep: tabs.keep, drag() {} }}
		/>
	);
}

// 只替代分栏状态与文件列表。输入框、会话工具栏、正文增强、面板工具和弹层都走对应插件。
function Split() {
	const area = useRef<HTMLDivElement>(null);
	const [open, setOpen] = useState(false);
	const [shown, show] = useState(chat);
	const tabs: SessionTabs = {
		area,
		shown,
		show,
		make: undefined,
		things: { kind: "ready", rows: [] },
		views: [chat, ...(open ? [file] : [])].map((pane) => ({
			pane,
			kind: pane === chat ? "transcript" : "part",
			title: pane === chat ? "聊天" : "文件",
			icon: FolderIcon,
			unseen: false,
			pending: false,
			closable: pane !== chat,
			shown: shown === pane,
		})),
		entries: open ? [] : [{ part, title: "文件", icon: FolderIcon }],
		open(pick) {
			assert.equal(pick.kind === "part" && pick.part === part, true);
			assert.equal(open, false);
			setOpen(true);
			show(file);
		},
		keep() {},
		close() {
			assert.fail("折叠意外关闭标签");
		},
	};
	return (
		<div data-coding-app="desktop">
			<main>
				<div data-coding-session={session}>
					<Tabs.Provider value={tabs}>
						<div data-coding-area={shown} ref={area}>
							<div data-pane-layout="">
								<div>
									<div data-direction="row">
										<div data-share="">
											<Band tabs={tabs} pane={chat} />
											<div data-pane-body="" data-pane={chat}>
												<div data-transcript="1">
													<div data-transcript-scroller="">
														<div data-selectable="">
															<div data-row-key="1">
																<article data-transcript-answer="final">
																	<div data-transcript-markdown="">
																		<div data-fade="">
																			<table>
																				<tbody>
																					<tr>
																						<td>观测记录</td>
																					</tr>
																				</tbody>
																			</table>
																		</div>
																	</div>
																	<AnswerFoot
																		answer={{ key: "1", markdown: "| 观测记录 |\n| --- |" }}
																		arrived={false}
																		copy={<button type="button">复制</button>}
																		quote={null}
																		quoteButton={null}
																		time={{ dateTime: "2025-01-01T12:00:00Z", label: "12:00" }}
																		timeNode={null}
																		BuiltIn={() => null}
																	/>
																</article>
															</div>
														</div>
													</div>
												</div>
												<TranscriptDock>
													<Composer
														draft="scratch"
														where={{ workspace: session, session, conversation: ids.conversation("1") }}
														send={async () => assert.fail("操作工具时意外发送")}
													/>
												</TranscriptDock>
											</div>
										</div>
										{open && (
											<div data-share="">
												<Band tabs={tabs} pane={file} />
												<div data-pane-body="" data-pane={file}>
													<div data-pane-element="">
														<div data-coding-view={file}>
															<section data-files-path="folder">
																<nav data-files-crumbs="">
																	<ol />
																</nav>
																<section data-files-rows="">
																	<button
																		type="button"
																		data-files-entry="观测图"
																		data-current=""
																		ref={(node) => {
																			if (node) node.scrollIntoView = () => {};
																		}}
																	>
																		观测图
																	</button>
																</section>
															</section>
														</div>
													</div>
												</div>
											</div>
										)}
									</div>
								</div>
							</div>
						</div>
					</Tabs.Provider>
				</div>
			</main>
		</div>
	);
}

it("工作台联测 · 输入区打开文件、定位、收起浮栏和分屏后复用标签", { timeout: 25000 }, async () => {
	const page = await setup(false);
	try {
		page.render(<Split />);
		const click = async (name: string) => page.user.click(await page.screen.findByRole("button", { name }));
		const field = await page.screen.findByRole("textbox");
		await page.user.click(field);
		insertText(field, "待发送");
		await waitFor(() => expectRecipe("[data-transcript-markdown] table", "table"));
		assert.equal(document.querySelector("[data-rb-answer-foot] time")?.textContent, "12:00");
		assert.equal(document.querySelectorAll("[data-transcript-quote]").length, 0);
		expectRecipe('[aria-label="打开文件面板"]', "btn");
		await waitFor(() => expectRecipe('[data-rb-frame-tab="tone"] [role=tab] [data-rb-session-title]', "breadcrumb"));
		const chatTab = document.querySelector<HTMLElement>('[data-pane-tab="transcript"] [role=tab]');
		assert.ok(chatTab);
		await click("打开文件面板");
		const fileTab = `[data-pane-tab="${file}"][data-rb-frame-tab="tone"]`;
		await waitFor(() => expectRecipe(`${fileTab} [role=tab]`, "tabs-trigger"));
		expectRecipe(`${fileTab} [data-pane-close]`, "btn");
		assert.equal(document.querySelectorAll('[data-pane-tab="transcript"] [data-pane-close]').length, 0);
		await page.user.click(chatTab);
		await waitFor(() =>
			assert.equal(document.querySelector("[data-coding-area]")?.getAttribute("data-coding-area"), chat),
		);
		await click("查找文件");
		const search = await page.screen.findByRole("searchbox", { name: "筛选已加载的文件" });
		expectRecipe("[data-rb-tools] input", "input");
		await page.user.type(search, "观测{Enter}");
		await waitFor(() => assert.equal(document.activeElement?.getAttribute("data-files-entry"), "观测图"));
		await click("收起 文件");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-dock][data-folded]").length, 1));
		await click("收起工具栏");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-dock-toggle]").length, 1));
		await click("展开工具栏");
		await click("打开文件面板");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-dock][data-folded]").length, 0));
		assert.equal(document.querySelectorAll('[data-rb-panel="files"]').length, 1);
		assert.equal(document.querySelectorAll(fileTab).length, 1);
		assert.equal(document.querySelectorAll("[data-rb-session-title]").length, 1);
		assert.equal(chatTab.isConnected, true);
		await click("更多视图");
		await waitFor(() => expectRecipe('[role="menu"][aria-label="更多视图"] [role="menuitem"]', "menu-item"));
		await page.user.keyboard("{Escape}");
		assert.equal(field.isConnected, true);
		assert.equal(field.textContent, "待发送");
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(
		document.querySelectorAll(
			"[data-rb-panel],[data-rb-dock],[data-rb-table-tools],[data-rb-reading],[data-rb-frame-tab],[data-rb-session-title]",
		).length,
		0,
	);
});

// 模拟页没有排版引擎。把尺寸绑定到 Pi 的实际标签保留标记，模拟隐藏和恢复时的尺寸通知。
function ReadingHistory() {
	const rows = Array.from({ length: 8 }, (_, index) => index);
	return (
		<section data-transcript="1">
			<div
				style={{ position: "relative" }}
				ref={(node) => {
					if (node) node.getBoundingClientRect = () => new DOMRect(0, 0, 720, 280);
				}}
			>
				<div
					data-transcript-scroller=""
					ref={(node) => {
						if (!node) return;
						const visible = () => !node.closest("[data-pane-kept]");
						node.getBoundingClientRect = () => new DOMRect(0, 0, 720, 280);
						Object.defineProperties(node, {
							clientWidth: { configurable: true, get: () => (visible() ? 708 : 0) },
							clientHeight: { configurable: true, get: () => (visible() ? 280 : 0) },
							scrollWidth: { configurable: true, value: 708 },
							scrollHeight: { configurable: true, value: 960 },
						});
					}}
				>
					<div
						data-selectable=""
						style={{ paddingRight: 30 }}
						ref={(node) => {
							if (node) node.getBoundingClientRect = () => new DOMRect(0, 0, 708, 960);
						}}
					>
						{rows.map((index) => (
							<div
								key={index}
								data-row-key={index}
								ref={(node) => {
									if (node)
										node.getBoundingClientRect = () =>
											new DOMRect(
												0,
												index * 120 -
													(node.closest<HTMLElement>("[data-transcript-scroller]")?.scrollTop ?? 0),
												708,
												120,
											);
								}}
							>
								{index % 2 === 0 ? (
									<article data-transcript-user="own">问题</article>
								) : (
									<article data-transcript-answer="final">记录</article>
								)}
							</div>
						))}
					</div>
				</div>
			</div>
		</section>
	);
}

const notes = "notes" as PaneId;

// 使用宿主的真实标签树、焦点和视图挂载流程，避免只测分栏的静态结构。
function ReadingDesk() {
	const [tree, edit] = useState(() => {
		const group = paneTree([chat, file, notes]);
		return splitPane(group, notes, group.paneGroup, "right");
	});
	const [focused, focus] = useState<PaneId | undefined>(chat);
	return (
		<div data-coding-app="desktop">
			<aside data-coding-sidebar="" />
			<main>
				<div data-coding-session={session}>
					<div data-coding-area={focused}>
						<PaneLayout
							tree={tree}
							panes={[
								{
									pane: chat,
									title: "聊天",
									closable: false,
									keepMounted: true,
									content: (
										<>
											<ReadingHistory />
											<TranscriptDock>
												<Composer
													draft="study"
													where={{ workspace: session, session, conversation: ids.conversation("1") }}
													send={async () => assert.fail("选择标签时意外发送")}
												/>
											</TranscriptDock>
										</>
									),
								},
								{
									pane: file,
									title: "图集",
									closable: true,
									unseen: true,
									content: <div data-gallery="">观测图</div>,
								},
								{ pane: notes, title: "日志", closable: true, content: <div data-journal="">日志</div> },
							]}
							onChange={(change) => edit((current) => applyPaneEdit(current, change))}
							focused={focused}
							onFocus={focus}
							onClose={(closed) => {
								assert.equal(closed.includes(chat), false);
								const next = closePanes(tree, closed, focused);
								edit(next.tree);
								focus(next.focus);
							}}
							groupEnd={() => <button type="button">添加视图</button>}
						/>
					</div>
				</div>
			</main>
		</div>
	);
}

it("工作台联测 · 分栏组菜单切换、关闭和返回时保留聊天、草稿与另一分栏", { timeout: 25000 }, async () => {
	const page = await setup(false);
	try {
		page.render(<ReadingDesk />);
		const field = await page.screen.findByRole("textbox");
		await page.user.click(field);
		insertText(field, "标记星区");
		const group = '[data-pane-tabs]:has([data-pane-tab="transcript"])';
		const button = () => document.querySelector<HTMLButtonElement>(`${group} > [data-pane-group-menu]`);
		await waitFor(() => assert.equal(document.querySelectorAll("[data-pane-group] > [data-pane-tabs]").length, 2));
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-session-title]").length, 1));
		assert.equal(document.querySelectorAll('[data-rb-frame-tab="tone"]').length, 3);
		assert.equal(document.querySelectorAll("[data-pane-group-end]").length, 2);
		assert.equal(document.querySelectorAll("[data-rb-frame-count]").length, 0);
		const viewport = document.querySelector<HTMLElement>('[data-pane="transcript"] [data-transcript-scroller]');
		assert.ok(viewport);
		const marks = "[data-rb-turn-track] [data-rb-turn]";
		await waitFor(() => assert.equal(document.querySelectorAll(marks).length, 4));
		const third = document.querySelector<HTMLElement>(`${marks}[data-rb-turn="3"]`);
		assert.ok(third);
		await page.user.click(third);
		assert.equal(document.activeElement === field, true);
		assert.equal(viewport.scrollTop, 448);
		viewport.dispatchEvent(new Event("scroll"));
		await waitFor(() =>
			assert.equal(document.querySelector("[data-rb-turn-current]")?.getAttribute("data-rb-turn"), "3"),
		);
		assert.equal(document.querySelectorAll("[data-selectable] [data-rb-turn]").length, 0);
		assert.equal(document.querySelectorAll('[data-rb-frame-band="tone"] [data-rb-frame-scroll]').length, 2);
		expectRecipe(`${group} [role="tablist"]`, "tabs-list");
		const trigger = button();
		assert.ok(trigger);
		await page.user.click(trigger);
		const choice = await waitFor(() => {
			const item = document.querySelector<HTMLElement>(
				`[data-rb-frame-group][data-pane-menu="transcript"][data-open] [data-pane-pick="${file}"]`,
			);
			assert.ok(item && !item.closest("[hidden],[inert],[data-closed]"));
			assert.notEqual(getComputedStyle(item).pointerEvents, "none");
			return item;
		});
		assert.equal(document.querySelectorAll('[data-pane-menu="transcript"][data-open] [data-pane-pick]').length, 2);
		expectRecipe(`[data-rb-frame-group][data-open] [data-pane-pick="${file}"]`, "menu-item");
		await page.user.click(choice);
		await waitFor(() =>
			assert.equal(document.querySelector("[data-coding-area]")?.getAttribute("data-coding-area"), file),
		);
		assert.equal(document.querySelectorAll(`[data-pane-body][data-pane="${file}"] [data-gallery]`).length, 1);
		assert.equal(field.isConnected, true);
		assert.equal(Boolean(field.closest('[data-pane-kept="transcript"]')), true);
		window.dispatchEvent(new Event("resize"));
		await waitFor(() => assert.equal(document.querySelectorAll(marks).length, 0));
		const close = document.querySelector<HTMLButtonElement>(`${group} [data-pane-close="${file}"]`);
		assert.ok(close);
		await page.user.click(close);
		await waitFor(() =>
			assert.equal(document.querySelector("[data-coding-area]")?.getAttribute("data-coding-area"), chat),
		);
		assert.equal(document.querySelectorAll(`${group}[data-pane-solo="transcript"]`).length, 1);
		await waitFor(() =>
			assert.equal(document.querySelector("[data-rb-frame-count]")?.textContent, "已加载 8 条消息"),
		);
		assert.equal(document.querySelectorAll("[data-gallery]").length, 0);
		assert.equal(document.querySelectorAll("[data-journal]").length, 1);
		assert.equal(document.querySelectorAll("[data-rb-session-title]").length, 1);
		assert.equal(field.isConnected, true);
		assert.equal(Boolean(field.closest("[data-pane-kept]")), false);
		window.dispatchEvent(new Event("resize"));
		await waitFor(() => assert.equal(document.querySelectorAll(marks).length, 4));
		assert.equal(viewport.scrollTop, 448);
		await page.user.click(await page.screen.findByRole("button", { name: "上一提问" }));
		assert.equal(viewport.scrollTop, 208);
		assert.equal(field.textContent, "标记星区");
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(
		document.querySelectorAll(
			"[data-pane-menu],[data-pane-group],[data-rb-session-title],[data-rb-frame-band],[data-rb-turn-track]",
		).length,
		0,
	);
});

// 主聊天和侧栏同时挂载。侧栏里的子会话有自己的消息，偏好写入也只在本次测试中发生。
const reportKey = ids.conversation("7");

function ReviewSide({ write }: { write: (value: number) => Promise<void> }) {
	return (
		<div data-subagents-pane="">
			<section data-transcript="7">
				<div data-transcript-scroller="">
					<div data-selectable="">
						<div data-row-key="other">
							<article data-transcript-answer="final">侧栏观测</article>
						</div>
					</div>
				</div>
			</section>
			<ul>
				<PreferenceChoice<number>
					label="记录密度"
					description="控制本地示例"
					data={{ "data-preference-choice": "sample-density" }}
					options={[
						{ value: 1, label: "简要" },
						{ value: 2, label: "详细" },
					]}
					value={1}
					onPick={write}
				/>
			</ul>
		</div>
	);
}

function ReportDesk({ open, write }: { open?: OpenConversation; write: (value: number) => Promise<void> }) {
	const [tree] = useState(() => {
		const group = paneTree([chat, notes]);
		return splitPane(group, notes, group.paneGroup, "right");
	});
	const [focused, focus] = useState<PaneId | undefined>(chat);
	return (
		<div data-coding-app="desktop">
			<aside data-coding-sidebar="" />
			<main>
				<div data-coding-session={session}>
					<div data-coding-area={focused}>
						<PaneLayout
							tree={tree}
							focused={focused}
							onFocus={focus}
							onChange={() => assert.fail("检查偏好时不应改变分栏")}
							onClose={() => assert.fail("检查偏好时不应关闭分栏")}
							panes={[
								{
									pane: chat,
									title: "聊天",
									closable: false,
									content: (
										<div data-transcript-session={session}>
											<OpenConversationProvider value={open}>
												<section data-transcript="1">
													<div data-transcript-scroller="">
														<div data-selectable="">
															<div data-row-key="start">
																<article data-transcript-user="own">检查星图</article>
															</div>
															<div data-row-key="report">
																<Message.Root data-transcript-user="subagent">
																	<Message.Bubble>
																		<SenderLine
																			sender={{
																				kind: "subagent",
																				name: "观测员",
																				conversation: reportKey,
																				outcome: "answered",
																			}}
																		/>
																	</Message.Bubble>
																</Message.Root>
															</div>
															<div data-row-key="tool">
																<article data-transcript-activity="">步骤</article>
															</div>
															<div data-row-key="end">
																<article data-transcript-answer="final">处理完成</article>
															</div>
														</div>
													</div>
												</section>
											</OpenConversationProvider>
											<TranscriptDock>
												<Composer
													draft="sample-report"
													where={{ workspace: session, session, conversation: ids.conversation("1") }}
													send={async () => assert.fail("检查偏好时意外发送")}
												/>
											</TranscriptDock>
										</div>
									),
								},
								{ pane: notes, title: "侧栏", closable: true, content: <ReviewSide write={write} /> },
							]}
						/>
					</div>
				</div>
			</main>
		</div>
	);
}

it("工作台联测 · 主聊天计数排除工具和侧栏，打开回报及保存偏好失败不丢草稿", { timeout: 25000 }, async () => {
	const page = await setup(false);
	const writes: number[] = [];
	const opened: string[] = [];
	const write = async (value: number) => {
		writes.push(value);
		throw new Error("示例偏好保存被拒绝");
	};
	try {
		page.behavior.setViewport({ width: 1280, height: 900, phone: false });
		page.render(<ReportDesk open={(key) => opened.push(key)} write={write} />);
		const field = await page.screen.findByRole("textbox");
		await page.user.click(field);
		insertText(field, "星图草稿");
		const count = '[data-pane-tab="transcript"] [data-rb-frame-count]';
		await waitFor(() => assert.equal(document.querySelector(count)?.textContent, "已加载 3 条消息"));
		assert.equal(document.querySelectorAll("[data-rb-frame-count]").length, 1);
		expectRecipe("[data-rb-sender] [data-transcript-sender-open]", "btn");
		expectRecipe("[data-rb-sender-outcome]", "badge");
		await page.user.click(await page.screen.findByRole("button", { name: "打开 观测员 · 已回答 的会话" }));
		assert.deepEqual(opened, [reportKey]);
		assert.equal(document.activeElement === field, true);
		const trigger = await page.screen.findByRole("button", { name: /记录密度/ });
		expectRecipe("[data-rb-preference-row]", "list-cell");
		expectRecipe("[data-rb-preference-value]", "select-trigger");
		trigger.focus();
		await page.user.keyboard("{Enter}");
		await page.screen.findByRole("menuitemradio", { name: "详细" });
		expectRecipe("[data-rb-preference-menu]", "select-content");
		assert.equal(writes.length, 0);
		await page.user.keyboard("{End}{Enter}");
		await waitFor(() =>
			assert.equal(
				document.querySelector("[data-rb-preference-error]")?.textContent?.includes("示例偏好保存被拒绝"),
				true,
			),
		);
		assert.deepEqual(writes, [2]);
		assert.equal(trigger.querySelector("[data-rb-preference-value]")?.textContent, "简要");
		await waitFor(() => assert.equal(document.activeElement === trigger, true));
		assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "3");
		const report = document.querySelector<HTMLElement>('[data-row-key="report"]');
		assert.ok(report);
		report.hidden = true;
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "2"));
		report.hidden = false;
		page.render(<ReportDesk write={write} />);
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-transcript-sender-open]").length, 0);
			assert.equal(document.querySelectorAll("[data-rb-sender-outcome]").length, 1);
			assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "3");
		});
		assert.equal(field.isConnected, true);
		assert.equal(field.textContent, "星图草稿");
		assert.deepEqual(opened, [reportKey]);
		assert.deepEqual(writes, [2]);
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(
		document.querySelectorAll(
			"[data-rb-preference-error],[data-rb-preference-menu],[data-rb-sender],[data-rb-frame-count]",
		).length,
		0,
	);
});

// 由 Pi 真实的会话查询读取模拟代理。只有读取权限，任何写入都视作测试失败。
const sampleAgent = ids.thing("sample-agent", AgentKind);
const noWrite = async (): Promise<never> => assert.fail("切换文件来源不应修改会话");
function sampleRegistry() {
	const rows = standInValue<{ rows: SubagentRow[]; moreAfter: boolean }>({
		rows: [
			{
				conversation: reportKey,
				name: "观测员",
				model: null,
				location: null,
				run: { kind: "idle" },
				lastActivityAt: NO_TIME,
				forked: false,
			},
		],
		moreAfter: false,
	});
	return standIn(AgentKind, ({ self }) => ({
		subagents: () => rows.watch(self),
		conversations: () => standInValue({ rows: [], moreAfter: false }).watch(self),
		settings: () => standInValue({ rows: [], moreAfter: false }).watch(self),
		archivedSubagents: () => standInValue({ rows: [], moreAfter: false }).watch(self),
		model: () => standInValue(null).watch(self),
		location: () => standInValue(null).watch(self),
		main: () => standInValue(ROOT_MAIN).watch(self),
		setMain: noWrite,
		setModel: noWrite,
		setCompaction: noWrite,
		moveLocation: noWrite,
		setTools: noWrite,
		archiveAgent: noWrite,
		addAgent: noWrite,
	}));
}

function UsageButton({ value }: { value: number }) {
	const popup = usePopup();
	return (
		<div data-composer-figures="">
			<Popover.Root popup={popup}>
				<Popover.Trigger data-figure="context" aria-label="查看占用">
					<Meter.Root aria-hidden value={value} semantic={value >= 80 ? "warning" : "neutral"} render={<span />}>
						<Meter.Track render={<span />}>
							<Meter.Indicator render={<span />} />
						</Meter.Track>
					</Meter.Root>
					<span data-figure-value="">{value} / 100</span>
				</Popover.Trigger>
				<Popover.Portal>
					<Popover.Positioner>
						<Popover.Popup data-figure-detail="context">
							<section>
								<Popover.Title>占用明细</Popover.Title>
							</section>
						</Popover.Popup>
					</Popover.Positioner>
				</Popover.Portal>
			</Popover.Root>
		</div>
	);
}

function Monitor({ value, route }: { value: number; route: (id: string) => void }) {
	const [source, select] = useState(ROOT_MAIN);
	return (
		<div data-coding-app="desktop">
			<main>
				<div data-coding-session={session}>
					<div data-coding-area={chat}>
						<div data-pane-body="" data-pane={chat}>
							<TranscriptDock>
								<Composer
									draft="local-monitor"
									where={{ workspace: session, session, conversation: ROOT_MAIN }}
									send={noWrite}
									footer={
										<ComposerFooterView
											BuiltIn={({ figures }) => <div>{figures}</div>}
											pickers={null}
											location={null}
											figures={<UsageButton value={value} />}
										/>
									}
								/>
							</TranscriptDock>
						</div>
						<div data-pane-body="" data-pane={file}>
							<div data-pane-element="">
								<div data-coding-view={file}>
									<ConversationPicker
										session={session}
										value={source}
										onPick={(next) => {
											select(next);
											route(next);
										}}
									/>
									<section data-files-path="folder">
										<nav data-files-crumbs="">
											<ol />
										</nav>
										<section data-files-rows="">
											<button type="button" data-files-entry="星图" data-current="">
												星图
											</button>
										</section>
									</section>
								</div>
							</div>
						</div>
					</div>
				</div>
			</main>
		</div>
	);
}

it("工作台联测 · 在文件面板切换会话、撤销读取权限与打开用量明细互不干扰", { timeout: 25000 }, async () => {
	const page = await setup(false, true);
	const routes: string[] = [];
	const show = (value: number) => page.render(<Monitor value={value} route={(key) => routes.push(key)} />);
	try {
		show(82);
		const field = await page.screen.findByRole("textbox");
		await page.user.click(field);
		insertText(field, "记录草稿");
		const picker = '[data-rb-pane-picker="tone"]';
		const button = await waitFor(
			() => {
				const item = document.querySelector<HTMLButtonElement>(picker);
				assert.ok(item);
				assert.equal(item.getAttribute("data-pane-conversation"), ROOT_MAIN);
				return item;
			},
			{ timeout: 2500 },
		);
		expectRecipe(picker, "select-trigger");
		assert.equal(document.querySelectorAll('[data-rb-panel="files"]').length, 1);
		await page.user.click(button);
		const option = await page.screen.findByRole("option", { name: "观测员" });
		await waitFor(() => assert.equal(document.activeElement?.getAttribute("data-pane-conversation-item"), ROOT_MAIN));
		await page.user.keyboard("{End}");
		await waitFor(() => assert.equal(document.activeElement === option, true));
		assert.equal(routes.length, 0);
		await page.user.keyboard("{Enter}");
		await waitFor(() => {
			assert.equal(button.getAttribute("data-pane-conversation"), reportKey);
			assert.equal(document.activeElement === button, true);
		});
		assert.deepEqual(routes, [reportKey]);
		const context = await page.screen.findByRole("button", { name: "查看占用" });
		assert.equal(context.querySelector('[data-rb-context-gauge="warning"]')?.textContent, "82%");
		await page.user.click(context);
		await waitFor(() =>
			assert.equal(document.querySelectorAll('[data-figure-detail="context"][data-open]').length, 1),
		);
		expectRecipe('[data-figure-detail="context"][data-open]', "popover-content");
		await page.user.keyboard("{Escape}");
		await waitFor(() =>
			assert.equal(document.querySelectorAll('[data-figure-detail="context"][data-open]').length, 0),
		);
		show(55);
		await waitFor(() => assert.equal(context.querySelector('[data-rb-context-gauge="neutral"]')?.textContent, ""));
		await page.user.click(button);
		await page.screen.findByRole("option", { name: "观测员" });
		page.behavior.setTicks(sampleAgent, []);
		await waitFor(() =>
			assert.equal(document.querySelectorAll("[data-pane-conversation],[data-rb-pane-popup]").length, 0),
		);
		assert.deepEqual(routes, [reportKey]);
		assert.equal(field.isConnected, true);
		assert.equal(field.textContent, "记录草稿");
		assert.equal(context.querySelector("[data-figure-value]")?.textContent, "55 / 100");
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(
		document.querySelectorAll("[data-rb-pane-picker],[data-rb-pane-popup],[data-rb-panel],[data-rb-context-gauge]")
			.length,
		0,
	);
});
