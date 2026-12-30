import assert from "node:assert/strict";
import { it } from "node:test";
import { allow, BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { AgentConversation } from "@earendil-works/pi-roam/v1/sessions";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns, type StandIn, standInValue } from "@earendil-works/pi-roam/v1/testing/page";
import { useComponent } from "@earendil-works/pi-roam/v1/web";
import { SessionSideProvider, Transcript } from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import recipes from "../shared/recipes.module.css";
import { ActivityHold } from "./web.tsx";

const session = ids.session("11111111-1111-7111-8111-111111111111");
function feed(granted: boolean, malformed = false, grouped = false): StandIn {
	return {
		session,
		serve(host) {
			host.serve(
				AgentConversation,
				({ conversation }, _, _grant, self) => ({
					view: () => {
						const id = "same-call";
						const content = [
							{ type: "thinking", thinking: "private" },
							{ type: "toolCall", id, name: "example", arguments: { query: conversation } },
						];
						const messages = [
							{ role: "assistant", content },
							{
								role: "toolResult",
								toolCallId: id,
								toolName: "example",
								isError: conversation === "2",
								content: [{ type: "text", text: `result-${conversation}` }],
							},
							{ role: "assistant", content: [{ type: "text", text: "end" }] },
						];
						if (grouped) {
							content.push({
								type: "toolCall",
								id: "second",
								name: "example",
								arguments: { query: conversation },
							});
							messages.splice(2, 0, {
								role: "toolResult",
								toolCallId: "second",
								toolName: "example",
								isError: true,
								content: [{ type: "text", text: "second result" }],
							});
						}
						if (malformed) messages[0]!.content = JSON.parse("[null]");
						const entries = messages.map((message, index) => ({
							id: index + 1,
							kind: message.role === "assistant" ? "pi.assistant" : "pi.tool-result",
							data: {},
							model: [{ ...message, timestamp: index + 1 }],
						}));
						return standInValue(
							JSON.parse(JSON.stringify({ conversation: { id: Number(conversation) }, entries, docs: {} })),
						).watch(self);
					},
					returned: () => {
						throw Error();
					},
					entries: async () => ({ items: [], more: false }),
					image: async () => new Uint8Array(),
					submit: async () => null,
					withdraw: () => {
						throw Error();
					},
					take: async () => false,
					abort: async () => null,
					compact: async () => null,
					cancelCompaction: async () => null,
				}),
				{ admit: (_p, _who, self) => self.derive([], () => allow({ granted: granted ? ["read" as const] : [] })) },
			);
		},
	};
}
function Probe({ open, enabled }: { open: () => void; enabled: boolean }) {
	const Chat = useComponent(Transcript);
	if (!Chat) return null;
	return (
		<div data-coding-session={session}>
			{enabled && <ActivityHold />}
			<SessionSideProvider value={{ area: "files", open }}>
				<Chat session={session} conversation={ids.conversation("1")} />
				<Chat session={session} conversation={ids.conversation("2")} />
			</SessionSideProvider>
		</div>
	);
}
const toggle = "[data-rb-activity]";
const panel = '[aria-label="工具步骤"]';
const native = "button[data-transcript-activity]";

it("主子会话独立展开，按键收起回到各自入口，保留侧栏操作", { timeout: 30000 }, async () => {
	const page = await pageStandIns(
		{ serve: [feed(true)], builtIns: ["things", "transcript", "mentions", "preferences", "sessions"] },
		ctx,
	);
	let opened = 0;
	const open = () => {
		opened++;
	};
	try {
		page.render(<Probe enabled open={open} />);
		await waitFor(() => assert.equal(document.querySelectorAll(toggle).length, 2));
		const [main, child] = document.querySelectorAll<HTMLButtonElement>(toggle);
		const source = document.querySelector<HTMLButtonElement>(native)!;
		assert.equal(source.getAttribute("aria-description"), "打开原生详情");
		assert.equal(main?.getAttribute("aria-describedby"), source.id);
		assert.equal(page.screen.getAllByRole("button", { name: "展开工具步骤" }).length, 2);
		assert.equal(page.screen.getAllByRole("button", { name: /详情/ }).length, 2);
		const detail = source.querySelector<HTMLElement>("[data-rb-native-detail]")!;
		assert.equal(detail.textContent, "详情");
		// 模拟摘要正文和右端的指针命中。页面替身没有布局引擎。
		main!.getBoundingClientRect = () => new window.DOMRect(20, 10, 100, 20);
		source.dispatchEvent(new window.MouseEvent("click", { clientX: 25, detail: 1, bubbles: true }));
		await waitFor(() => assert.equal(document.querySelector(panel)?.textContent?.includes("result-1"), true));
		assert.equal(document.activeElement === main, true);
		assert.equal(main?.getAttribute("aria-label"), "收起工具步骤");
		child!.focus();
		await page.user.keyboard("{Enter}");
		await waitFor(() => {
			const panels = document.querySelectorAll(panel);
			assert.equal(panels.length, 2);
			assert.equal(panels[0]?.textContent?.includes("result-2"), false);
			assert.equal(panels[1]?.textContent?.includes("result-2"), true);
			assert.equal(panels[1]?.textContent?.includes("失败"), true);
			assert.equal(panels[1]?.textContent?.includes("private"), false);
		});
		assert.equal(opened, 0);
		detail.dispatchEvent(new window.MouseEvent("click", { clientX: 25, detail: 1, bubbles: true }));
		await waitFor(() => assert.equal(opened, 1));
		assert.equal(main?.getAttribute("aria-expanded"), "true");
		assert.equal(document.activeElement === source, true);
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(opened, 2));
		child!.focus();
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(child?.getAttribute("aria-expanded"), "false"));
		await waitFor(() => assert.equal(document.activeElement === child, true));
		main!.focus();
		await page.user.keyboard(" ");
		await waitFor(() => assert.equal(document.querySelectorAll(panel).length, 0));
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(Boolean(document.querySelector(panel)), true));
		page.render(<Probe enabled={false} open={open} />);
		await waitFor(() => {
			assert.equal(document.querySelectorAll(toggle).length, 0);
			assert.equal(Boolean(document.querySelector(panel)), false);
			assert.equal(source.hasAttribute("aria-description"), false);
			assert.equal(source.hasAttribute("id"), false);
			assert.equal(source.querySelectorAll("[data-rb-native-detail]").length, 0);
			assert.equal(document.activeElement === source, true);
		});
		source.focus();
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(opened, 3));
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector(toggle)), false);
});

