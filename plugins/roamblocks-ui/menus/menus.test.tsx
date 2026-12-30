import assert from "node:assert/strict";
import { it } from "node:test";
import { SearchDialog } from "@earendil-works/elanor-react";
import { BACKGROUND_CONTEXT as ctx, epochOf, NO_TIME } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { ChatBubbleIcon, ContextMenu } from "@earendil-works/pi-roam/v1/web";
import {
	CommandGroup,
	CommandItem,
	CommandResultContent,
	useOpenCommandMenu,
} from "@earendil-works/pi-roam/v1/web/commands";
import { PreferenceChoice } from "@earendil-works/pi-roam/v1/web/preferences";
import { waitFor, within } from "@testing-library/dom";
import { toneClass } from "../shared/index.ts";
import { messages } from "./commands.tsx";
import { menusPlugin } from "./plugin.ts";
import web from "./web.tsx";

function setup() {
	return pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "preferences", "commands"],
			facets: [{ name: menusPlugin.name, facet: web }],
		},
		ctx,
	);
}

function Settings({ extra = false }: { extra?: boolean }) {
	return (
		<main>
			<div data-coding-place-settings="pi">
				<div data-coding-hosted-settings="">
					<div data-things-settings="workspace">
						<div data-things-workspace-settings="pi">
							<h3>个人偏好</h3>
							<ul>
								<li>
									<button type="button">主题</button>
								</li>
							</ul>
							<h3>工作空间</h3>
							<ul>
								<li>
									<button type="button">项目</button>
								</li>
							</ul>
							{extra && <h3>共享</h3>}
						</div>
					</div>
				</div>
			</div>
		</main>
	);
}

it("只有 Coding 主页面出现设置目录，更新分组后定位原标题，卸载恢复标记和焦点属性", async () => {
	const page = await setup();
	const root = document.documentElement;
	try {
		page.render(
			<div>
				<Settings />
			</div>,
		);
		await page.screen.findByRole("heading", { name: "个人偏好" });
		assert.equal(root.hasAttribute("data-rb-menus"), false);
		page.render(
			<>
				<div className="shell-side">
					<Settings />
				</div>
				<div data-coding-app="desktop">
					<Settings />
				</div>
			</>,
		);
		const index = await page.screen.findByRole("navigation", { name: "设置分组" });
		assert.equal(root.hasAttribute("data-rb-menus"), true);
		assert.equal(index.closest(".shell-side") !== null, false);
		page.render(
			<>
				<div className="shell-side">
					<Settings />
				</div>
				<div data-coding-app="desktop">
					<Settings extra />
				</div>
			</>,
		);
		await page.screen.findByRole("button", { name: "共享" });
		const desktop = within(index);
		const filter = await page.screen.findByRole("textbox", { name: "查找设置" });
		await page.user.type(filter, "项目");
		await desktop.findByRole("button", { name: /项目/ });
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(document.activeElement?.textContent, "项目"));
		await page.user.click(filter);
		await page.user.keyboard("{Escape}");
		await desktop.findByRole("button", { name: "工作空间" });
		const workspace = desktop.getByRole("button", { name: "工作空间" });
		await page.user.click(workspace);
		await waitFor(() => {
			assert.equal(workspace.getAttribute("aria-current"), "location");
			assert.equal(document.activeElement?.tagName, "H3");
			assert.equal(document.activeElement?.textContent, "工作空间");
			assert.equal(document.activeElement?.closest('[data-coding-app="desktop"]') !== null, true);
		});
		const oldHeading = document.activeElement;
		await page.user.tab();
		await waitFor(() => assert.equal(document.activeElement?.textContent, "项目"));
		page.render(
			<div key="phone" data-coding-app="phone">
				<Settings />
			</div>,
		);
		// render 异步提交，必须等旧目录卸载和新目录挂到窄屏页面后再取按钮。
		await waitFor(() => {
			assert.equal(index.isConnected, false);
			assert.equal(oldHeading?.hasAttribute("tabindex"), false);
			assert.equal(document.querySelectorAll('[data-coding-app="phone"] [data-rb-settings-index] nav').length, 1);
			assert.equal(
				document.querySelectorAll('[data-coding-app="phone"] [data-rb-settings-index] button:enabled').length,
				2,
			);
		});
		const phone = within(page.screen.getByRole("navigation", { name: "设置分组" }));
		const preferences = phone.getByRole("button", { name: "个人偏好" });
		const heading = page.screen.getByRole("heading", { name: "个人偏好" });
		assert.equal(preferences.isConnected && preferences.closest('[data-coding-app="phone"]') !== null, true);
		await page.user.click(preferences);
		await waitFor(() => {
			assert.equal(preferences.getAttribute("aria-current"), "location");
			assert.equal(document.activeElement === heading, true);
			assert.equal(heading.getAttribute("tabindex"), "-1");
		});
		await page.user.tab();
		await waitFor(() => assert.equal(document.activeElement?.textContent, "主题"));
		page.render(<Settings />);
		await waitFor(() => {
			assert.equal(root.hasAttribute("data-rb-menus"), false);
			assert.equal(Boolean(document.querySelector("[data-rb-settings-index]")), false);
			assert.equal(heading.hasAttribute("tabindex"), false);
		});
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(root.hasAttribute("data-rb-menus"), false);
});

