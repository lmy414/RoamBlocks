import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx, defineFacet } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { AppsIcon, plugin } from "@earendil-works/pi-roam/v1/web";
import type { SessionTabs } from "@earendil-works/pi-roam/v1/web/coding";
import type { PaneId } from "@earendil-works/pi-roam/v1/web/layout";
import { SessionParts, sidePart } from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { useRef, useState } from "react";
import { leadPart } from "./quick-panels.ts";
import { DockAnchor } from "./web.tsx";

const bunny = plugin("dev.roamblocks.bunny");
const token = bunny.sidePart<undefined>("desk");
const messages = bunny.messages({ en: { title: "工作台" }, "zh-Hans": { title: "工作台" } });
const desk = `side:${token.part}` as PaneId;
const chat = "transcript" as PaneId;
const other = bunny.sidePart<undefined>("other");
const steps = "side:pi.transcript.steps" as PaneId;
const childPane = "side:pi.subagents.pane/2" as PaneId;
const thing = ids.thing("note");
const profile = `side:${leadPart}` as PaneId;
const fullPanels = [
	{ token: plugin("pi.files").sidePart<undefined>("pane"), title: "文件" },
	{ token: plugin("pi.terminals").sidePart<undefined>("pane"), title: "终端" },
	{ token: plugin("pi.vcs").sidePart<undefined>("changes"), title: "更改" },
	{ token: plugin("dev.roamblocks.lead").sidePart<undefined>("lead"), title: "总管档案" },
];
const fixture = defineFacet((_host, self) => {
	self.contribute(SessionParts, [
		sidePart({ token, title: messages.message("title"), icon: AppsIcon, component: () => null }),
		sidePart({ token: other, title: messages.message("title"), icon: AppsIcon, component: () => null }),
		...fullPanels.map(({ token }) =>
			sidePart({ token, title: messages.message("title"), icon: AppsIcon, component: () => null }),
		),
	]);
});

function Example({
	extra = false,
	objectsOnly = false,
	full = false,
}: {
	extra?: boolean;
	objectsOnly?: boolean;
	full?: boolean;
}) {
	const area = useRef<HTMLDivElement>(null);
	const [main, setMain] = useState(true);
	const [child, setChild] = useState(true);
	const [shown, show] = useState(chat);
	const [opened, setOpened] = useState(false);
	const [profileOpen, setProfileOpen] = useState(false);
	const [made, setMade] = useState(false);
	const [added, setAdded] = useState("");
	const [zoomed, setZoomed] = useState(false);
	const [side, setSide] = useState(full ? steps : desk);
	const [unseen, setUnseen] = useState(true);
	const additional = (pane: PaneId, title: string) => ({
		pane,
		title,
		kind: "part" as const,
		icon: AppsIcon,
		unseen: pane === steps && unseen,
		closable: true,
		pending: false,
		shown: shown === pane,
	});
	const tabs: SessionTabs = {
		area,
		shown,
		views: [
			{
				pane: chat,
				kind: "transcript",
				title: "聊天",
				icon: undefined,
				unseen: false,
				closable: false,
				pending: false,
				shown: shown === chat,
			},
			...(opened
				? [
						{
							pane: desk,
							kind: "part" as const,
							title: "工作台",
							icon: AppsIcon,
							unseen: false,
							closable: true,
							pending: false,
							shown: shown === desk,
						},
					]
				: []),
			...(extra || full ? [additional(steps, "步骤")] : []),
			...(extra ? [additional(childPane, "子代理")] : []),
			...(profileOpen ? [additional(profile, "总管档案")] : []),
		],
		entries: [
			...(opened || objectsOnly ? [] : [{ part: token.part, title: "工作台", icon: AppsIcon }]),
			...(full
				? fullPanels
						.filter(({ token }) => token.part !== leadPart || !profileOpen)
						.map(({ token, title }) => ({ part: token.part, title, icon: AppsIcon }))
				: []),
			...(extra
				? [
						{ part: other.part, title: "其他面板", icon: AppsIcon },
						{ part: "pi.transcript.steps", title: "缺少步骤", icon: AppsIcon },
						{ part: "pi.subagents.pane", title: "缺少子代理", icon: AppsIcon },
					]
				: []),
		],
		things: {
			kind: "ready",
			rows: extra || objectsOnly ? [{ thing, name: "笔记", kind: ids.kind("pi.things.pi") }] : [],
		},
		make: extra ? () => setMade(true) : undefined,
		close: () => assert.fail("收起时应保留标签"),
		keep: () => {},
		show: (pane) => {
			show(pane);
			if (pane === steps) setUnseen(false);
			if (pane !== chat && pane !== childPane) setSide(pane);
		},
		open: (pick) => {
			if (pick.kind === "thing") {
				setAdded(pick.thing);
				return;
			}
			if (pick.part === leadPart) {
				assert.equal(profileOpen, false);
				setProfileOpen(true);
				show(profile);
				return;
			}
			if (pick.part === other.part) {
				setAdded(pick.part);
				return;
			}
			assert.deepEqual(pick, { kind: "part", part: token.part });
			assert.equal(opened, false);
			setOpened(true);
			show(desk);
		},
	};
	return (
		<div data-coding-app="desktop">
			<button type="button" onClick={() => setMain(!main)}>
				切换主对话
			</button>
			<button type="button" onClick={() => setChild(!child)}>
				切换子代理
			</button>
			<button type="button" onClick={() => tabs.show(desk)}>
				原生标签切换
			</button>
			<button type="button" onClick={() => show(chat)}>
				聊天获焦
			</button>
			<button type="button" onClick={() => setZoomed(!zoomed)}>
				切换放大
			</button>
			<div data-coding-area={shown} data-added={added} data-made={made} ref={area}>
				<div data-pane-layout="">
					<div data-zoomed={zoomed ? "" : undefined}>
						<div data-direction="row">
							<div data-share="">
								<div data-pane-body="" data-pane={chat} />
							</div>
							<div data-pane-divider="" />
							{(opened || full) && (
								<div data-share="">
									<div data-pane-body="" data-pane={side} />
								</div>
							)}
							{extra && (
								<div data-share="">
									<div data-pane-body="" data-pane={childPane} />
								</div>
							)}
						</div>
					</div>
				</div>
				{child && (
					<div data-subagents-pane="test">
						<DockAnchor tabs={tabs} />
					</div>
				)}
				{main && <DockAnchor tabs={tabs} />}
			</div>
		</div>
	);
}