for (const malformed of [false, true])
	it(
		malformed ? "损坏的记录直接回退原生" : "拒绝读取和无效路由时保留原生入口，回收行时移除详情",
		{ timeout: 30000 },
		async () => {
			const page = await pageStandIns(
				{
					serve: [feed(malformed, malformed)],
					builtIns: ["things", "transcript", "mentions", "preferences", "sessions"],
				},
				ctx,
			);
			let opened = 0;
			try {
				page.render(
					<div data-transcript-session={session}>
						<ActivityHold />
						<div data-transcript="1">
							<div data-row-key="s:same-call">
								<div>
									<button
										type="button"
										data-transcript-step-row="example"
										data-value="same-call"
										onClick={() => {
											opened++;
										}}
									>
										原生步骤
									</button>
								</div>
							</div>
						</div>
						<div data-transcript="">
							<div data-row-key="act:edge" data-scroll-anchor="run:same-call">
								<button type="button" data-transcript-activity="">
									无效路由
								</button>
							</div>
						</div>
					</div>,
				);
				await waitFor(() => assert.equal(document.querySelectorAll(toggle).length, 1));
				document.querySelector<HTMLButtonElement>(toggle)!.focus();
				await page.user.keyboard("{Enter}");
				await waitFor(() => {
					assert.equal(document.querySelectorAll(toggle).length, 0);
					assert.equal(Boolean(document.querySelector(panel)), false);
					assert.equal(document.activeElement === page.screen.getByText("原生步骤"), true);
					assert.equal(document.querySelectorAll("[data-rb-native-detail]").length, 0);
				});
				await page.user.click(page.screen.getByText("原生步骤"));
				assert.equal(opened, 1);
				document.querySelector<HTMLElement>("[data-transcript='1']")!.dataset.transcript = "2";
				await waitFor(() => assert.equal(document.querySelector(toggle)?.getAttribute("aria-expanded"), "false"));
				assert.equal(Boolean(document.querySelector(panel)), false);
				const recycled = document.querySelector<HTMLButtonElement>("button[data-transcript-step-row]")!;
				document.querySelector("[data-transcript='2']")?.remove();
				await waitFor(() => {
					assert.equal(Boolean(document.querySelector(toggle)), false);
					assert.equal(recycled.hasAttribute("id"), false);
					assert.equal(recycled.hasAttribute("aria-description"), false);
					assert.equal(recycled.querySelectorAll("[data-rb-native-detail]").length, 0);
				});
			} finally {
				await page.close(ctx);
			}
		},
	);

