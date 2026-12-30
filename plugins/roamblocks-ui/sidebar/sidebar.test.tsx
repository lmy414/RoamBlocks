import assert from "node:assert/strict";
import { it } from "node:test";
import {
	BACKGROUND_CONTEXT as ctx,
	type EpochMs,
	type SelectionRow,
	type WorkspaceId,
} from "@earendil-works/pi-roam/v1";
import { CodingApp, Project } from "@earendil-works/pi-roam/v1/coding";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids, targetPath } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { componentOf, Menu, plugin, useComponent, useLinks, useRegistry } from "@earendil-works/pi-roam/v1/web";
import { CodingRailSections, type RailModel, type RailRow, RailRowView } from "@earendil-works/pi-roam/v1/web/coding";
import { waitFor } from "@testing-library/dom";
import { useState } from "react";
import { navigation, Recent } from "./plugin.ts";
import web from "./web.tsx";

const root = ids.workspace("pi");
const project = ids.workspace("11111111-1111-7111-8111-333333333333");
const selected = ids.session("11111111-1111-7111-8111-111111111111");
const other = ids.session("22222222-2222-7222-8222-222222222222");
const name = "星河天文观测记录整理助手与每日天气数据校对";
const bot: SelectionRow<WorkspaceId> = {
	row: selected,
	kind: SessionWorkspace.name,
	name,
	parent: root,
	touchedAt: 1 as EpochMs,
	attention: "working",
	summary: null,
	marks: {},
	g: "",
	m1: false,
	n1: 0,
	s1: "",
	m2: false,
	n2: 0,
	s2: "",
	t: name,
};
const BotsList = plugin("dev.roamblocks.shell").component<{
	model: RailModel;
	bots: readonly SelectionRow<WorkspaceId>[];
	state: "ready";
}>("bots-list");

const marker = "[data-rb-view]";

function sessionAddress(workspace: WorkspaceId, parent: WorkspaceId) {
	const path = parent === root ? [root, workspace] : [root, parent, workspace];
	return targetPath(path, { kind: "workspace", workspace }, { kind: "app", app: CodingApp });
}

function SessionLink({ model, row }: { model: RailModel; row: RailRow }) {
	const links = useLinks();
	const look = model.look(row);
	const Mark = look.mark;
	return (
		<a
			aria-current={model.state.useSelected(row) ? "page" : undefined}
			title={`${row.name} · 观测项目`}
			data-coding-row={row.workspace}
			href={model.linkOf(row)}
			onClick={(event) => {
				event.preventDefault();
				links.open({ kind: "workspace", workspace: row.workspace }, { kind: "app", app: CodingApp });
			}}
		>
			{row.name}
			{Mark && <Mark row={row} />}
		</a>
	);
}

