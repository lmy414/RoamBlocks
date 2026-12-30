import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx, type EpochMs } from "@earendil-works/pi-roam/v1";
import { messages, Project } from "@earendil-works/pi-roam/v1/coding";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { DESKTOP, ids, PHONE } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useComponent, useMessages } from "@earendil-works/pi-roam/v1/web";
import { Composer } from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { useState } from "react";
import { toneClass } from "../shared/index.ts";
import web, { isEmptyConversation, StartHold } from "./web.tsx";

const workspace = ids.workspace("pi");
const projectId = ids.workspace("11111111-1111-7111-8111-111111111111");
const first = ids.session("22222222-2222-7222-8222-222222222222");
const second = ids.session("33333333-3333-7333-8333-333333333333");
const makes = [SessionWorkspace.name];

function setup(registerFacet: boolean) {
	return pageStandIns(
		{
			tree: {
				workspace,
				kind: ids.kind("pi.things.pi"),
				name: "Pi",
				makes,
				children: [
					{ workspace: first, kind: SessionWorkspace.name, name: "全局会话" },
					{
						workspace: projectId,
						kind: Project.name,
						name: "项目",
						makes,
						children: [{ workspace: second, kind: SessionWorkspace.name, name: "项目会话" }],
					},
				],
			},
			builtIns: ["things", "transcript", "mentions", "preferences"],
			facets: registerFacet ? [{ name: "dev.roamblocks.start", facet: web }] : [],
		},
		ctx,
	);
}

function StartScreen({ project, onSend }: { project: boolean; onSend: () => void }) {
	const Field = useComponent(Composer);
	const [place, setPlace] = useState("全局");
	if (!Field) return null;
	return (
		<div data-coding-start={project ? undefined : ""} data-coding-project={project ? projectId : undefined}>
			<div>
				<div data-attach-drop="">
					<div>
						<div>
							<div data-coding-start-composer={workspace}>
								<div>
									<h2>原生问题</h2>
									<span data-coding-start-places="">
										<button
											type="button"
											data-coding-where={place === "全局" ? workspace : projectId}
											onClick={() => setPlace((current) => (current === "全局" ? "项目" : "全局"))}
										>
											{place}
										</button>
									</span>
								</div>
								<Field
									draft={project ? "start/project" : "start/test"}
									where={{ workspace }}
									send={async () => onSend()}
								/>
							</div>
						</div>
					</div>
				</div>
			</div>
		</div>
	);
}

it("新会话和项目页保留原生位置操作，写消息聚焦原生编辑器，停用后保留草稿", async () => {
	// 保留输入框，单独卸载 StartHold，检查停用时的草稿和焦点。
	const page = await setup(false);
	try {
		const { screen, user } = page;
		for (const project of [false, true]) {
			let sent = 0;
			const view = (
				<StartScreen
					key={String(project)}
					project={project}
					onSend={() => {
						sent++;
					}}
				/>
			);
			const show = (enabled: boolean) =>
				page.render(
					<>
						{enabled && <StartHold />}
						{view}
					</>,
				);
			show(true);
			const action = await screen.findByRole("button", { name: "写消息" });
			assert.equal(document.querySelectorAll("[data-rb-start-enabled]").length, 1);
			assert.equal(document.querySelectorAll("[data-rb-start]").length, 1);
			assert.equal(action.closest("[data-rb-start]")?.getAttribute("data-rb-start"), project ? "project" : "start");
			await user.click(action);
			const field = screen.getByRole("textbox");
			assert.equal(document.activeElement === field, true);
			await user.keyboard("draft");
			const draft = field.textContent;
			assert.equal(draft?.endsWith("draft"), true);
			await user.click(screen.getByRole("button", { name: "选项目" }));
			await screen.findByRole("button", { name: "项目" });
			await screen.findByRole("link", { name: "项目会话" });
			assert.equal(Boolean(screen.queryByRole("link", { name: "全局会话" })), false);
			await user.click(screen.getByRole("button", { name: "项目" }));
			await screen.findByRole("button", { name: "全局" });
			await screen.findByRole("link", { name: "全局会话" });
			assert.equal(field.textContent, draft);
			screen.getByRole("button", { name: "写消息" }).focus();
			await user.keyboard("{Enter}");
			await waitFor(() => assert.equal(document.activeElement === field, true));
			assert.equal(field.textContent, draft);
			assert.equal(sent, 0);
			show(false);
			await waitFor(() => {
				assert.equal(Boolean(document.querySelector("[data-rb-start-enabled], [data-rb-start]")), false);
				assert.equal(screen.getByRole("textbox").textContent, draft);
				assert.equal(document.activeElement === field, true);
				assert.equal(screen.getByText("原生问题").textContent, "原生问题");
				assert.equal(Boolean(document.querySelector("[data-composer-send]")), true);
			});
		}
	} finally {
		await page.close(ctx);
	}
});