function limit(step: string) {
	return {
		timeout: 3000,
		onTimeout: (error: Error) => new Error(`${step}（3 秒）\n${error.message}`),
	};
}

function check(step: string, verify: () => void) {
	return waitFor(verify, limit(step));
}

function setup() {
	return pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences"],
			facets: [{ name: "dev.roamblocks.bunny", facet: fixture }],
		},
		ctx,
	);
}

it("同一区域只显示一条工具栏，两个编辑器均可卸载，接手时保留折叠和标签", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		page.render(<Example />);
		const { screen, user } = page;
		const click = async (name: string) => user.click(screen.getByRole("button", { name }));
		const count = () => document.querySelectorAll('[data-coding-area] > [aria-label="会话工具栏"]').length;
		await screen.findByRole("button", { name: "打开 工作台" }, limit("等待打开 工作台"));
		await check("首次挂载只有一条工具栏", () => assert.equal(count(), 1));
		await click("打开 工作台");
		await screen.findByRole("button", { name: "收起 工作台" }, limit("首次打开工作台"));
		await click("收起 工作台");
		await click("收起工具栏");
		await check("细把手保留唯一分屏开关", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-compact] [data-rb-dock-toggle]").length, 1);
			assert.equal(document.querySelectorAll('[data-rb-dock] [data-rb-rail-icon="expand"]').length, 1);
			assert.equal(document.querySelectorAll("[data-rb-dock] > [aria-hidden=true]").length, 0);
			assert.equal(Boolean(screen.queryByRole("button", { name: "更多视图" })), false);
		});
		await check("选中工作台后收起", () => assert.equal(document.querySelectorAll("[data-folded]").length, 1));
		await click("切换主对话");
		await check("子代理接手后只有一条工具栏", () => assert.equal(count(), 1));
		await check("子代理接手时保留折叠", () => assert.equal(document.querySelectorAll("[data-folded]").length, 1));
		await check("子代理接手时保留细把手", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-compact]").length, 1);
		});
		await click("展开工具栏");
		await click("打开 工作台");
		await check("子代理展开工作台", () => assert.equal(document.querySelectorAll("[data-folded]").length, 0));
		await click("切换主对话");
		await click("切换子代理");
		await check("主对话接手后只有一条工具栏", () => assert.equal(count(), 1));
		await click("收起 工作台");
		await check("卸载前收起工作台", () => assert.equal(document.querySelectorAll("[data-folded]").length, 1));
		await click("切换主对话");
		await check("最后一个编辑器卸载", () => assert.equal(count(), 0));
		await click("切换子代理");
		await check("重新挂载子代理", () => assert.equal(count(), 1));
		await check("重新挂载后清除折叠", () => assert.equal(document.querySelectorAll("[data-folded]").length, 0));
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll('[aria-label="会话工具栏"]').length, 0);
});