function Inbox({ onOpen, count }: { onOpen: (request: string) => void; count: number }) {
	return (
		<div data-coding-app="desktop">
			<main>
				<section data-coding-inbox="">
					<div data-coding-inbox-list="">
						<ul>
							{["文档", "地图", "文档修订"].slice(0, count).map((title) => (
								<li key={title} data-coding-inbox-item={title}>
									<div>
										<div>
											<span data-coding-inbox-title="">{title}</span>
										</div>
										<button type="button" data-coding-inbox-row={title} onClick={() => onOpen(title)}>
											查看{title}
										</button>
									</div>
								</li>
							))}
						</ul>
					</div>
				</section>
			</main>
		</div>
	);
}

it("收件箱查找随已加载行变化，按键定位而后由原按钮打开，清空和关闭恢复标记", async () => {
	const page = await setup();
	const opened: string[] = [];
	const onOpen = (title: string) => {
		opened.push(title);
	};
	try {
		page.render(<Inbox count={2} onOpen={onOpen} />);
		const field = await page.screen.findByRole("textbox", { name: "查找已加载的请求" });
		await page.user.type(field, "文档");
		await page.screen.findByText("1 / 1");
		page.render(<Inbox count={3} onOpen={onOpen} />);
		await page.screen.findByText("1 / 2");
		await page.user.keyboard("{ArrowDown}");
		await waitFor(() => assert.equal(document.querySelector("[data-rb-inbox-hit]")?.textContent, "查看文档修订"));
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(document.activeElement?.textContent, "查看文档修订"));
		assert.equal(opened.length, 0);
		await page.user.keyboard("{Enter}");
		assert.deepEqual(opened, ["文档修订"]);
		await page.user.click(page.screen.getByRole("button", { name: "清空查找" }));
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-inbox-hit]")), false));
		await page.user.type(field, "缺失");
		await page.screen.findByText("无匹配");
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal((field as HTMLInputElement).value, ""));
		assert.equal(page.screen.getAllByRole("button", { name: /^查看/ }).length, 3);
		await page.user.type(field, "地图");
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-inbox-hit]")), true));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector("[data-rb-inbox-hit]")), false);
	assert.equal(document.documentElement.hasAttribute("data-rb-menus"), false);
});

function Search({ pick }: { pick: () => void }) {
	const open = useOpenCommandMenu();
	return (
		<div data-coding-app="desktop">
			<button
				type="button"
				onClick={() => open?.({ title: "文件", page: <CommandItem title="选中" onPick={pick} /> })}
			>
				打开搜索
			</button>
		</div>
	);
}