function Sidebar({ model, empty = false }: { model: RailModel; empty?: boolean }) {
	const [version, setVersion] = useState(0);
	const List = useComponent(BotsList);
	const Scope = useRegistry(CodingRailSections)?.find((entry) => entry.part === navigation.id("scope"))?.component;
	return (
		<>
			<nav data-coding-rail="other">
				<div data-coding-rail-actions="">
					<button type="button" data-command-menu-button="" aria-label="另一个搜索" />
				</div>
			</nav>
			<aside data-coding-sidebar="">
				<div data-coding-title-row="" />
				<div data-coding-rail-scroll="">
					<nav data-coding-rail={root}>
						<div data-coding-rail-actions="" key={version}>
							<div>
								<button
									type="button"
									data-coding-new=""
									onClick={(event) => {
										event.currentTarget.dataset.clicked = "";
									}}
								>
									<span data-coding-new-label="">新建</span>
								</button>
								<Menu.Root>
									<Menu.Trigger
										render={<button type="button" data-coding-new-more="" aria-label="新建更多" />}
									/>
									<Menu.Portal>
										<Menu.Positioner>
											<Menu.Popup data-coding-new-menu="">
												<Menu.Item closeOnClick>新建项目</Menu.Item>
											</Menu.Popup>
										</Menu.Positioner>
									</Menu.Portal>
								</Menu.Root>
							</div>
							<button
								type="button"
								data-command-menu-button=""
								aria-label={version ? "搜索工作台" : "搜索 Pi"}
								onClick={(event) => {
									event.currentTarget.dataset.clicked = "";
								}}
							>
								搜索
							</button>
							<div data-assistant-entry="">
								<button type="button" aria-label="回到总管" />
							</div>
							<button type="button" onClick={() => setVersion(version + 1)}>
								重挂载入口
							</button>
						</div>
						<div data-coding-browse="">
							<section data-coding-section={navigation.id("scope")}>
								{Scope && <Scope model={model} root={root} />}
							</section>
						</div>
					</nav>
				</div>
				<footer />
			</aside>
			<div data-coding-splitter="" />
			{List && (
				<List
					model={model}
					bots={empty ? [] : [bot, { ...bot, row: other, name: "日常", attention: "none" }]}
					state="ready"
				/>
			)}
		</>
	);
}

it("第二栏只标记当前 BOT，打开对应会话的文件，卸载后清理列表和样式标记", { timeout: 30000 }, async () => {
	const page = await pageStandIns(
		{
			tree: {
				workspace: root,
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				children: [selected, other].map((workspace) => ({ workspace, kind: SessionWorkspace.name, name: "会话" })),
			},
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
			facets: [{ name: navigation.name, facet: web }],
			components: [componentOf(RailRowView, SessionLink, { replaces: true })],
			address: sessionAddress(other, root),
		},
		ctx,
	);
	const model = {
		root,
		rootPath: [root],
		linkOf: (row: RailRow) => sessionAddress(row.workspace, root),
		look: () => ({ lead: "none" }),
		state: { useSelected: (row: RailRow) => row.kind === "workspace" && row.workspace === selected },
		source: { useLevel: () => ({ kind: "loading" }), useName: () => ({ kind: "ready", value: "观测项目" }) },
	} as unknown as RailModel;
	try {
		page.render(<Sidebar model={model} />);
		const link = await page.screen.findByRole("link", { name: /星河天文观测记录整理助手/ });
		assert.equal(link.getAttribute("href"), sessionAddress(selected, root));
		assert.equal(link.getAttribute("aria-current"), "page");
		assert.equal(link.getAttribute("title"), `${name} · 观测项目`);
		assert.equal(link.textContent?.includes("工作中"), true);
		assert.equal(page.screen.getByRole("link", { name: "日常" }).hasAttribute("aria-current"), false);
		await waitFor(() => assert.equal(document.querySelectorAll(marker).length, 1));
		const toggle = page.screen.getByRole("button", { name: /BOT/ });
		await page.user.click(toggle);
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-bot]").length, 0));
		await page.user.click(toggle);
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-bot]").length, 2));
		await page.user.click(page.screen.getByRole("button", { name: `打开「${name}」的文件` }));
		await waitFor(() => {
			assert.equal(page.history.url.includes(`/w/${root}/${selected}/`), true);
			assert.match(page.history.url, /pi\.files\.pane/);
		});
		assert.equal(page.errors.length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll("[data-rb-bot]").length, 0);
	assert.equal(document.querySelectorAll(marker).length, 0);
});