it("分组定位异常，隐藏或窄栏恢复原生按钮", { timeout: 30000 }, async () => {
	const page = await pageStandIns(
		{ serve: [feed(true, false, true)], builtIns: ["things", "transcript", "mentions", "preferences", "sessions"] },
		ctx,
	);
	try {
		page.render(
			<div data-coding-session={session}>
				<ActivityHold />
				<div data-transcript="2">
					<div data-transcript-scroller="">
						<div data-row-key="act:edge" data-scroll-anchor="run:second">
							<button
								type="button"
								data-transcript-activity=""
								title="原始提示"
								id="source"
								aria-label="原始摘要"
								aria-description="原始说明"
							>
								两步
							</button>
						</div>
						<div data-row-key="act:other" data-scroll-anchor="run:t:1">
							<button type="button" data-transcript-activity="">
								思考
							</button>
						</div>
					</div>
				</div>
			</div>,
		);
		await waitFor(() => assert.equal(document.querySelectorAll(toggle).length, 1));
		document.querySelector<HTMLButtonElement>(toggle)!.focus();
		await page.user.keyboard("{Enter}");
		const locate = "[data-rb-locate]";
		await waitFor(() => assert.equal(document.querySelector(locate)?.textContent, "定位异常（2）"));
		const items = document.querySelectorAll<HTMLDetailsElement>("details[data-failed]");
		assert.equal(items.length, 2);
		const heading = items[0]!.querySelector("summary")!;
		assert.equal(heading.dataset.state, "open");
		assert.equal(
			heading.querySelector("span[aria-hidden]")?.classList.contains(recipes["tone-accordion-chevron"]),
			true,
		);
		await page.user.click(heading);
		await waitFor(() => assert.equal(heading.dataset.state, "closed"));
		await page.user.click(document.querySelector<HTMLButtonElement>(locate)!);
		assert.equal(document.activeElement === items[0]?.querySelector("summary"), true);
		assert.equal(items[0]?.open, true);
		await waitFor(() => assert.equal(heading.dataset.state, "open"));
		await page.user.click(document.querySelector<HTMLButtonElement>(locate)!);
		assert.equal(document.activeElement === items[1]?.querySelector("summary"), true);
		const pane = document.querySelector<HTMLElement>("[data-transcript-scroller]")!;
		const nativeButton = page.screen.getByText("两步");
		function restored() {
			assert.equal(document.querySelectorAll(toggle).length, 0);
			assert.equal(nativeButton.getAttribute("title"), "原始提示");
			assert.equal(nativeButton.getAttribute("aria-label"), "原始摘要");
			assert.equal(nativeButton.getAttribute("aria-description"), "原始说明");
			assert.equal(nativeButton.id, "source");
			assert.equal(nativeButton.querySelectorAll("[data-rb-native-detail]").length, 0);
		}
		function mounted() {
			assert.equal(document.querySelectorAll(toggle).length, 1);
			assert.equal(nativeButton.getAttribute("aria-label"), "原始摘要，详情");
			assert.equal(nativeButton.getAttribute("aria-description"), "打开原生详情");
			assert.equal(nativeButton.id, "source");
			assert.equal(nativeButton.querySelectorAll("[data-rb-native-detail]").length, 1);
			assert.equal(document.querySelector(toggle)?.getAttribute("aria-describedby"), nativeButton.id);
		}
		pane.hidden = true;
		await waitFor(restored);
		Object.defineProperty(pane, "clientWidth", { configurable: true, value: 320 });
		pane.hidden = false;
		await waitFor(restored);
		Object.defineProperty(pane, "clientWidth", { configurable: true, value: 720 });
		pane.setAttribute("data-active", "");
		await waitFor(mounted);

		// 原生按钮复用时，旧挂载和新挂载会在同一轮观察器回调中交接。
		const previous = document.querySelector(toggle)!;
		pane.closest<HTMLElement>("[data-transcript]")!.dataset.transcript = "3";
		await waitFor(() => {
			assert.equal(previous.isConnected, false);
			mounted();
		});
		pane.hidden = true;
		await waitFor(restored);
		pane.hidden = false;
		await waitFor(mounted);
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector(toggle)), false);
});

it("摘要命中检测异常时原生按钮仍响应，撤销插件标记", { timeout: 30000 }, async () => {
	const page = await pageStandIns(
		{ serve: [feed(true)], builtIns: ["things", "transcript", "mentions", "preferences", "sessions"] },
		ctx,
	);
	let opened = 0;
	try {
		page.render(
			<div data-coding-session={session}>
				<ActivityHold />
				<div data-transcript="1">
					<div data-row-key="s:same-call">
						<button
							type="button"
							data-transcript-step-row="example"
							data-value="same-call"
							onClick={() => opened++}
						>
							单步
						</button>
					</div>
				</div>
			</div>,
		);
		await waitFor(() => assert.equal(document.querySelectorAll(toggle).length, 1));
		const summary = document.querySelector<HTMLButtonElement>(toggle)!;
		const button = document.querySelector<HTMLButtonElement>("button[data-transcript-step-row]")!;
		summary.getBoundingClientRect = () => {
			throw new Error("测量异常");
		};
		button.dispatchEvent(new window.MouseEvent("click", { clientX: 5, detail: 1, bubbles: true }));
		await waitFor(() => {
			assert.equal(document.querySelectorAll(toggle).length, 0);
			assert.equal(opened, 1);
			assert.equal(button.hasAttribute("aria-description"), false);
			assert.equal(button.textContent, "单步");
		});
		button.focus();
		await page.user.keyboard("{Enter}");
		assert.equal(opened, 2);
	} finally {
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector(toggle)), false);
});
