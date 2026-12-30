import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { CodingApp, Project } from "@earendil-works/pi-roam/v1/coding";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids, targetPath } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { plugin, useComponent } from "@earendil-works/pi-roam/v1/web";
import { type PaneId, PaneTabBar } from "@earendil-works/pi-roam/v1/web/layout";
import { waitFor } from "@testing-library/dom";
import { type ReactNode, useState } from "react";
import web from "./web.tsx";

const Welcome = plugin("dev.roamblocks.shell").component("assistant-welcome");

function setup() {
	return pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things"],
			facets: [{ name: "dev.roamblocks.frame", facet: web }],
		},
		ctx,
	);
}

it("切换排版，键盘关闭菜单，顶栏重挂载后保留选择，卸载后恢复原属性", async () => {
	const page = await setup();
	const root = document.documentElement;
	try {
		page.render(
			<>
				<div className="shell-strip-end" />
				<Welcome />
			</>,
		);
		const { screen, user } = page;
		const button = await screen.findByRole("button", { name: "工作台排版 · A 标准" });
		await screen.findByText("今天聊点什么？");
		assert.equal(root.dataset.rbLayout, "A");
		for (const layout of ["B", "C", "A", "C"]) {
			await user.click(button);
			const item = await screen.findByRole("menuitem", { name: new RegExp(`${layout} ·`) });
			await user.click(item);
			await screen.findByRole("button", { name: new RegExp(`工作台排版 · ${layout}`), expanded: false });
			assert.equal(root.dataset.rbLayout, layout);
		}
		button.focus();
		await user.keyboard("{Enter}");
		await screen.findByRole("menuitem", { name: /B ·/ });
		await user.keyboard("{Escape}");
		await waitFor(() => assert.equal(button.getAttribute("aria-expanded"), "false"));
		assert.equal(root.dataset.rbLayout, "C");
		page.render(<div className="shell-strip-end" key="next" />);
		await waitFor(() => assert.equal(button.isConnected, false));
		await screen.findByRole("button", { name: "工作台排版 · C 舒展" });
		assert.equal(screen.getAllByRole("button", { name: /工作台排版/ }).length, 1);
	} finally {
		await page.close(ctx);
	}
	assert.equal(root.dataset.rbLayout, undefined);
});

function Split({ sameArea }: { sameArea: boolean }) {
	return (
		<>
			<div className="shell-strip-end">
				<span className="shell-strip-slot">
					<button
						type="button"
						className="shell-strip-toggle shell-strip-toggle-end"
						aria-expanded="true"
						aria-label="收起右侧栏"
					/>
					<button
						type="button"
						className="shell-strip-toggle shell-strip-toggle-end"
						aria-expanded="true"
						aria-label="收起右侧栏"
					/>
				</span>
			</div>
			<div data-coding-area="left">
				<span className="shell-here" />
				{sameArea && <span className="shell-here" />}
			</div>
			{!sameArea && (
				<div data-coding-area="right">
					<span className="shell-here" />
				</div>
			)}
		</>
	);
}

it("同名右侧栏开关只在页脚属于同一个会话区域时标记合并", async () => {
	const page = await setup();
	try {
		page.render(<Split sameArea />);
		const button = await page.screen.findByRole("button", { name: /工作台排版/ });
		await waitFor(() => assert.equal(button.closest("[data-shared-area]") !== null, true));
		page.render(<Split sameArea={false} />);
		await waitFor(() => assert.equal(button.closest("[data-shared-area]") !== null, false));
		assert.equal(page.screen.getAllByRole("button", { name: "收起右侧栏" }).length, 2);
	} finally {
		await page.close(ctx);
	}
});

const root = ids.workspace("pi");
const project = ids.workspace("11111111-1111-7111-8111-111111111111");
const session = ids.session("22222222-2222-7222-8222-222222222222");
const other = ids.session("33333333-3333-7333-8333-333333333333");

const app = { kind: "app", app: CodingApp } as const;
const projectAddress = targetPath([root, project], { kind: "workspace", workspace: project }, app);
const sessionAddress = targetPath([root, project, session], { kind: "workspace", workspace: session }, app);
const settingsAddress = targetPath([root, project, session], { kind: "workspace", workspace: session }, app, [
	"~settings",
]);

