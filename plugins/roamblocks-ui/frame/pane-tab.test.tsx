import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useComponent } from "@earendil-works/pi-roam/v1/web";
import { type PaneId, PaneTabBar, type PaneTabModel } from "@earendil-works/pi-roam/v1/web/layout";
import { waitFor } from "@testing-library/dom";
import { useState } from "react";
import web from "./web.tsx";

function setup(expectErrors?: string) {
	return pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "layout", "translations"],
			facets: [{ name: "dev.roamblocks.frame", facet: web }],
			language: "en",
			expectErrors,
		},
		ctx,
	);
}

const chat = "transcript" as PaneId;
const files = "files" as PaneId;
const steps = "steps" as PaneId;

function BrokenIcon(): never {
	throw new Error("标签图标渲染失败");
}

function Band({
	broken = false,
	menuIcon,
	stepTitle = steps,
	insertBefore,
	bandRef,
}: {
	broken?: boolean;
	menuIcon?: PaneTabModel["icon"];
	stepTitle?: string;
	insertBefore?: PaneId | null;
	bandRef?: (node: HTMLElement | null) => void;
}) {
	const Bar = useComponent(PaneTabBar);
	const [shown, show] = useState(chat);
	const [pending, setPending] = useState(true);
	const [events, setEvents] = useState<string[]>([]);
	const record = (event: string) => setEvents((current) => [...current, event]);
	const tabs: PaneTabModel[] = [chat, files, steps].map((pane) => ({
		pane,
		mark: { "data-pane-tab": pane },
		title: pane === steps ? stepTitle : pane,
		active: pane === shown,
		closable: pane !== chat,
		unseen: pane === files && shown !== files,
		pending: pane === files && pending,
		icon: pane === files ? (broken ? BrokenIcon : menuIcon) : undefined,
	}));
	if (!Bar) return null;
	return (
		<>
			<Bar
				band={{ "data-pane-tabs": "", "data-top-band": "", ref: bandRef }}
				tabs={tabs}
				focused
				insertBefore={insertBefore}
				end={
					<button type="button" aria-label="Add view">
						+
					</button>
				}
				actions={{
					show: (pane) => {
						show(pane);
						record(`show:${pane}`);
					},
					drag: (pane, event) => {
						if (event.button === 0) record(`drag:${pane}`);
					},
					keep: (pane) => {
						setPending(false);
						record(`keep:${pane}`);
					},
					close: (panes) => record(`close:${panes.join(",")}`),
				}}
			/>
			<output data-events="">{events.join("|")}</output>
		</>
	);
}

function events() {
	return document.querySelector("[data-events]")?.textContent ?? "";
}

it("真实 PaneTabBar 使用单个替代标签，保留键盘焦点、未读、拖动和关闭动作", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		page.render(<Band />);
		const { screen, user } = page;
		const first = await screen.findByRole("tab", { name: chat });
		const second = await screen.findByRole("tab", { name: /files.*New/ });
		assert.equal(screen.getAllByRole("tab").length, 3);
		assert.equal(document.querySelectorAll('[data-rb-frame-band="tone"][data-pane-tabs]').length, 1);
		assert.equal(document.querySelectorAll('[data-rb-frame-tab="tone"]').length, 3);
		assert.equal(document.querySelectorAll("[data-pane-group-menu]").length, 1);
		assert.equal(screen.getAllByRole("button", { name: "Add view" }).length, 1);
		assert.equal(Boolean(first.closest("[data-active]")), true);
		assert.equal(Boolean(second.closest("[data-pane-pending]")), true);
		assert.equal(second.querySelector(":scope > [data-pane-title]")?.textContent, files);
		assert.equal(document.querySelectorAll('[data-pane-unseen="files"]').length, 1);
		assert.equal(Boolean(document.querySelector('[data-pane-close="transcript"]')), false);
		first.focus();
		await user.keyboard("{ArrowRight}");
		await waitFor(() => assert.equal(document.activeElement === second, true));
		await user.keyboard("{Enter}");
		await waitFor(() => {
			assert.equal(second.getAttribute("aria-selected"), "true");
			assert.equal(events().includes("show:files"), true);
			assert.equal(Boolean(document.querySelector("[data-pane-unseen]")), false);
		});
		await user.dblClick(second);
		await waitFor(() => {
			assert.equal(events().includes("drag:files"), true);
			assert.equal(events().includes("keep:files"), true);
			assert.equal(Boolean(second.closest("[data-pane-pending]")), false);
		});
		await user.pointer({ keys: "[MouseMiddle]", target: first });
		assert.equal(events().includes("close:transcript"), false);
		await user.pointer({ keys: "[MouseMiddle]", target: second });
		await waitFor(() => assert.equal(events().endsWith("close:files"), true));
		await user.click(await screen.findByRole("button", { name: "Close steps" }));
		await waitFor(() => assert.equal(events().endsWith("close:steps"), true));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll("[data-rb-frame-tab]").length, 0);
	assert.equal(document.querySelectorAll("[data-rb-frame-band]").length, 0);
});