it("原生命令子页保留 Enter 选择，Alt+↑ 和返回按钮各自回到上一级", async () => {
	const page = await setup();
	let picked = 0;
	try {
		page.render(
			<Search
				pick={() => {
					picked++;
				}}
			/>,
		);
		const button = await page.screen.findByRole("button", { name: "打开搜索" });
		await page.user.click(button);
		const back = await page.screen.findByRole("button", { name: "返回上一级" });
		assert.equal(back.closest("[data-command-menu]") !== null, true);
		await waitFor(() => {
			assert.equal(
				document.querySelector("[data-command-menu] form")?.getAttribute("data-rb-menu-part"),
				"dialog-header",
			);
			assert.equal(
				document.querySelector("[data-command-menu] form + div")?.getAttribute("data-rb-menu-part"),
				"dialog-body",
			);
		});
		const field = document.querySelector<HTMLInputElement>("[data-command-menu] form input");
		assert.ok(Boolean(field));
		field?.focus();
		await page.user.keyboard("abc");
		await page.user.click(await page.screen.findByRole("button", { name: "清空搜索" }));
		await waitFor(() => {
			assert.equal(field?.value, "");
			assert.equal(document.activeElement === field, true);
			assert.equal(field?.dataset.rbMenuPart, "input");
		});
		await page.user.keyboard("{Alt>}{ArrowUp}{/Alt}");
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-search-back]")), false));
		assert.equal(Boolean(document.querySelector("[data-command-menu]")), true);
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-command-menu]")), false));
		await page.user.click(button);
		await page.user.click(await page.screen.findByRole("button", { name: "返回上一级" }));
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-search-back]")), false));
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-command-menu]")), false));
		await page.user.click(button);
		await page.screen.findByRole("button", { name: "返回上一级" });
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-command-row][data-highlighted]")), true));
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(picked, 1));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector("[data-rb-search-back]")), false);
});

it("原生右键菜单保留禁用和键盘选择", async () => {
	const page = await setup();
	let count = 0;
	try {
		page.render(
			<div data-coding-app="desktop">
				<ContextMenu.Root>
					<ContextMenu.Trigger render={<button type="button">操作</button>} />
					<ContextMenu.Portal>
						<ContextMenu.Positioner>
							<ContextMenu.Popup data-coding-context-menu="">
								<ContextMenu.Item disabled>只读</ContextMenu.Item>
								<ContextMenu.Item
									closeOnClick
									onClick={() => {
										count++;
									}}
								>
									打开
								</ContextMenu.Item>
							</ContextMenu.Popup>
						</ContextMenu.Positioner>
					</ContextMenu.Portal>
				</ContextMenu.Root>
			</div>,
		);
		const button = await page.screen.findByRole("button", { name: "操作" });
		await page.user.pointer({ keys: "[MouseRight]", target: button });
		const disabled = await page.screen.findByRole("menuitem", { name: "只读" });
		assert.equal(disabled.hasAttribute("data-disabled"), true);
		await waitFor(() => assert.equal(disabled.dataset.rbMenuPart, "menu-item"));
		await page.user.keyboard("{End}{Enter}");
		await waitFor(() => assert.equal(count, 1));
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-coding-context-menu]")), false));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
});

it("模型定位只滚动已加载项，卸载时还原原生样式和选择状态", async () => {
	const page = await setup();
	let picked = 0;
	let located = 0;
	try {
		page.render(
			<>
				<div data-coding-app="desktop" />
				<div role="menu" className={toneClass("menu-content")} data-coding-menu="" aria-label="已有菜单">
					<button type="button" role="menuitem" className={toneClass("menu-item")}>
						已有操作
					</button>
				</div>
				<div data-things-confirm="" role="dialog" aria-label="确认">
					<button type="button" data-things-confirm-go="" disabled>
						确认
					</button>
				</div>
				<div data-providers-models="" className="native">
					<div>
						<input data-providers-search="" aria-label="模型" />
					</div>
					<button type="button" data-providers-model="" data-selected="" onClick={() => picked++}>
						当前模型
					</button>
					<button type="button" data-providers-model="" disabled data-disabled="">
						不可用
					</button>
				</div>
				<div data-providers-levels="">
					<button type="button" data-providers-level="">
						思考级别
					</button>
				</div>
			</>,
		);
		const locate = await page.screen.findByRole("button", { name: "定位当前模型" });
		const model = page.screen.getByRole("button", { name: "当前模型" });
		assert.equal(page.screen.getByRole("menuitem", { name: "已有操作" }).hasAttribute("data-rb-menu-part"), false);
		assert.equal(page.screen.getByRole("dialog", { name: "确认" }).dataset.rbMenuPart, "dialog-content");
		assert.equal(page.screen.getByRole("button", { name: "确认" }).hasAttribute("disabled"), true);
		const popup = model.closest("[data-providers-models]");
		const field = page.screen.getByRole("textbox", { name: "模型" });
		model.scrollIntoView = () => {
			located++;
		};
		await page.user.click(locate);
		assert.equal(picked, 0);
		assert.equal(located, 1);
		assert.equal(document.activeElement === field, true);
		assert.equal(model.dataset.rbMenuPart, "select-item");
		assert.equal(popup?.getAttribute("data-rb-menu-part"), "select-content");
		assert.equal(page.screen.getByRole("button", { name: "思考级别" }).dataset.rbMenuPart, "select-item");
		await page.user.keyboard("{Alt>}{ArrowUp}{/Alt}");
		assert.equal(located, 2);
		assert.equal(page.errors.length, 0);
		page.render(null);
		await waitFor(() => assert.equal(model.isConnected, false));
		await waitFor(() => assert.equal(model.hasAttribute("data-rb-menu-part"), false));
		assert.equal(model.hasAttribute("data-selected"), true);
		assert.equal(popup?.className, "native");
	} finally {
		await page.close(ctx);
	}
});