it("分屏中聊天获焦后，点击可见面板收起，再由区域开关恢复原标签", async () => {
	const page = await setup();
	try {
		page.render(<Example />);
		const { screen, user } = page;
		const toggle = await screen.findByRole("button", { name: "展开工具区" }, limit("等待展开工具区"));
		assert.equal(toggle.matches("[data-coding-area] > [data-rb-dock] [data-rb-dock-toggle]"), true);
		const expectExpanded = (step: string, value: boolean) =>
			check(step, () => assert.equal(toggle.getAttribute("aria-expanded"), String(value)));
		await check("聊天独占时提供完整菜单", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-replaces-add]").length, 1);
		});
		await user.click(toggle);
		await expectExpanded("首次展开", true);
		await check("分屏保留原生添加入口", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-replaces-add]").length, 0);
			assert.equal(document.querySelectorAll("[data-rb-dock][data-expanded]").length, 1);
		});
		await user.click(screen.getByRole("button", { name: "聊天获焦" }));
		await user.click(await screen.findByRole("button", { name: "收起 工作台" }, limit("等待收起 工作台")));
		await expectExpanded("聊天获焦后开关收起", false);
		await check("聊天获焦后收起", () =>
			assert.equal(Boolean(document.querySelector("[data-rb-dock][data-folded]")), true),
		);
		toggle.focus();
		await user.keyboard("{Enter}");
		await expectExpanded("键盘恢复后开关展开", true);
		await check("键盘恢复工作台", () =>
			assert.equal(toggle.closest("[data-coding-area]")?.getAttribute("data-coding-area"), desk),
		);
		toggle.click();
		await expectExpanded("顶栏代理收起", false);
		await check("顶栏代理保留工作台并切回聊天", () => {
			assert.equal(toggle.closest("[data-coding-area]")?.getAttribute("data-coding-area"), chat);
			assert.equal(Boolean(document.querySelector("[data-rb-dock][data-folded]")), true);
			assert.equal(Boolean(document.querySelector(`[data-pane-body][data-pane="${desk}"]`)), true);
		});
		await user.click(screen.getByRole("button", { name: "原生标签切换" }));
		await expectExpanded("原生标签解除折叠", true);
		await user.click(screen.getByRole("button", { name: "聊天获焦" }));
		await check("原生标签回聊天后仍展开", () => {
			assert.equal(toggle.getAttribute("aria-expanded"), "true");
			assert.equal(screen.getByRole("button", { name: "收起 工作台" }).getAttribute("aria-pressed"), "true");
		});
		toggle.click();
		await expectExpanded("缩窄前再次收起", false);
		await user.click(screen.getByRole("button", { name: "收起工具栏" }));
		await check("折叠浮轨后顶栏仍可展开工具区", () => {
			assert.equal(toggle.isConnected, true);
			assert.equal(document.querySelectorAll("[data-rb-dock-toggle]").length, 1);
		});
		toggle.click();
		await expectExpanded("细把手状态下顶栏展开", true);
		toggle.click();
		await expectExpanded("细把手状态下顶栏收起", false);
		page.behavior.setViewport({ width: 850, height: 800, phone: false });
		await check("缩窄时工具栏退出", () => assert.equal(Boolean(document.querySelector("[data-rb-dock]")), false));
		page.behavior.setViewport({ width: 1280, height: 900, phone: false });
		await check("放宽后重新挂载唯一工具栏", () => {
			assert.equal(document.querySelectorAll("[data-coding-area] > [data-rb-dock]").length, 1);
			assert.equal(toggle.isConnected, false);
		});
		await check("放宽后清除折叠", () => assert.equal(Boolean(document.querySelector("[data-folded]")), false));
		const restored = await screen.findByRole("button", { name: "收起工具区" }, limit("放宽后开关恢复展开"));
		assert.equal(restored.getAttribute("aria-expanded"), "true");
		await check("放宽后保留把手状态", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-compact]").length, 1);
		});
		await user.click(screen.getByRole("button", { name: "展开工具栏" }));
		restored.click();
		await check("重挂载后顶栏代理仍能收起", () => assert.equal(restored.getAttribute("aria-expanded"), "false"));
		await user.click(screen.getByRole("button", { name: "切换放大" }));
		await check("放大时工具栏退出", () => assert.equal(Boolean(document.querySelector("[data-rb-dock]")), false));
		await user.click(screen.getByRole("button", { name: "切换放大" }));
		await screen.findByRole("button", { name: "收起工具区" }, limit("取消放大后恢复工具栏"));
		await check("取消放大后解除折叠", () => assert.equal(Boolean(document.querySelector("[data-folded]")), false));
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector("[data-rb-dock]")), false);
});