it("桌面组菜单沿用分栏 ref、插入位置和原有顺序，选择后在组内滚动", { timeout: 30000 }, async () => {
	const page = await setup();
	let mounted = false;
	const bandRef = (node: HTMLElement | null) => {
		mounted = Boolean(node?.matches('[data-pane-tabs][data-top-band][data-focused][data-rb-frame-band="tone"]'));
	};
	try {
		page.render(<Band bandRef={bandRef} insertBefore={files} />);
		const { screen, user } = page;
		const menu = await screen.findByRole("button", { name: "Tab actions" });
		assert.equal(mounted, true);
		assert.equal(document.querySelectorAll("[data-pane-insert]").length, 1);
		assert.equal(
			document.querySelector("[data-pane-insert]")?.nextElementSibling?.getAttribute("data-pane-tab"),
			files,
		);
		const viewport = document.querySelector<HTMLElement>("[data-rb-frame-scroll]");
		const list = viewport?.firstElementChild;
		const last = document.querySelector<HTMLElement>('[data-pane-tab="steps"]');
		if (!viewport || !list || !last) assert.fail("标签滚动区域或末项缺失");
		// 模拟 150px 视窗，末项露出一半。测试只改当前模拟页的元素度量。
		viewport.getBoundingClientRect = () => new window.DOMRect(0, 0, 150, 23);
		list.getBoundingClientRect = () => new window.DOMRect(-viewport.scrollLeft, 0, 300, 23);
		last.getBoundingClientRect = () => new window.DOMRect(120 - viewport.scrollLeft, 0, 60, 23);
		viewport.dispatchEvent(new Event("scroll"));
		assert.equal(viewport.dataset.cut, "right");
		await user.click(menu);
		await screen.findByRole("menuitem", { name: /files.*New/ });
		assert.equal(document.querySelector("[data-rb-frame-group]")?.getAttribute("data-pane-menu"), chat);
		assert.equal(document.querySelector("[data-pane-pick][aria-current]")?.getAttribute("data-pane-pick"), chat);
		assert.equal(
			Array.from(document.querySelectorAll("[data-pane-pick]"), (node) => node.getAttribute("data-pane-pick")).join(
				",",
			),
			"transcript,files,steps",
		);
		assert.equal(Boolean(document.querySelector('[data-pane-pick="files"] [data-pane-unseen]')), true);
		assert.equal(Boolean(screen.queryByRole("menuitem", { name: "Close" })), false);
		await user.click(await screen.findByRole("menuitem", { name: steps }));
		await waitFor(() => {
			assert.equal(events(), "show:steps");
			assert.equal(viewport.scrollLeft, 30);
			assert.equal(Boolean(document.querySelector("[data-rb-frame-group]")), false);
		});
		viewport.dispatchEvent(new Event("scroll"));
		assert.equal(viewport.dataset.cut, "left right");
		viewport.scrollLeft = 0;
		viewport.dispatchEvent(new Event("scroll"));
		assert.equal(viewport.scrollLeft, 0);
		page.render(<Band bandRef={bandRef} insertBefore={null} stepTitle="步骤详情" />);
		await waitFor(() => assert.equal(viewport.scrollLeft, 30));
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-pane-insert]:last-child")), true));
		await user.click(menu);
		await screen.findByRole("menuitem", { name: "Close others" });
		assert.equal(Boolean(screen.queryByRole("menuitem", { name: "Close to the right" })), false);
		await user.click(await screen.findByRole("menuitem", { name: "Close all" }));
		await waitFor(() => assert.equal(events(), "show:steps|close:files,steps"));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(mounted, false);
});