it("确认框和浮层只绑定原标题、正文与按钮组，保留取消焦点和禁用状态", async () => {
	const page = await setup();
	let confirmed = 0;
	let cancelled = 0;
	const question = (
		<>
			<h2>操作确认</h2>
			<p>操作说明</p>
			<div>
				<button type="button" data-things-confirm-cancel="" onClick={() => cancelled++}>
					取消
				</button>
				<button type="button" data-things-confirm-go="" disabled onClick={() => confirmed++}>
					确认
				</button>
			</div>
		</>
	);
	try {
		page.render(
			<>
				<div data-coding-app="desktop" />
				<div data-things-confirm="" role="dialog" aria-label="确认框">
					<div>{question}</div>
				</div>
				<div data-things-confirm-popover="" role="dialog" aria-label="确认浮层">
					{question}
				</div>
			</>,
		);
		const popup = await page.screen.findByRole("dialog", { name: "确认浮层" });
		const modal = page.screen.getByRole("dialog", { name: "确认框" });
		await waitFor(() => {
			assert.equal(modal.dataset.rbMenuPart, "dialog-content");
			assert.equal(popup.dataset.rbMenuPart, "popover-content");
			for (const root of [modal, popup]) {
				assert.equal(root.querySelector("h2")?.getAttribute("data-rb-menu-part"), "dialog-title");
				assert.equal(root.querySelector("p")?.getAttribute("data-rb-menu-part"), "dialog-body");
				assert.equal(
					root.querySelector("[data-things-confirm-cancel]")?.parentElement?.dataset.rbMenuPart,
					"dialog-footer",
				);
				assert.equal(root.querySelector("[data-things-confirm-go]")?.hasAttribute("disabled"), true);
			}
		});
		const cancel = within(popup).getByRole("button", { name: "取消" });
		cancel.focus();
		await page.user.keyboard("{Enter}");
		assert.equal(document.activeElement === cancel, true);
		assert.equal(cancelled, 1);
		assert.equal(confirmed, 0);
		assert.equal(page.errors.length, 0);
		page.render(null);
		await waitFor(() => assert.equal(popup.isConnected, false));
		await waitFor(() => assert.equal(popup.querySelectorAll("[data-rb-menu-part]").length, 0));
		assert.equal(popup.hasAttribute("data-rb-menu-part"), false);
	} finally {
		await page.close(ctx);
	}
});