it("更多视图按原 pane 切换步骤和子代理，按授权打开面板、会话对象及新建入口", async () => {
	const page = await setup();
	try {
		page.render(<Example extra />);
		const { screen, user } = page;
		const menu = await screen.findByRole("button", { name: "更多视图" }, limit("等待更多视图"));
		const choose = async (name: string) => {
			await user.click(menu);
			await user.click(await screen.findByRole("menuitem", { name }, limit(`等待菜单项 ${name}`)));
			await check(`选择 ${name} 后关闭菜单`, () => assert.equal(menu.getAttribute("aria-expanded"), "false"));
		};
		const area = () => menu.closest("[data-coding-area]");
		await check("未读步骤显示角标", () => {
			assert.equal(
				Boolean(screen.getByRole("button", { name: "打开 步骤" }).querySelector("[data-rb-unseen]")),
				true,
			);
		});
		menu.focus();
		await user.keyboard("{Enter}");
		await screen.findByRole("menuitem", { name: "子代理" }, limit("等待子代理"));
		await check("过滤缺少片段的入口", () => {
			assert.equal(Boolean(screen.queryByText("缺少步骤")), false);
			assert.equal(Boolean(screen.queryByText("缺少子代理")), false);
		});
		await user.keyboard("{Escape}");
		await check("Esc 关闭菜单", () => assert.equal(menu.getAttribute("aria-expanded"), "false"));
		await choose("子代理");
		await check("切换子代理", () => assert.equal(area()?.getAttribute("data-coding-area"), childPane));
		await user.click(screen.getByRole("button", { name: "收起工具区" }));
		await user.click(await screen.findByRole("button", { name: "展开工具区" }, limit("等待展开工具区")));
		await check("恢复子代理", () => assert.equal(area()?.getAttribute("data-coding-area"), childPane));
		await user.click(screen.getByRole("button", { name: "打开 工作台" }));
		await check("直接打开工作台", () => assert.equal(area()?.getAttribute("data-coding-area"), desk));
		await choose("步骤");
		await check("切换步骤", () => assert.equal(area()?.getAttribute("data-coding-area"), steps));
		await check("已读步骤清除角标", () => {
			assert.equal(
				Boolean(screen.getByRole("button", { name: "收起 步骤" }).querySelector("[data-rb-unseen]")),
				false,
			);
		});
		await user.click(await screen.findByRole("button", { name: "打开 工作台" }, limit("等待打开 工作台")));
		await check("直接切回工作台", () => assert.equal(area()?.getAttribute("data-coding-area"), desk));
		await choose("其他面板");
		await check("打开其他面板", () => assert.equal(area()?.getAttribute("data-added"), other.part));
		await choose("笔记");
		await check("打开会话对象", () => assert.equal(area()?.getAttribute("data-added"), thing));
		await choose("新建…");
		await check("调用新建入口", () => assert.equal(area()?.getAttribute("data-made"), "true"));
	} finally {
		await page.close(ctx);
	}
});