it("右键保护常驻标签，禁用无目标的右侧关闭，按语言切换菜单并用键盘关闭", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		page.render(<Band />);
		const { screen, user } = page;
		const first = await screen.findByRole("tab", { name: chat });
		await user.pointer({ keys: "[MouseRight]", target: first });
		const close = await screen.findByRole("menuitem", { name: "Close" });
		assert.equal(close.hasAttribute("data-disabled"), true);
		assert.equal(document.querySelector("[data-pane-menu]")?.getAttribute("data-pane-menu"), chat);
		await user.keyboard("{End}{Enter}");
		await waitFor(() => {
			assert.equal(events(), "close:files,steps");
			assert.equal(Boolean(document.querySelector("[data-pane-menu]")), false);
		});
		page.behavior.setLanguage("zh-Hans");
		await screen.findByRole("tablist", { name: "标签页" });
		await screen.findByRole("button", { name: "标签页操作" });
		await screen.findByRole("button", { name: "关闭 steps" });
		await screen.findByRole("tab", { name: /files.*未读/ });
		const last = await screen.findByRole("tab", { name: steps });
		await user.pointer({ keys: "[MouseRight]", target: last });
		const right = await screen.findByRole("menuitem", { name: "关闭右侧标签" });
		assert.equal(right.hasAttribute("data-disabled"), true);
		await user.click(await screen.findByRole("menuitem", { name: "关闭其他标签" }));
		await waitFor(() => assert.equal(events(), "close:files,steps|close:files"));
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
});

it("组菜单图标出错时回退原生菜单，继续使用同一组切换和关闭动作", { timeout: 30000 }, async () => {
	const page = await setup("验证组菜单故障时的标签栏回退");
	function MenuIcon() {
		return (
			<span
				ref={(node) => {
					if (node?.closest("[data-pane-pick]")) throw new Error("组菜单图标异常");
				}}
			/>
		);
	}
	try {
		page.render(<Band menuIcon={MenuIcon} />);
		const { screen, user } = page;
		const menu = await screen.findByRole("button", { name: "Tab actions" });
		await user.click(menu);
		await waitFor(() => {
			assert.equal(document.querySelectorAll('[data-rb-frame-band="fallback"]').length, 1);
			assert.equal(document.querySelectorAll('[data-rb-frame-tab="fallback"]').length, 3);
			assert.equal(Boolean(document.querySelector("[data-rb-frame-group]")), false);
		});
		assert.equal(
			page.errors.some((error) => String(error).includes("组菜单图标异常")),
			true,
		);
		await user.click(await screen.findByRole("button", { name: "Tab actions" }));
		await user.click(await screen.findByRole("menuitem", { name: "Close all" }));
		await waitFor(() => assert.equal(events(), "close:files,steps"));
		await user.click(await screen.findByRole("tab", { name: steps }));
		await waitFor(() => assert.equal(events().endsWith("show:steps"), true));
	} finally {
		await page.close(ctx);
	}
});

it("图标渲染失败时仅该标签退回 Elanor，仍能切换和关闭", { timeout: 30000 }, async () => {
	const page = await setup("验证单个标签的错误边界");
	try {
		page.render(<Band broken />);
		const { screen, user } = page;
		const second = await screen.findByRole("tab", { name: /files.*New/ });
		assert.equal(Boolean(second.closest('[data-rb-frame-tab="fallback"]')), true);
		assert.equal(document.querySelectorAll('[data-rb-frame-tab="tone"]').length, 2);
		assert.equal(
			page.errors.some((error) => String(error).includes("标签图标渲染失败")),
			true,
		);
		await user.click(second);
		await waitFor(() => assert.equal(second.getAttribute("aria-selected"), "true"));
		await user.click(await screen.findByRole("button", { name: "Close files" }));
		await waitFor(() => assert.equal(events().endsWith("close:files"), true));
	} finally {
		await page.close(ctx);
	}
});