function ChatBand({ onShow, children }: { onShow: () => void; children?: ReactNode }) {
	const Bar = useComponent(PaneTabBar);
	const [rail, setRail] = useState(0);
	const pane = "transcript" as PaneId;
	if (!Bar) return null;
	return (
		<div data-coding-app="desktop">
			<aside key={rail} data-coding-sidebar="">
				<button type="button" onClick={() => setRail(rail + 1)}>
					重挂侧栏
				</button>
			</aside>
			<div className="shell-strip-end" />
			<main>
				<div data-coding-session={session}>
					<div data-coding-area="transcript">
						<div data-direction="row">
							<div data-share="">
								<section data-pane-group="chat">
						<Bar
							band={{ "data-pane-tabs": "", "data-top-band": "", ref: undefined }}
							tabs={[
								{
									pane,
									mark: { "data-pane-tab": pane },
									title: "聊天",
									active: true,
									pending: false,
									unseen: false,
									closable: false,
									icon: undefined,
								},
							]}
							focused
							insertBefore={undefined}
							end={
								<button type="button" aria-label="添加视图">
									+
								</button>
							}
							actions={{ show: onShow, drag: () => {}, keep: () => {}, close: () => {} }}
						/>
						{children}
								</section>
							</div>
						</div>
					</div>
				</div>
			</main>
		</div>
	);
}

function Conversation({
	split = false,
	extra = false,
	width = 706,
	mounted = session,
}: {
	split?: boolean;
	extra?: boolean;
	width?: number;
	mounted?: typeof session;
}) {
	const [pressed, setPressed] = useState(false);
	const [dragStarted, setDragStarted] = useState(false);
	const [contextMenu, setContextMenu] = useState(false);
	const [middleClick, setMiddleClick] = useState(false);
	return (
		<div data-coding-app="desktop">
			<main>
				<div data-coding-session={mounted}>
					<div data-coding-area="transcript">
						<div
							data-pane-tabs=""
							data-pane-solo={split ? undefined : "transcript"}
							key={`${split}-${width}`}
							ref={(node) => {
								if (node) Object.defineProperty(node, "clientWidth", { value: width, configurable: true });
							}}
							style={{ paddingLeft: 24, paddingRight: 24 }}
						>
							<div role="tablist" aria-label="标签">
								<span data-pane-tab="transcript">
									<button
										type="button"
										role="tab"
										aria-selected="true"
										data-pressed={pressed}
										data-drag-started={dragStarted}
										data-context-menu={contextMenu}
										data-middle-click={middleClick}
										onClick={() => setPressed(true)}
										onPointerDown={(event) => {
											if (event.button === 0) setDragStarted(true);
										}}
										onContextMenu={() => setContextMenu(true)}
										onAuxClick={(event) => {
											if (event.button === 1) setMiddleClick(true);
										}}
									>
										<span data-pane-title="">聊天</span>
									</button>
								</span>
								{split && (
									<span data-pane-tab="files">
										<button type="button" role="tab" aria-selected="false">
											<span data-pane-title="">文件</span>
										</button>
									</span>
								)}
							</div>
							<span data-pane-group-end="">
								<button type="button" aria-label="添加视图">
									+
								</button>
							</span>
							<button data-pane-group-menu="" type="button" aria-label="标签组菜单" />
						</div>
					</div>
					{extra && <div data-coding-area="other" />}
				</div>
			</main>
		</div>
	);
}