it("上下文抽屉、消费浮层、请求详情与启动页项目行按实际结构绑定", async () => {
	const page = await setup();
	let declined = 0;
	try {
		page.render(
			<>
				<div data-coding-app="desktop">
					<main>
						<section data-coding-inbox="">
							<div data-things-head="">
								<div>
									<h2 data-things-name="">收件箱</h2>
								</div>
							</div>
						</section>
						<div data-request-pane="">
							<div>
								<h3>历史</h3>
								<button type="button" data-sheet-close="">
									关闭
								</button>
							</div>
							<div>
								<div data-coding-inbox-detail="">
									<header>
										<div>
											<h2>请求摘要</h2>
										</div>
									</header>
									<div>
										<button type="button" onClick={() => declined++}>
											拒绝
										</button>
										<button type="button" disabled>
											同意
										</button>
									</div>
								</div>
							</div>
						</div>
					</main>
				</div>
				<div data-sheet-frame="drawer">
					<div>
						<h2>交接</h2>
						<button type="button" data-sheet-close="">
							返回
						</button>
					</div>
					<div>
						<div data-transcript-context-sheet="">
							<article data-transcript-context="">正文</article>
						</div>
					</div>
				</div>
				<div data-figure-detail="cost">
					<section>
						<header>
							<h2>消耗</h2>
							<span data-figure-headline="">数据</span>
						</header>
						<dl>
							<div data-part="input">
								<dt>输入</dt>
								<dd>金额</dd>
							</div>
						</dl>
					</section>
				</div>
				<div data-command-menu="">
					<div>
						<div role="listbox" aria-label="项目">
							<button type="button" data-command-row="" className={toneClass("list-cell")}>
								项目
							</button>
						</div>
					</div>
				</div>
			</>,
		);
		const decline = await page.screen.findByRole("button", { name: "拒绝" });
		await waitFor(() => {
			assert.equal(document.querySelector("[data-things-head]")?.getAttribute("data-rb-menu-part"), "dialog-header");
			assert.equal(document.querySelector("[data-things-name]")?.getAttribute("data-rb-menu-part"), "dialog-title");
			assert.equal(
				document.querySelector("[data-coding-inbox-detail] header h2")?.getAttribute("data-rb-menu-part"),
				"dialog-title",
			);
			assert.equal(decline.parentElement?.dataset.rbMenuPart, "dialog-footer");
			assert.equal(document.querySelector("[data-sheet-frame]")?.hasAttribute("data-rb-menu-part"), false);
			assert.equal(
				document.querySelector("[data-transcript-context-sheet]")?.parentElement?.dataset.rbMenuPart,
				"dialog-body",
			);
			assert.equal(
				document.querySelector("[data-figure-detail]")?.getAttribute("data-rb-menu-part"),
				"popover-content",
			);
			assert.equal(
				document.querySelector("[data-figure-detail] header")?.getAttribute("data-rb-menu-part"),
				"dialog-header",
			);
			assert.equal(
				document.querySelector("[data-figure-detail] dl")?.getAttribute("data-rb-menu-part"),
				"dialog-body",
			);
			assert.equal(document.querySelector("[data-command-row]")?.hasAttribute("data-rb-menu-part"), false);
		});
		assert.equal(declined, 0);
		assert.equal(page.screen.getByRole("button", { name: "同意" }).hasAttribute("disabled"), true);
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
});

function ResultPage({ pick }: { pick: () => void }) {
	const open = useOpenCommandMenu();
	const stamp = epochOf(new Date(2020, 2, 1, 13, 25).getTime());
	const title = messages.message("group");
	return (
		<div data-coding-app="desktop">
			<button
				type="button"
				onClick={() =>
					open?.({
						title: "消息",
						page: (
							<>
								<CommandGroup title={title}>
									<CommandItem title="首项" onPick={pick} />
									<SearchDialog.Result
										href="#message"
										data-search-hit=""
										onClick={(event) => event.preventDefault()}
									>
										<CommandResultContent icon={<ChatBubbleIcon />} timestamp={stamp}>
											<div>
												<span data-search-title="">
													Long title 长标题<span data-search-path=""> · 项目 / 会话</span>
												</span>
												<span data-search-excerpt="">
													搜索摘要 <strong>匹配项</strong>
												</span>
											</div>
										</CommandResultContent>
									</SearchDialog.Result>
									<CommandItem title="末项" onPick={pick} />
								</CommandGroup>
								<CommandGroup title={title}>{null}</CommandGroup>
							</>
						),
					})
				}
			>
				查找消息
			</button>
		</div>
	);
}

it("原生命令子页共享单个列表，消息结果的路径、摘要、时间与分组可访问", async () => {
	const page = await setup();
	let picked = 0;
	try {
		page.render(<ResultPage pick={() => picked++} />);
		await page.user.click(await page.screen.findByRole("button", { name: "查找消息" }));
		const result = await page.screen.findByText("匹配项");
		const popup = result.closest("[data-command-menu]");
		const field = popup?.querySelector("input");
		const groups = [...(popup?.querySelectorAll("[data-rb-command-group]") ?? [])];
		const hit = result.closest("[data-search-hit]");
		assert.equal(groups.length, 2);
		const titles = groups.map((group) => group.getAttribute("aria-labelledby"));
		assert.equal(new Set(titles).size, 2);
		for (const group of groups) {
			assert.equal(group.getAttribute("role"), "group");
			assert.equal(group.firstElementChild?.id, group.getAttribute("aria-labelledby"));
			assert.equal(group.firstElementChild?.hasAttribute("data-rb-command-heading"), true);
			assert.equal(Boolean(group.firstElementChild?.textContent), true);
		}
		assert.equal(groups[0].querySelectorAll(":scope > [data-command-row]").length, 2);
		assert.equal(groups[1].children.length, 1);
		assert.equal(popup?.querySelectorAll("[role=listbox]").length, 1);
		assert.equal(popup?.querySelectorAll("[data-rb-command-result]").length, 1);
		assert.equal(hit?.querySelectorAll("[data-search-title],[data-search-path],[data-search-excerpt]").length, 3);
		assert.equal(hit?.querySelector("time")?.dateTime, new Date(2020, 2, 1, 13, 25).toISOString());
		assert.equal(hit?.querySelector("time")?.dataset.rbCommandTime, "year");
		assert.equal(hit?.querySelector("[data-rb-command-icon]")?.getAttribute("aria-hidden"), "true");
		await waitFor(() => assert.equal(document.activeElement === field, true));
		await waitFor(() =>
			assert.equal(popup?.querySelector("[data-highlighted]")?.getAttribute("data-command-row"), "首项"),
		);
		await page.user.keyboard("{ArrowDown}");
		await waitFor(() => assert.equal(hit?.hasAttribute("data-highlighted"), true));
		await page.user.keyboard("{ArrowDown}{Enter}");
		await waitFor(() => assert.equal(picked, 1));
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-command-menu]")), false));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
});

it("缺失、NO_TIME、非法日期与无图标时保留原内容且省略空列", async () => {
	const page = await setup();
	try {
		page.render(
			<div data-coding-app="desktop">
				<CommandResultContent icon={null}>纯文本</CommandResultContent>
				<CommandResultContent icon={null} timestamp={NO_TIME}>
					未知
				</CommandResultContent>
				<CommandResultContent icon={null} timestamp={epochOf(Number.NaN)}>
					无效
				</CommandResultContent>
				<CommandResultContent icon={null} timestamp={epochOf(Date.now())}>
					今天
				</CommandResultContent>
			</div>,
		);
		await page.screen.findByText("今天");
		assert.equal(document.querySelectorAll("[data-rb-command-result]").length, 4);
		assert.equal(document.querySelectorAll("[data-rb-command-icon]").length, 0);
		assert.equal(document.querySelectorAll("[data-rb-command-time]").length, 1);
		assert.equal(document.querySelector("[data-rb-command-time]")?.getAttribute("data-rb-command-time"), "time");
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
});

it("桌面偏好在原生菜单内用键盘选择数值，取消和重复选择不写入", async () => {
	const page = await setup();
	const writes: number[] = [];
	try {
		page.behavior.setViewport({ width: 1200, height: 800, phone: false });
		page.render(
			<div data-coding-app="desktop">
				<ul>
					<PreferenceChoice<number>
						data={{ "data-preference-choice": "demo-count", "data-local-row": "a" }}
						label="显示数量"
						description="每页的项目数"
						value={0}
						options={[
							{ value: 0, label: "零" },
							{ value: 12, label: "十二" },
						]}
						onPick={async (value, context) => {
							assert.equal(Boolean(context), true);
							writes.push(value);
						}}
					/>
					<PreferenceChoice<string>
						label="空列表"
						description={undefined}
						value={null}
						placeholder="暂无选项"
						options={[]}
						onPick={async () => {
							writes.push(-1);
						}}
					/>
				</ul>
			</div>,
		);
		const trigger = await page.screen.findByRole("button", { name: /显示数量/ });
		assert.equal(trigger.getAttribute("data-preference-choice"), "demo-count");
		assert.equal(trigger.getAttribute("data-local-row"), "a");
		assert.equal(trigger.closest("li")?.hasAttribute("data-rb-preference-row"), true);
		assert.equal(trigger.hasAttribute("aria-describedby"), true);
		assert.equal(trigger.querySelector("[data-rb-preference-value]")?.textContent, "零");
		assert.equal(writes.length, 0);
		await page.user.click(page.screen.getByRole("button", { name: /空列表/ }));
		assert.equal(Boolean(document.querySelector("[data-rb-preference-menu]")), false);
		trigger.focus();
		await page.user.keyboard("{Enter}");
		const selected = await page.screen.findByRole("menuitemradio", { name: "零" });
		assert.equal(selected.getAttribute("aria-checked"), "true");
		assert.equal(selected.getAttribute("data-pick-option"), "0");
		assert.equal(selected.hasAttribute("data-rb-menu-part"), false);
		assert.equal(selected.closest("[data-rb-preference-menu]")?.hasAttribute("data-rb-menu-part"), false);
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(document.activeElement === trigger, true));
		assert.equal(writes.length, 0);
		await page.user.click(trigger);
		await page.user.click(await page.screen.findByRole("menuitemradio", { name: "零" }));
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-preference-menu]")), false));
		assert.equal(writes.length, 0);
		trigger.focus();
		await page.user.keyboard("{Enter}");
		await page.screen.findByRole("menuitemradio", { name: "十二" });
		await page.user.keyboard("{End}{Enter}");
		await waitFor(() => assert.deepEqual(writes, [12]));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll("[data-rb-preference-row],[data-rb-preference-menu]").length, 0);
});