it("空 BOT 时按项目和状态筛选，切换项目树后保留选择", { timeout: 30000 }, async () => {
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
							{
								workspace: selected,
								kind: SessionWorkspace.name,
								name: "观测",
								facts: { attention: "working" },
							},
							{ workspace: other, kind: SessionWorkspace.name, name: "日常" },
						],
					},
				],
			},
			workspaceKinds: [Project, SessionWorkspace],
			selections: [root, project].map((workspace) => ({ selection: Recent, workspace, rows: [selected, other] })),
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
			facets: [{ name: navigation.name, facet: web }],
			components: [componentOf(RailRowView, SessionLink, { replaces: true })],
			address: sessionAddress(other, project),
		},
		ctx,
	);
	let expanded: WorkspaceId | undefined;
	const model = {
		root,
		rootPath: [root],
		linkOf: (row: RailRow) => sessionAddress(row.workspace, project),
		look: () => ({ lead: "none" }),
		state: { useSelected: (row: RailRow) => row.workspace === other },
		source: {
			useName: () => ({ kind: "ready", value: "Pi" }),
			useLevel: (workspace: WorkspaceId) =>
				workspace === root ? { kind: "ready", value: {} } : { kind: "loading" },
		},
		level: () => ({
			places: [
				{
					kind: "workspace",
					workspaceKind: Project.name,
					workspace: project,
					name: "观测项目",
					presence: { kind: "present" },
				},
			],
		}),
		toggle: (workspace: WorkspaceId, open: boolean) => {
			if (open) expanded = workspace;
		},
	} as unknown as RailModel;
	const links = () => Array.from(document.querySelectorAll("[data-coding-row]"), (link) => link.getAttribute("href"));
	const choose = (name: string) => page.user.click(page.screen.getByRole("button", { name }));
	const filter = async (name: string) => {
		await choose("筛选会话");
		await page.user.click(await page.screen.findByRole("menuitem", { name }));
	};
	const layout = document.documentElement.dataset.rbLayout;
	try {
		document.documentElement.dataset.rbLayout = "A";
		page.render(<Sidebar model={model} empty />);
		await waitFor(() => {
			assert.equal(document.querySelector(marker)?.getAttribute("data-rb-view"), "sessions");
			assert.equal(links().join(","), [sessionAddress(other, project), sessionAddress(selected, project)].join(","));
			assert.equal(document.querySelectorAll("[data-rb-bot]").length, 0);
			assert.equal(document.querySelectorAll("[data-rb-session]").length, 2);
			assert.equal(document.querySelectorAll('[data-rb-session][data-selected="true"]').length, 1);
			assert.equal(document.querySelectorAll('[data-rb-status="working"]').length, 1);
		});
		await waitFor(() =>
			assert.equal(document.querySelectorAll("[data-rb-search], [data-rb-new], [data-rb-width]").length, 3),
		);
		assert.equal(document.querySelectorAll('[data-coding-rail="other"] [data-rb-search]').length, 0);
		assert.equal(document.querySelector("[data-rb-search]")?.getAttribute("aria-label"), "搜索 Pi");
		assert.equal(document.querySelector("[data-rb-new]")?.getAttribute("aria-label"), "新建");
		for (const kind of ["width", "search", "new"]) {
			const button = document.querySelector(`button[data-rb-${kind}]`);
			assert.ok(button);
			assert.equal(button.querySelectorAll("svg").length, 1);
			const glyph = button.querySelector(`svg[data-rb-rail-icon="${kind}"]`);
			assert.equal(glyph?.getAttribute("aria-hidden"), "true");
			assert.equal(glyph?.getAttribute("focusable"), "false");
			assert.equal(glyph?.getAttribute("viewBox"), "0 0 16 16");
			assert.equal(glyph?.querySelector("g")?.getAttribute("stroke-width"), "1.2");
		}
		for (const key of ["search", "new"]) {
			const trigger = document.querySelector<HTMLButtonElement>(`[data-rb-${key}]`);
			assert.ok(trigger);
			await page.user.click(trigger);
		}
		assert.equal(document.querySelectorAll("[data-clicked]").length, 2);
		const original = document.querySelector<HTMLButtonElement>("[data-coding-new]");
		assert.ok(original);
		original.disabled = true;
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-new]").length, 0));
		assert.equal(document.querySelectorAll('[data-rb-rail-icon="new"]').length, 0);
		original.disabled = false;
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-new]").length, 1));
		const width = () => document.querySelector("[data-rb-width]")?.getAttribute("aria-pressed");
		assert.equal(width(), "true");
		assert.equal(document.querySelectorAll("aside > [data-rb-sidebar-bottom] > [data-rb-controls]").length, 1);
		assert.equal(document.querySelectorAll("[data-coding-rail-scroll] [data-rb-controls]").length, 0);
		assert.equal(document.querySelectorAll("[data-coding-rail-actions] > [data-rb-search]").length, 1);
		assert.equal(document.querySelectorAll("[data-rb-recent] fieldset").length, 0);
		assert.equal(document.querySelectorAll("[data-coding-new-more]").length, 1);
		assert.equal(document.querySelectorAll("[data-coding-rail-actions] > [data-assistant-entry] > button").length, 1);
		const more = page.screen.getByRole("button", { name: "新建更多" });
		more.focus();
		await page.user.keyboard("{ArrowDown}");
		const createProject = await page.screen.findByRole("menuitem", { name: "新建项目" });
		await waitFor(() => assert.equal(document.activeElement === createProject, true));
		await page.user.keyboard("{Escape}");
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-coding-new-menu]").length, 0);
			assert.equal(document.activeElement === more, true);
		});
		await choose("恢复原侧栏宽度");
		await waitFor(() => assert.equal(width(), "false"));
		await choose("侧栏参考宽度 271 px");
		await waitFor(() =>
			assert.equal(document.querySelector("[data-rb-width]")?.getAttribute("aria-pressed"), "true"),
		);
		document.querySelector("aside")?.style.setProperty("--rail-width", "245px");
		await waitFor(() =>
			assert.equal(document.querySelector("[data-rb-width]")?.getAttribute("aria-pressed"), "false"),
		);
		await choose("侧栏参考宽度 271 px");
		document
			.querySelector("[data-coding-splitter]")
			?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight" }));
		await waitFor(() => assert.equal(width(), "false"));
		assert.equal(document.querySelector("aside")?.style.getPropertyValue("--rail-width"), "245px");
		document.documentElement.dataset.rbLayout = "B";
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-rb-sidebar-bottom]").length, 0);
			assert.equal(document.querySelectorAll("[data-coding-rail-actions] > [data-rb-controls]").length, 1);
			assert.equal(document.querySelectorAll("[data-rb-rail-icon]").length, 0);
		});
		await choose("重挂载入口");
		await waitFor(() => {
			assert.equal(
				document.querySelectorAll("aside [data-rb-search], aside [data-rb-new], aside [data-rb-width]").length,
				3,
			);
			assert.equal(document.querySelector("[data-rb-search]")?.getAttribute("aria-label"), "搜索工作台");
		});
		const search = document.querySelector<HTMLButtonElement>("[data-rb-search]");
		assert.ok(search);
		await page.user.click(search);
		assert.equal(document.querySelectorAll("aside [data-command-menu-button][data-clicked]").length, 1);
		await choose("按项目筛选会话");
		await page.screen.findByRole("menuitem", { name: "观测项目" });
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(page.screen.queryByRole("menu") === null, true));
		await choose("按项目筛选会话");
		await page.user.click(await page.screen.findByRole("menuitem", { name: "观测项目" }));
		await waitFor(() => assert.equal(links().length, 2));
		await filter("工作中");
		await waitFor(() => assert.equal(links().join(","), sessionAddress(selected, project)));
		await filter("未读");
		await waitFor(() => {
			assert.equal(links().length, 0);
			assert.equal(page.screen.queryByText("暂无匹配会话") !== null, true);
		});
		const trigger = () => page.screen.getByRole("button", { name: "筛选会话" });
		trigger().focus();
		document.documentElement.dataset.rbLayout = "A";
		await waitFor(() => {
			assert.equal(document.querySelectorAll("aside > [data-rb-sidebar-bottom] [data-rb-filter]").length, 1);
			assert.equal(document.querySelectorAll("[data-rb-rail-icon]").length, 3);
			assert.equal(trigger().getAttribute("title"), "未读");
			assert.equal(document.activeElement === trigger(), true);
			assert.equal(width(), "true");
		});
		// 键盘打开后等待菜单实际聚焦，再逐次发送方向键和回车。
		await page.user.keyboard("{ArrowDown}");
		const first = await page.screen.findByRole("menuitem", { name: "最近" });
		await waitFor(() => assert.equal(document.activeElement === first, true));
		await page.user.keyboard("{ArrowDown}");
		const working = page.screen.getByRole("menuitem", { name: "工作中" });
		await waitFor(() => assert.equal(document.activeElement === working, true));
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(links().join(","), sessionAddress(selected, project)));
		await choose("项目");
		await waitFor(() => {
			assert.equal(document.querySelector(marker)?.getAttribute("data-rb-view"), "projects");
			assert.equal(document.querySelectorAll("[data-rb-recent]").length, 0);
			assert.equal(expanded, project);
		});
		await choose("会话");
		await waitFor(() => {
			assert.equal(page.screen.getByRole("button", { name: "按项目筛选会话" }).textContent, "观测项目");
			assert.equal(links().join(","), sessionAddress(selected, project));
		});
		document.documentElement.dataset.rbLayout = "C";
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-rb-sidebar-bottom]").length, 0);
			assert.equal(trigger().getAttribute("title"), "工作中");
			assert.equal(document.querySelectorAll("[data-rb-rail-icon]").length, 0);
			assert.equal(width(), "false");
		});
		await filter("最近");
		await waitFor(() => assert.equal(links().length, 2));
		await page.user.click(page.screen.getByRole("link", { name: /观测/ }));
		await waitFor(() => {
			assert.equal(page.history.url, sessionAddress(selected, project));
			assert.equal(links()[0], sessionAddress(selected, project));
		});
		page.behavior.setRows(Recent, project, [selected]);
		await waitFor(() => assert.equal(links().length, 1));
		await choose("打开「观测」的文件");
		await waitFor(() => {
			assert.equal(page.history.url.includes(`/w/${root}/${project}/${selected}/`), true);
			assert.match(page.history.url, /pi\.files\.pane/);
		});
		document.documentElement.dataset.rbLayout = "A";
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-sidebar-bottom]").length, 1));
		page.behavior.setViewport({ width: 320, height: 720, phone: true }, "dark");
		await waitFor(() => assert.equal(document.querySelectorAll(marker).length, 0));
		assert.equal(document.querySelectorAll("[data-rb-search], [data-rb-new], [data-rb-width]").length, 0);
		assert.equal(document.querySelectorAll("[data-rb-sidebar-bottom]").length, 0);
		document.documentElement.dataset.rbLayout = "B";
		page.behavior.setViewport({ width: 1280, height: 900, phone: false });
		await waitFor(() => {
			assert.equal(
				document.querySelectorAll("aside [data-rb-search], aside [data-rb-new], aside [data-rb-width]").length,
				3,
			);
			assert.equal(document.querySelector("[data-rb-width]")?.getAttribute("aria-pressed"), "false");
		});
		assert.equal(page.errors.length, 0);
	} finally {
		if (layout === undefined) delete document.documentElement.dataset.rbLayout;
		else document.documentElement.dataset.rbLayout = layout;
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll(marker).length, 0);
	assert.equal(document.querySelectorAll("[data-rb-recent]").length, 0);
	assert.equal(document.querySelectorAll("[data-rb-sidebar-bottom]").length, 0);
	assert.equal(document.querySelectorAll("[data-rb-rail-icon]").length, 0);
	assert.equal(document.querySelectorAll("[data-rb-search], [data-rb-new], [data-rb-width]").length, 0);
});