it("显示工作区标题，键盘操作菜单，分屏重挂载、跨区和窄屏回退", { timeout: 30000 }, async () => {
	const page = await pageStandIns(
		{
			tree: {
				workspace: root,
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				children: [
					{
						workspace: project,
						kind: Project.name,
						name: "观测项目",
						children: [
							{ workspace: session, kind: SessionWorkspace.name, name: "今晚的星图" },
							{ workspace: other, kind: SessionWorkspace.name, name: "上一场观测" },
						],
					},
				],
			},
			// pageStandIns 装载翻译服务，内置页面插件各自提供消息目录。
			language: "en",
			defaultApp: CodingApp,
			builtIns: [
				"things",
				"translations",
				"transcript",
				"mentions",
				"preferences",
				"coding",
				"chrome",
				"commands",
				"layout",
				"sessions",
				"environments",
				"files",
				"harness",
				"providers",
			],
			facets: [{ name: "dev.roamblocks.frame", facet: web }],
			workspaceKinds: [Project, SessionWorkspace],
			address: sessionAddress,
		},
		ctx,
	);
	const { screen, user } = page;
	const heading = async () => {
		const place = await screen.findByText("观测项目");
		const identity = await screen.findByText("今晚的星图");
		const back = await screen.findByRole<HTMLButtonElement>("button", { name: "返回 观测项目" });
		const menu = await screen.findByRole("button", { name: "会话操作" });
		await waitFor(() => {
			assert.equal(back.isConnected && !back.disabled, true);
			assert.equal(menu.isConnected, true);
			assert.equal(Boolean(place.closest("[data-rb-session-title]")), true);
			assert.equal(Boolean(identity.closest("[data-rb-session-title]")), true);
		});
		return { identity, back, menu };
	};
	try {
		page.render(<Conversation />);
		const { menu, identity } = await heading();
		assert.equal(
			Boolean(identity.closest('[data-pane-tab="transcript"] [role="tab"] > [data-rb-session-title]')),
			true,
		);
		const tab = await screen.findByRole("tab", { name: /今晚的星图/ });
		assert.equal(tab.querySelector("[data-pane-title]")?.textContent, "聊天");
		assert.equal(screen.getAllByRole("button", { name: "标签组菜单" }).length, 1);
		assert.equal(screen.getAllByRole("button", { name: "添加视图" }).length, 1);
		assert.equal(screen.getAllByRole("tab").length, 1);
		const classes = tab.className;
		assert.equal(classes.length > 0, true);
		assert.equal(Boolean(tab.querySelector("[data-pane-title] [data-rb-session-title]")), false);
		await user.click(identity);
		await waitFor(() => {
			assert.equal(tab.getAttribute("data-pressed"), "true");
			assert.equal(tab.getAttribute("data-drag-started"), "true");
		});
		await user.pointer({ keys: "[MouseRight]", target: identity });
		await waitFor(() => assert.equal(tab.getAttribute("data-context-menu"), "true"));
		await user.pointer({ keys: "[MouseMiddle]", target: identity });
		await waitFor(() => assert.equal(tab.getAttribute("data-middle-click"), "true"));
		assert.equal(page.errors.length, 0);
		menu.focus();
		await user.keyboard("{Enter}");
		await screen.findByRole("menuitem", { name: "会话设置" });
		await screen.findByRole("menuitem", { name: "返回 观测项目" });
		await waitFor(() => assert.equal(menu.getAttribute("aria-expanded"), "true"));
		await user.keyboard("{Escape}");
		await waitFor(() => {
			assert.equal(menu.getAttribute("aria-expanded"), "false");
			assert.equal(Boolean(screen.queryByRole("menuitem", { name: "会话设置" })), false);
		});
		page.render(<Conversation mounted={other} />);
		await waitFor(() => assert.equal(Boolean(screen.queryByText("今晚的星图")), false));
		assert.equal(Boolean(tab.querySelector("[data-rb-session-title]")), false);
		assert.equal(tab.hasAttribute("title"), false);
		assert.equal(tab.className !== classes, true);
		assert.equal(Boolean(screen.queryByRole("button", { name: "会话操作" })), false);
		assert.equal(screen.getByText("聊天").textContent, "聊天");
		page.render(<Conversation />);
		await heading();
		page.render(<Conversation width={360} />);
		// 模拟桌面分栏缩窄。扣除两侧 24 后只剩 312，交回原生标签。
		await waitFor(() => {
			assert.equal(Boolean(screen.queryByText("今晚的星图")), false);
			assert.equal(Boolean(screen.queryByRole("button", { name: "会话操作" })), false);
		});
		assert.equal(screen.getByRole("tab").textContent, "聊天");
		assert.equal(screen.getAllByRole("button", { name: "标签组菜单" }).length, 1);
		page.render(<Conversation />);
		await heading();
		page.render(<Conversation split />);
		await screen.findByRole("tab", { name: "文件" });
		assert.equal(screen.getAllByRole("tab").length, 2);
		await heading();
		assert.equal(screen.getAllByRole("button", { name: "会话操作" }).length, 1);
		await screen.findByRole("button", { name: "添加视图" });
		assert.equal(screen.getAllByRole("button", { name: "标签组菜单" }).length, 1);
		page.render(<Conversation extra />);
		await waitFor(() => assert.equal(Boolean(screen.queryByText("今晚的星图")), false));
		assert.equal(screen.getByText("聊天").textContent, "聊天");
		page.render(<Conversation />);
		await heading();
		page.behavior.setViewport({ width: 390, height: 844, phone: true });
		await waitFor(() => assert.equal(Boolean(screen.queryByText("今晚的星图")), false));
		assert.equal(Boolean(screen.queryByRole("button", { name: "会话操作" })), false);
		assert.equal(screen.getByText("聊天").textContent, "聊天");
		page.behavior.setViewport({ width: 1280, height: 900, phone: false });
		const { back } = await heading();
		back.focus();
		await user.keyboard("{Enter}");
		await waitFor(() => {
			assert.equal(page.history.url, projectAddress);
			assert.equal(Boolean(screen.queryByText("今晚的星图")), false);
			assert.equal(Boolean(screen.queryByRole("button", { name: "会话操作" })), false);
		});
		page.back();
		await waitFor(() => assert.equal(page.history.url, sessionAddress));
		let shown = 0;
		page.render(
			<ChatBand
				onShow={() => {
					shown++;
				}}
			>
				<div data-pane-body="" data-pane="transcript">
					<div data-transcript-session={session}>
						<section data-transcript="main">
							<div data-transcript-scroller="">
								<div data-selectable="">
									<div data-row-key="first">
										<article data-transcript-user="own">
											<span />
										</article>
									</div>
									<div data-row-key="second">
										<article data-transcript-answer="final">
											<span />
										</article>
									</div>
									<div data-row-key="tool">
										<article data-transcript-call="tool">
											<span />
										</article>
									</div>
									<div data-row-key="empty">
										<article data-transcript-answer="final" />
									</div>
									<div data-row-key="hidden" hidden>
										<article data-transcript-user="own">
											<span />
										</article>
									</div>
									<div data-row-key="nested">
										<div>
											<article data-transcript-user="own">
												<span />
											</article>
										</div>
									</div>
									<div data-row-key="edge">
										<span data-transcript-edge="more" />
									</div>
								</div>
							</div>
						</section>
					</div>
					<div data-pane-kept="other">
						<div data-transcript-scroller="" />
					</div>
					<div data-subagents-pane="nested">
						<div data-transcript-scroller="" />
					</div>
				</div>
			</ChatBand>,
		);
		// 会话地址先恢复，旧 Conversation 的标题可能仍在。等新标签和同一栏的菜单一起就绪。
		await waitFor(() => {
			const title = screen
				.queryByText("今晚的星图")
				?.closest(
					'[data-rb-frame-tab="tone"][data-pane-tab="transcript"] > [role="tab"] > [data-rb-session-title]',
				);
			assert.equal(Boolean(title), true);
			const band = title?.closest("[data-pane-tabs]");
			assert.equal(Boolean(band?.querySelector('button[aria-label="会话操作"]')), true);
		});
		const restored = await heading();
		assert.equal(Boolean(restored.identity.closest('[data-rb-frame-tab="tone"]')), true);
		const liveBand = restored.identity.closest<HTMLElement>('[data-rb-frame-band="tone"]');
		assert.equal(liveBand?.getAttribute("data-pane-solo"), "transcript");
		assert.equal(Boolean(liveBand?.querySelector("[data-pane-group-menu]")), false);
		assert.equal(Boolean(liveBand?.querySelector("[data-pane-group-end]")), true);
		assert.equal(document.querySelectorAll('[data-rb-frame-tab="tone"]').length, 1);
		assert.equal(document.querySelectorAll("[data-rb-session-title]").length, 1);
		const count = "[data-rb-frame-count]";
		const meta = "[data-rb-session-title]";
		await waitFor(() => {
			assert.equal(document.querySelector(count)?.textContent, "2 messages loaded");
			assert.equal(document.querySelector(meta)?.getAttribute("data-rb-frame-meta"), "expanded");
		});
		const area = document.querySelector<HTMLElement>("[data-coding-area]");
		const group = document.querySelector<HTMLElement>("[data-pane-group]");
		const titleRoot = document.querySelector<HTMLElement>(meta);
		const row = group?.closest("[data-direction]");
		if (!area || !group || !titleRoot || !row || !liveBand) assert.fail("聊天分栏缺失");
		// 同一分栏的标签右侧有浮轨留位，按钮还需避开系统控件。
		area.getBoundingClientRect = () => new window.DOMRect(319.2, 0, 1216.8, 800);
		group.getBoundingClientRect = () => new window.DOMRect(319.2, 0, 1154.8, 800);
		titleRoot.getBoundingClientRect = () => new window.DOMRect(396.8, 12, 887.2, 26.4);
		const at = () => {
			const bounds = titleRoot.getBoundingClientRect();
			return bounds.left + bounds.width * Number.parseFloat(titleRoot.style.getPropertyValue("--rb-frame-center")) / 100;
		};
		window.dispatchEvent(new Event("resize"));
		await waitFor(() => {
			assert.equal(titleRoot.dataset.rbFrameCenter, "area");
			assert.equal(Math.abs(at() - 927.6) < 0.01, true);
		});
		const secondGroup = document.createElement("div");
		secondGroup.dataset.share = "0.4";
		secondGroup.getBoundingClientRect = () => new window.DOMRect(1006, 0, 530, 800);
		group.getBoundingClientRect = () => new window.DOMRect(319.2, 0, 686.8, 800);
		titleRoot.getBoundingClientRect = () => new window.DOMRect(396.8, 12, 490, 26.4);
		row.append(secondGroup);
		await waitFor(() => {
			assert.equal(titleRoot.dataset.rbFrameCenter, "group");
			assert.equal(Math.abs(at() - 662.6) < 0.01, true);
		});
		titleRoot.getBoundingClientRect = () => new window.DOMRect(418, 12, 464, 26.4);
		liveBand.style.setProperty("--shell-clear-right", "20px");
		await waitFor(() => assert.equal(Math.abs(at() - 662.6) < 0.01, true));
		titleRoot.getBoundingClientRect = () => new window.DOMRect(396.8, 12, 887.2, 26.4);
		secondGroup.style.display = "none";
		await waitFor(() => {
			assert.equal(titleRoot.dataset.rbFrameCenter, "area");
			assert.equal(Math.abs(at() - 927.6) < 0.01, true);
		});
		titleRoot.getBoundingClientRect = () => new window.DOMRect(0, 0, 0, 0);
		window.dispatchEvent(new Event("resize"));
		await waitFor(() => assert.equal(titleRoot.hasAttribute("data-rb-frame-center"), false));
		secondGroup.remove();
		titleRoot.getBoundingClientRect = () => new window.DOMRect(396.8, 12, 887.2, 26.4);
		await waitFor(() => assert.equal(Math.abs(at() - 927.6) < 0.01, true));
		const sidebar = document.querySelector("[data-coding-sidebar]");
		const first = document.querySelector<HTMLElement>('[data-row-key="first"]');
		const list = first?.parentElement;
		if (!sidebar || !first || !list) assert.fail("模拟聊天结构缺失");
		sidebar.setAttribute("data-collapsed", "");
		await waitFor(() => assert.equal(document.querySelector(meta)?.getAttribute("data-rb-frame-meta"), "collapsed"));
		await user.click(screen.getByRole("button", { name: "重挂侧栏" }));
		await waitFor(() => assert.equal(document.querySelector(meta)?.getAttribute("data-rb-frame-meta"), "expanded"));
		document.querySelector("[data-coding-sidebar]")?.setAttribute("data-collapsed", "");
		await waitFor(() => assert.equal(document.querySelector(meta)?.getAttribute("data-rb-frame-meta"), "collapsed"));
		first.hidden = true;
		await waitFor(() => assert.equal(document.querySelector(count)?.textContent, "1 message loaded"));
		const second = list.querySelector<HTMLElement>('[data-row-key="second"]');
		if (!second) assert.fail("第二条消息缺失");
		second.hidden = true;
		await waitFor(() => assert.equal(Boolean(document.querySelector(count)), false));
		second.hidden = false;
		first.hidden = false;
		const third = first.cloneNode(true) as HTMLElement;
		third.dataset.rowKey = "third";
		list.append(third);
		await waitFor(() => assert.equal(document.querySelector(count)?.textContent, "3 messages loaded"));
		third.dataset.rowKey = "edge";
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "2"));
		third.dataset.rowKey = "recycled";
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "3"));
		third.remove();
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "2"));
		const duplicate = document.createElement("div");
		duplicate.dataset.transcriptScroller = "";
		list.parentElement?.parentElement?.append(duplicate);
		await waitFor(() => assert.equal(Boolean(document.querySelector(count)), false));
		duplicate.remove();
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "2"));
		const owner = list.closest("[data-transcript-session]");
		owner?.setAttribute("data-transcript-session", other);
		await waitFor(() => assert.equal(Boolean(document.querySelector(count)), false));
		owner?.setAttribute("data-transcript-session", session);
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "2"));
		const realTab = restored.identity.closest<HTMLElement>('[role="tab"]');
		if (!realTab) assert.fail("聊天标签缺失");
		Object.defineProperty(realTab, "clientWidth", { value: 300, configurable: true });
		realTab.setAttribute("aria-selected", "true");
		await waitFor(() => assert.equal(Boolean(document.querySelector(count)), false));
		Object.defineProperty(realTab, "clientWidth", { value: 520, configurable: true });
		realTab.setAttribute("aria-selected", "true");
		await waitFor(() => assert.equal(document.querySelector(count)?.getAttribute("data-rb-frame-count"), "2"));
		for (const layout of ["B", "C", "A"]) {
			await user.click(await screen.findByRole("button", { name: /工作台排版/ }));
			await user.click(await screen.findByRole("menuitem", { name: new RegExp(`${layout} ·`) }));
			await waitFor(() => {
				assert.equal(document.documentElement.dataset.rbLayout, layout);
				assert.equal(Boolean(document.querySelector(count)), layout === "A");
				assert.equal(titleRoot.hasAttribute("data-rb-frame-center"), layout === "A");
			});
		}
		await user.click((await heading()).identity);
		await waitFor(() => assert.equal(shown, 1));
		page.behavior.setLanguage("zh-Hans");
		await screen.findByText("已加载 2 条消息");
		const localized = await heading();
		await user.click(localized.menu);
		await user.click(await screen.findByRole("menuitem", { name: "会话设置" }));
		await waitFor(() => {
			assert.equal(page.history.url, settingsAddress);
			assert.equal(localized.menu.getAttribute("aria-expanded"), "false");
			assert.equal(Boolean(screen.queryByRole("menuitem", { name: "会话设置" })), false);
		});
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector("[data-rb-session-title]")), false);
	assert.equal(Boolean(document.querySelector("[data-rb-frame-count]")), false);
	assert.equal(page.errors.length, 0);
});