it("只显示最近一次偏好写入的拒绝，迟到的失败不覆盖它", async () => {
	const page = await setup();
	const first = Promise.withResolvers<void>();
	const second = Promise.withResolvers<void>();
	const writes: string[] = [];
	try {
		page.behavior.setViewport({ width: 1200, height: 800, phone: false });
		page.render(
			<div data-coding-app="desktop">
				<ul>
					<PreferenceChoice<string>
						label="Language"
						description="This label can wrap when the available space is narrow."
						placeholder="未选择"
						value={null}
						options={[
							{ value: "", label: "浏览器" },
							{ value: "en", label: "English" },
						]}
						onPick={async (value) => {
							writes.push(value);
							await (value === "" ? first.promise : second.promise);
						}}
					/>
				</ul>
			</div>,
		);
		const trigger = await page.screen.findByRole("button", { name: /Language/ });
		assert.equal(trigger.querySelector("[data-rb-preference-value]")?.textContent, "未选择");
		assert.equal(trigger.hasAttribute("aria-describedby"), true);
		async function choose(name: string) {
			await page.user.click(trigger);
			await page.user.click(await page.screen.findByRole("menuitemradio", { name }));
			await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-preference-menu]")), false));
		}
		await choose("浏览器");
		await choose("浏览器");
		await choose("English");
		assert.deepEqual(writes, ["", "en"]);
		second.reject(new Error("最新拒绝"));
		await page.screen.findByText("最新拒绝");
		first.reject(new Error("旧拒绝"));
		await first.promise.catch(() => undefined);
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-rb-preference-error]").length, 1);
			assert.equal(document.querySelector("[data-error-line]")?.textContent, "最新拒绝");
			assert.equal(trigger.querySelector("[data-rb-preference-value]")?.textContent, "未选择");
		});
		assert.equal(page.errors.length, 0);
	} finally {
		first.resolve();
		second.resolve();
		await page.close(ctx);
	}
});