it("只有会话对象时，展开按钮打开菜单，隐藏未授权的新建入口", async () => {
	const page = await setup();
	try {
		page.render(<Example objectsOnly />);
		const { screen, user } = page;
		const toggle = await screen.findByRole("button", { name: "展开工具区" }, limit("等待展开工具区"));
		await user.click(screen.getByRole("button", { name: "收起工具栏" }));
		await check("收起浮轨后保留原生入口", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-replaces-add]").length, 0);
		});
		await user.click(toggle);
		const note = await screen.findByRole("menuitem", { name: "笔记" }, limit("等待笔记"));
		await check("仅有对象时先展开浮轨再打开菜单", () => {
			assert.equal(document.querySelectorAll("[data-rb-dock][data-compact]").length, 0);
			assert.equal(document.querySelector("[data-rb-dock-more]")?.getAttribute("aria-expanded"), "true");
		});
		await check("隐藏无权限的新建入口", () => assert.equal(Boolean(screen.queryByText("新建…")), false));
		await user.click(note);
		await check("仅有会话对象时打开笔记", () =>
			assert.equal(toggle.closest("[data-coding-area]")?.getAttribute("data-added"), thing),
		);
	} finally {
		await page.close(ctx);
	}
});

it("满载时从更多视图打开档案，切回步骤仍保留五个常用入口及原标签", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		page.render(<Example full />);
		const { screen, user } = page;
		const more = await screen.findByRole("button", { name: "更多视图" }, limit("等待更多视图"));
		const count = () => document.querySelectorAll("[data-rb-dock] button").length;
		const area = () => more.closest("[data-coding-area]")?.getAttribute("data-coding-area");
		await check("五个常用入口加三个操作", () => {
			assert.equal(count(), 8);
			const icons = [...document.querySelectorAll("[data-rb-dock] button > svg")];
			assert.deepEqual(
				icons.map((icon) => icon.getAttribute("data-rb-rail-icon")),
				["folder", "terminal", "branch", "board", "steps", "more", "panel", "collapse"],
			);
			assert.equal(
				icons.every((icon) =>
					icon.matches('svg[aria-hidden=true][focusable=false][stroke="currentColor"][fill=none]'),
				),
				true,
			);
			assert.equal(
				document.querySelectorAll(
					'[data-rb-dock-toggle] + [aria-hidden=true] + button > [data-rb-rail-icon="collapse"]',
				).length,
				1,
			);
			assert.equal(Boolean(screen.queryByRole("button", { name: "打开 总管档案" })), false);
			assert.equal(Boolean(screen.queryByRole("button", { name: "收起 步骤" })), true);
			assert.equal(Boolean(more.querySelector("[data-rb-unseen]")), false);
		});
		await user.click(more);
		const archive = await screen.findByRole("menuitem", { name: "总管档案" }, limit("等待总管档案"));
		assert.equal(archive.querySelectorAll("svg").length, 1);
		assert.equal(archive.querySelectorAll("[data-rb-rail-icon]").length, 0);
		await user.click(archive);
		await check("打开档案后步骤的未读提示移到更多", () => {
			assert.equal(area(), profile);
			assert.equal(count(), 8);
			assert.equal(document.querySelectorAll('[data-rb-dock] [data-rb-rail-icon="person"]').length, 1);
			assert.equal(Boolean(screen.queryByRole("button", { name: "收起 总管档案" })), true);
			assert.equal(Boolean(screen.queryByRole("button", { name: "打开 步骤" })), false);
			assert.equal(Boolean(more.querySelector("[data-rb-unseen]")), true);
			assert.equal(more.getAttribute("aria-expanded"), "false");
		});
		await user.click(more);
		const item = await screen.findByRole("menuitem", { name: "步骤" }, limit("等待步骤"));
		assert.equal(Boolean(item.querySelector("[data-rb-unseen]")), true);
		await user.click(item);
		await check("切回原步骤标签，保留档案入口并清除未读提示", () => {
			assert.equal(area(), steps);
			assert.equal(count(), 8);
			assert.equal(Boolean(screen.queryByRole("button", { name: "打开 总管档案" })), true);
			assert.equal(Boolean(more.querySelector("[data-rb-unseen]")), false);
			assert.equal(document.querySelectorAll("[data-rb-dock-toggle]").length, 1);
		});
		await user.click(screen.getByRole("button", { name: "打开 总管档案" }));
		await check("直接切回已打开档案", () => assert.equal(area(), profile));
	} finally {
		await page.close(ctx);
	}
});