function Toolbar({ hidden = false, other = false }: { hidden?: boolean; other?: boolean }) {
	const [expanded, setExpanded] = useState(false);
	return (
		<>
			<div className="shell-strip-end">
				<span className="shell-strip-slot">
					<button type="button" className="shell-strip-toggle-end" aria-label="原生右侧栏" />
				</span>
			</div>
			<div data-coding-area="left">
				<span className="shell-here" />
				{!other && (
					<div data-rb-dock="" hidden={hidden}>
						<button
							type="button"
							data-rb-dock-toggle=""
							aria-expanded={expanded}
							aria-label="工具区"
							ref={(node) => {
								if (node)
									Object.defineProperty(node, "getClientRects", {
										configurable: true,
										value: () => [new window.DOMRect(0, 0, 32, 32)],
									});
							}}
							onClick={() => setExpanded(!expanded)}
						/>
					</div>
				)}
			</div>
			{other && (
				<div data-coding-area="right">
					<div data-rb-dock="">
						<button type="button" data-rb-dock-toggle="" aria-expanded="true" />
					</div>
				</div>
			)}
		</>
	);
}

it("同区代理工具区开关，隐藏和跨区时撤销代理，卸载后保留原生入口", async () => {
	const page = await setup();
	try {
		page.render(<Toolbar />);
		const { screen, user } = page;
		const toggle = await screen.findByRole("button", { name: "展开右侧栏" });
		await user.click(toggle);
		await waitFor(() => assert.equal(toggle.getAttribute("aria-expanded"), "true"));
		assert.equal(screen.getByRole("button", { name: "工具区" }).getAttribute("aria-expanded"), "true");
		page.render(<Toolbar hidden />);
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-frame-toggle]")), false));
		assert.equal(Boolean(screen.getByRole("button", { name: "原生右侧栏" })), true);
		page.render(<Toolbar />);
		await screen.findByRole("button", { name: "收起右侧栏" });
		page.render(<Toolbar other />);
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-frame-toggle]")), false));
		assert.equal(Boolean(screen.getByRole("button", { name: "原生右侧栏" })), true);
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector("[data-rb-frame-toggle]")), false);
});