function ProjectMenu({ where }: { where: boolean }) {
	const { t } = useMessages(messages);
	return (
		<div data-command-menu="">
			<section data-command-group="" aria-labelledby="place-heading">
				<div id="place-heading">{t(where ? "whereTitle" : "project")}</div>
				<button type="button" className="original" data-command-row="项目">
					项目<span data-command-hint="">全局</span>
				</button>
				<button type="button" data-command-row="目录">
					目录
				</button>
			</section>
		</div>
	);
}

it("只给位置菜单的标题和地点行加配方，换页及停用时还原", async () => {
	const page = await setup(false);
	try {
		const show = (enabled: boolean, where: boolean) =>
			page.render(
				<>
					{enabled && <StartHold />}
					<StartScreen project={false} onSend={() => {}} />
					<ProjectMenu where={where} />
				</>,
			);
		const hasRecipe = (selector: string, name: string) => {
			const node = document.querySelector(selector);
			return toneClass(name)
				.split(/\s+/)
				.every((token) => node?.classList.contains(token));
		};
		const row = '[data-command-row="项目"]';
		show(true, true);
		await waitFor(() => assert.equal(hasRecipe(row, "list-cell"), true));
		assert.equal(hasRecipe("#place-heading", "empty-state-title"), true);
		assert.equal(hasRecipe('[data-command-row="目录"]', "list-cell"), false);
		await page.screen.findByRole("button", { name: "选项目" });
		assert.equal(hasRecipe("[data-rb-start] button:first-child svg:last-child", "select-chevron"), true);
		show(true, false);
		await waitFor(() => assert.equal(document.querySelector(row)?.className, "original"));
		assert.equal(hasRecipe("#place-heading", "empty-state-title"), false);
		show(true, true);
		await waitFor(() => assert.equal(hasRecipe(row, "list-cell"), true));
		const heading = document.getElementById("place-heading")!;
		const group = heading.parentElement!;
		const text = heading.firstChild!;
		const title = text.nodeValue;
		assert.equal(text.nodeType, Node.TEXT_NODE);
		text.nodeValue = "其他命令";
		await waitFor(() => {
			assert.equal(document.querySelector(row)?.className, "original");
			assert.equal(hasRecipe("#place-heading", "empty-state-title"), false);
		});
		text.nodeValue = title;
		await waitFor(() => assert.equal(hasRecipe(row, "list-cell"), true));
		group.setAttribute("aria-labelledby", "other-heading");
		await waitFor(() => {
			assert.equal(document.querySelector(row)?.className, "original");
			assert.equal(hasRecipe("#place-heading", "empty-state-title"), false);
		});
		heading.id = "other-heading";
		await waitFor(() => {
			assert.equal(hasRecipe(row, "list-cell"), true);
			assert.equal(hasRecipe("#other-heading", "empty-state-title"), true);
		});
		heading.id = "place-heading";
		group.setAttribute("aria-labelledby", "place-heading");
		show(false, true);
		await waitFor(() => assert.equal(document.querySelector(row)?.className, "original"));
		assert.equal(hasRecipe("#place-heading", "empty-state-title"), false);
	} finally {
		await page.close(ctx);
	}
});