it("触屏和窄屏交给 PickRow，切换视口不保存，选择仍提交原值", async () => {
	const page = await setup();
	const writes: number[] = [];
	try {
		page.behavior.setViewport({ width: 1200, height: 900, phone: false });
		page.render(
			<div data-coding-app="desktop">
				<ul>
					<PreferenceChoice<number>
						label="宽度"
						description={undefined}
						data={{ "data-preference-choice": "demo-width" }}
						value={1}
						options={[
							{ value: 1, label: "窄" },
							{ value: 2, label: "宽" },
						]}
						onPick={async (value) => {
							writes.push(value);
						}}
					/>
				</ul>
			</div>,
		);
		const trigger = await page.screen.findByRole("button", { name: /宽度/ });
		await page.user.click(trigger);
		await page.screen.findByRole("menuitemradio", { name: "宽" });
		page.behavior.setViewport({ width: 1200, height: 900, phone: true });
		await waitFor(() => {
			assert.equal(Boolean(document.querySelector("[data-rb-preference-menu],[data-rb-preference-row]")), false);
			assert.equal(Boolean(document.querySelector("[data-preference-choice=demo-width]")), true);
		});
		assert.equal(writes.length, 0);
		page.behavior.setViewport({ width: 390, height: 844, phone: true });
		await waitFor(() =>
			assert.equal(Boolean(document.querySelector("[data-preference-choice=demo-width][data-narrow]")), true),
		);
		await page.user.click(page.screen.getByRole("button", { name: /宽度/ }));
		await page.user.click(await page.screen.findByRole("button", { name: "宽" }));
		await waitFor(() => assert.deepEqual(writes, [2]));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
});