it("最近会话响应权限和视口变化，键盘打开当前地点的会话", async () => {
	const page = await setup(true);
	try {
		const { behavior, screen, user } = page;
		page.render(<StartScreen project={false} onSend={() => {}} />);
		await screen.findByRole("link", { name: "全局会话" });
		behavior.setTicks(first, "none");
		await waitFor(() => assert.equal(Boolean(screen.queryByRole("navigation", { name: "最近会话" })), false));
		behavior.setMakes(workspace, []);
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-start]")), false));
		behavior.setMakes(workspace, makes);
		await screen.findByRole("button", { name: "写消息" });
		behavior.setViewport(PHONE);
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-start-enabled]")), false));
		behavior.setViewport(DESKTOP, "dark");
		behavior.addChild(workspace, {
			workspace: ids.session("44444444-4444-7444-8444-444444444444"),
			kind: SessionWorkspace.name,
			name: "新会话记录",
			facts: { touchedAt: 42 as EpochMs },
		});
		const link = await screen.findByRole("link", { name: "新会话记录" });
		const href = link.getAttribute("href");
		assert.equal(Boolean(href), true);
		link.focus();
		await user.keyboard("{Enter}");
		await waitFor(() => assert.equal(page.history.url, href));
	} finally {
		await page.close(ctx);
	}
});

function Conversation({ state = "start", name = "main" }: { state?: string; name?: string }) {
	return (
		<div data-attach-drop="">
			<div data-subagents-pane={state === "subagent" ? "" : undefined}>
				<section data-transcript={name} data-transcript-loading={state === "loading" ? "" : undefined}>
					<div data-transcript-scroller="">
						<div data-selectable="">
							<div data-row-key="edge">
								<span data-transcript-edge={state === "more" ? "more" : "start"}>起点</span>
							</div>
							{state === "message" && <div data-row-key="message">已有消息</div>}
						</div>
					</div>
				</section>
				<div>
					<div data-main-foot="">
						<div data-composer="" data-keyboard-up={state === "keyboard" ? "" : undefined}>
							{state === "welcome" && <span data-lead-welcome="">总管欢迎词</span>}
							{state === "notice" && <div data-notice="">警告</div>}
							<textarea
								data-message=""
								aria-label={name}
								disabled={state === "disabled"}
								readOnly={state === "readonly"}
								data-readonly={state === "locked" ? "" : undefined}
							/>
						</div>
					</div>
				</div>
			</div>
		</div>
	);
}

it("只有可写且已到起点的空对话显示入口，切换状态和卸载时恢复", async () => {
	const page = await setup(true);
	try {
		const { screen, user } = page;
		const show = (state: string) =>
			page.render(
				<>
					<Conversation state={state} />
					<Conversation state="message" name="other" />
				</>,
			);
		show("start");
		const action = await screen.findByRole("button", { name: "写消息" });
		assert.equal(document.querySelectorAll("[data-rb-start-enabled]").length, 1);
		assert.equal(document.querySelectorAll("[data-rb-start]").length, 1);
		action.focus();
		await user.keyboard("{Enter}");
		await waitFor(() => assert.equal(document.activeElement === screen.getByRole("textbox", { name: "main" }), true));
		for (const state of [
			"message",
			"more",
			"notice",
			"welcome",
			"subagent",
			"keyboard",
			"readonly",
			"disabled",
			"locked",
			"loading",
		]) {
			show(state);
			await waitFor(() => {
				assert.equal(isEmptyConversation(document.querySelector<HTMLElement>("[data-attach-drop] > div")!), false);
				assert.equal(Boolean(document.querySelector("[data-rb-start]")), false);
			});
		}
		show("start");
		await screen.findByRole("button", { name: "写消息" });
		assert.equal(screen.getByText("已有消息").textContent, "已有消息");
	} finally {
		await page.close(ctx);
	}
	await waitFor(() =>
		assert.equal(Boolean(document.querySelector("[data-rb-start], [data-rb-start-enabled]")), false),
	);
});
