import assert from "node:assert/strict";
import { it } from "node:test";
import { Meter } from "@earendil-works/elanor-react";
import { BACKGROUND_CONTEXT as ctx, defineFacet, plugin, Translations } from "@earendil-works/pi-roam/v1";
import type { ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import {
	Components,
	componentOf,
	createPortal,
	FolderIcon,
	Popover,
	useComponent,
	usePopup,
} from "@earendil-works/pi-roam/v1/web";
import type { SessionTabs } from "@earendil-works/pi-roam/v1/web/coding";
import type { PaneId } from "@earendil-works/pi-roam/v1/web/layout";
import { ModelPicker } from "@earendil-works/pi-roam/v1/web/providers";
import {
	Composer,
	ComposerFooterView,
	type ComposerFooterViewProps,
	type ComposerProps,
	composerPart,
	TranscriptDock,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { type ReactNode, useEffect, useState } from "react";
import { toneClass } from "../shared/index.ts";
import web, { fileAction } from "./web.tsx";

function hasRecipe(node: Element | null | undefined, name: string) {
	return toneClass(name)
		.split(/\s+/)
		.every((token) => node?.classList.contains(token));
}

const session = ids.session("test");
const fixture = plugin("test.control");
const messages = fixture.messages({ en: { title: "Commands" }, "zh-Hans": { title: "命令" } });
const anchors = defineFacet((_host, self) => {
	for (const part of ["dev.roamblocks.dock.rail", "dev.roamblocks.frame.title"]) {
		composerPart(self, { slot: "controls", part, component: () => null });
	}
	composerPart(self, { slot: "below", part: "test.control.empty", component: () => null });
	composerPart(self, {
		slot: "below",
		part: "test.control.greeting",
		component: () => (
			<span data-lead-welcome="" hidden>
				欢迎词
			</span>
		),
	});
});
const extra = defineFacet((_host, self) => {
	composerPart(self, {
		slot: "controls",
		part: "test.control.button",
		component: () => <button type="button">工具</button>,
	});
	composerPart(self, {
		slot: "below",
		part: "test.control.below",
		component: () => <button type="button">扩展</button>,
	});
});
const commands = defineFacet((_host, self) => {
	self.contribute(Translations, messages.translations);
	// 新会话由 Pi 暂存文件，发送前只需有一个已注册的附件处理器。
	composerPart(self, { slot: "attach", part: "test.control.attach", component: () => null });
	composerPart(self, {
		slot: "suggestions",
		part: "test.control.commands",
		trigger: { character: "/", position: "start" },
		completes: {
			kind: "text",
			title: messages.message("title"),
			source: function Commands({ query, report }) {
				useEffect(() => {
					report({ query, items: [{ key: "note", label: "note", insert: "/note ", score: 1 }], done: true });
				}, [query, report]);
				return null;
			},
		},
	});
});

function BuiltIn({ pickers, location, figures }: ComposerFooterViewProps) {
	return (
		<>
			<div data-test-pickers="">{pickers}</div>
			<div>
				{location}
				{figures}
			</div>
		</>
	);
}

// 模拟 Shell 已接管的页脚，保留 BuiltIn 原行、可见性锚点和顶栏中的收展按钮。
function ExistingFooter(props: ComposerFooterViewProps) {
	const [open, setOpen] = useState(false);
	return (
		<>
			<props.BuiltIn {...props} />
			<span className="shell-here" />
			{createPortal(
				<button
					type="button"
					className="shell-strip-toggle-end"
					aria-expanded={open}
					onClick={() => setOpen(!open)}
				>
					右侧栏
				</button>,
				document.body,
			)}
		</>
	);
}

const existingFooter = defineFacet((_host, self) => {
	self.contribute(Components, [componentOf(ComposerFooterView, ExistingFooter, { replaces: true })]);
});

function Example({
	start = false,
	readOnly = false,
	withError = false,
	figures = null,
	conversation = "1",
	send = async () => {},
	stop,
}: {
	start?: boolean;
	readOnly?: boolean;
	withError?: boolean;
	figures?: ReactNode;
	conversation?: string;
	send?: ComposerProps["send"];
	stop?: ComposerProps["stop"];
}) {
	const Field = useComponent(Composer);
	const [choice, setChoice] = useState<ModelChoice>({
		model: "sample" as ModelChoice["model"],
		provider: "sample" as ModelChoice["provider"],
		thinking: "medium",
	});
	if (!Field) return null;
	const pickers = (
		<ModelPicker
			variant="ghost"
			models={[
				{
					name: "本地测试",
					providerName: "本地测试",
					provider: choice.provider,
					models: [
						{
							name: "测试模型",
							model: "sample" as ModelChoice["model"],
							reasoning: true,
							contextWindow: 1000,
							cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
						},
						{
							name: "另一个模型",
							model: "second" as ModelChoice["model"],
							reasoning: true,
							contextWindow: 1000,
							cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
						},
					],
				},
			]}
			value={choice}
			onChange={readOnly ? undefined : setChoice}
		/>
	);
	return (
		<Field
			draft={start ? `start/${conversation}` : `test/${conversation}`}
			where={
				start
					? { workspace: session }
					: { workspace: session, session, conversation: ids.conversation(conversation) }
			}
			send={send}
			stop={stop}
			footer={
				start ? (
					pickers
				) : (
					<ComposerFooterView
						BuiltIn={BuiltIn}
						pickers={pickers}
						location={withError ? <span data-error-line="">位置更新失败</span> : null}
						figures={figures}
					/>
				)
			}
		/>
	);
}

// Pi 的视口控制媒体查询，sizes 提供浮层定位所需的裁剪边界。
const desktop = { width: 1280, height: 900, phone: false };
function setup({ withExtra = false, enabled = true, start = false, phone = false } = {}) {
	const viewport = phone ? { width: 390, height: 844, phone: true } : desktop;
	return pageStandIns(
		{
			viewport,
			sizes: start
				? [
						{ selector: "html", width: viewport.width, height: viewport.height },
						{ selector: '[data-id$="-viewport"], [data-message]', width: 600, height: 58 },
						{ selector: "[data-suggestions]", width: 320, height: 100 },
					]
				: undefined,
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences", "providers"],
			facets: [
				{ name: "test.footer", facet: existingFooter },
				...(enabled ? [{ name: "dev.roamblocks.composer", facet: web }] : []),
				...(start
					? [{ name: "test.control", facet: commands }]
					: [
							{ name: "dev.roamblocks.dock", facet: anchors },
							...(withExtra ? [{ name: "test.control", facet: extra }] : []),
						]),
			],
		},
		ctx,
	);
}

for (const withExtra of [false, true]) {
	it(withExtra ? "有实际工具时保留分行布局" : "空锚点允许单行，英文后插入提及", { timeout: 30000 }, async () => {
		const page = await setup({ withExtra });
		try {
			page.render(
				<TranscriptDock>
					<Example />
				</TranscriptDock>,
			);
			const button = await page.screen.findByText("@");
			assert.equal(Boolean(button.closest("[data-rb-single-row]")), !withExtra);
			const below = document.querySelector("[data-main-foot] > [data-composer] + [data-composer-below]");
			assert.equal(Boolean(below?.querySelector("[data-lead-welcome]")), true);
			assert.equal(Boolean(below?.querySelector("button")), withExtra);
			const field = page.screen.getByRole("textbox");
			await page.user.click(field);
			if (!withExtra) await page.user.keyboard("Hello");
			await page.user.click(button);
			await waitFor(() => {
				assert.equal(field.textContent, withExtra ? "@" : "Hello @");
				assert.equal(document.activeElement === field, true);
				assert.equal(Boolean(document.querySelector("[data-composer-send]")), true);
				assert.equal(Boolean(document.querySelector("[data-composer-footer]")), true);
			});
		} finally {
			await page.close(ctx);
		}
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-single-row]")), false));
	});
}

// 浮层定位取页面与编辑器滚动视口的交集，光标靠文字范围或编辑器边界定位。
function placeEditor(field: HTMLElement) {
	const viewport = field.closest<HTMLElement>('[data-id$="-viewport"]');
	assert.ok(viewport);
	const bounds = () => new window.DOMRect(320, 700, field.clientWidth, field.clientHeight);
	viewport.getBoundingClientRect = bounds;
	field.getBoundingClientRect = bounds;
}

it("新会话在本地草稿中选择原生补全，保留焦点与发送控件", { timeout: 30000 }, async () => {
	const page = await setup({ start: true });
	try {
		let sends = 0;
		page.render(
			<Example
				start
				send={async () => {
					sends++;
				}}
			/>,
		);
		const field = await page.screen.findByRole("textbox");
		placeEditor(field);
		await page.user.click(field);
		await waitFor(() => {
			assert.equal(hasRecipe(document.querySelector("[data-providers-model-trigger]"), "select-trigger"), true);
			assert.equal(hasRecipe(document.querySelector("[data-composer-attach]"), "btn"), true);
			assert.equal(hasRecipe(document.querySelector("[data-rb-attach]"), "btn"), true);
			assert.equal(document.querySelectorAll("[data-composer-attach][hidden][data-rb-attach-source]").length, 1);
		});
		const command = await page.screen.findByText("/");
		await page.user.click(command);
		await waitFor(() => {
			assert.equal(field.textContent, "/");
			assert.equal(document.activeElement === field, true);
			assert.equal(Boolean(document.querySelector("[data-composer-send]")), true);
		});
		const option = await page.screen.findByRole("option", { name: /note/ });
		const popup = option.closest("[data-suggestions]");
		await waitFor(() => {
			assert.equal(Boolean(popup?.closest("[data-anchor-hidden], [hidden], [data-closed]")), false);
			assert.equal(hasRecipe(popup, "menu-content"), true);
			assert.equal(hasRecipe(option, "menu-item"), true);
			assert.equal(document.activeElement === field, true);
			const controls = field.getAttribute("aria-controls");
			assert.ok(controls);
			assert.equal(option.closest("[role=listbox]")?.id, controls);
		});
		await page.user.click(option);
		await waitFor(() => {
			assert.equal(field.textContent?.trim(), "/note");
			assert.equal(field.hasAttribute("aria-controls"), false);
			assert.equal(hasRecipe(popup, "menu-content"), false);
			assert.equal(hasRecipe(option, "menu-item"), false);
			assert.equal(document.activeElement === field, true);
		});
		await page.user.keyboard("draft");
		command.click();
		await page.user.click(await page.screen.findByText("@"));
		await waitFor(() => {
			assert.equal(field.textContent, "/note draft @");
			assert.equal(document.activeElement === field, true);
		});
		assert.equal(sends, 0);
	} finally {
		await page.close(ctx);
	}
});

it("附件只打开当前编辑器的文件选择，保留草稿和原入口状态", { timeout: 30000 }, async (t) => {
	const page = await setup({ start: true });
	let original: HTMLButtonElement | undefined;
	try {
		let sends = 0;
		const send = async () => {
			sends++;
		};
		page.render(
			<>
				<Example start send={send} />
				<Example start conversation="2" send={send} />
			</>,
		);
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-attach]").length, 2));
		const [main, child] = document.querySelectorAll<HTMLElement>("[data-composer]");
		original = main.querySelector<HTMLButtonElement>("[data-composer-attach]")!;
		const source = original.previousElementSibling as HTMLInputElement;
		const field = main.querySelector<HTMLElement>("[data-message]")!;
		await page.user.click(field);
		await page.user.keyboard("draft");
		source.accept = ".txt";
		await waitFor(() =>
			assert.equal(main.querySelector<HTMLInputElement>("input[type=file]:has(+ [data-rb-attach])")?.accept, ".txt"),
		);
		const attach = main.querySelector<HTMLButtonElement>("[data-rb-attach]")!;
		const input = attach.previousElementSibling as HTMLInputElement;
		assert.equal(input.multiple, true);
		assert.equal(attach.getAttribute("aria-label"), original.getAttribute("aria-label"));
		assert.equal(
			main.querySelectorAll("[data-composer-attach]:not([hidden]), [data-rb-attach]:not([hidden])").length,
			1,
		);
		const nativePick = t.mock.method(source, "click", () => {});
		const pick = t.mock.method(input, "click", () => {});
		attach.focus();
		await page.user.keyboard("{Enter}");
		assert.equal(pick.mock.callCount(), 1);
		assert.equal(nativePick.mock.callCount(), 0);
		pick.mock.restore();
		await page.user.upload(input, [new window.File(["a"], "a.txt"), new window.File(["b"], "b.txt")]);
		await waitFor(() => {
			assert.equal(main.querySelectorAll('[data-chip-kind="upload"]').length, 2);
			assert.equal(child.querySelectorAll('[data-chip-kind="upload"]').length, 0);
			assert.equal(field.textContent?.includes("draft"), true);
		});
		assert.equal(sends, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(original?.hidden, false);
	assert.equal(original?.hasAttribute("data-rb-attach-source"), false);
});

it("原附件入口停用时归还控制权，恢复后只有一个替代入口", { timeout: 30000 }, async () => {
	const page = await setup({ start: true });
	try {
		page.render(<Example start />);
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-attach]").length, 1));
		const native = document.querySelector<HTMLButtonElement>("[data-composer-attach]")!;
		native.disabled = true;
		await waitFor(() => {
			assert.equal(Boolean(document.querySelector("[data-rb-attach]")), false);
			assert.equal(native.hidden, false);
			assert.equal(native.disabled, true);
		});
		native.hidden = true;
		native.disabled = false;
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-attach]")), false));
		native.hidden = false;
		await waitFor(() => assert.equal(document.querySelectorAll("[data-rb-attach]").length, 1));
	} finally {
		await page.close(ctx);
	}
});

it("命令候选随输入更新，键盘取消后保留草稿和焦点", { timeout: 30000 }, async () => {
	const page = await setup({ start: true });
	try {
		let sends = 0;
		page.render(
			<Example
				start
				send={async () => {
					sends++;
				}}
			/>,
		);
		const field = await page.screen.findByRole("textbox");
		placeEditor(field);
		await page.user.click(field);
		await page.user.keyboard("/");
		const first = await page.screen.findByRole("option", { name: /note/ });
		await waitFor(() => assert.equal(hasRecipe(first, "menu-item"), true));
		await page.user.keyboard("n");
		await waitFor(() =>
			assert.equal(
				Boolean(document.querySelector('[data-suggestions] [role="option"]:not([aria-disabled="true"])')),
				true,
			),
		);
		await page.user.keyboard("{ArrowDown}");
		const option = await page.screen.findByRole("option", { name: /note/ });
		const popup = option.closest("[data-suggestions]");
		await waitFor(() => {
			assert.equal(hasRecipe(popup, "menu-content"), true);
			assert.equal(hasRecipe(option, "menu-item"), true);
			assert.equal(option?.getAttribute("aria-selected"), "true");
			assert.equal(document.activeElement === field, true);
			const controls = field.getAttribute("aria-controls");
			assert.ok(controls);
			assert.equal(option.closest("[role=listbox]")?.id, controls);
			assert.ok(option.id);
			assert.equal(field.getAttribute("aria-activedescendant"), option.id);
		});
		await page.user.keyboard("{Escape}");
		await waitFor(() => {
			assert.equal(Boolean(document.querySelector('[data-suggestions] [role="option"]')), false);
			assert.equal(field.hasAttribute("aria-controls"), false);
			assert.equal(field.hasAttribute("aria-activedescendant"), false);
			assert.equal(hasRecipe(popup, "menu-content"), false);
			assert.equal(hasRecipe(option, "menu-item"), false);
			assert.equal(hasRecipe(first, "menu-item"), false);
			assert.equal(field.textContent, "/n");
			assert.equal(document.activeElement === field, true);
		});
		assert.equal(sends, 0);
	} finally {
		await page.close(ctx);
	}
});

it("原生停止和发送随正文切换，粘贴只修改当前草稿", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		let sends = 0;
		let stops = 0;
		page.render(
			<Example
				stop={async () => {
					stops++;
				}}
				send={async () => {
					sends++;
				}}
			/>,
		);
		const field = await page.screen.findByRole("textbox");
		await waitFor(() => assert.equal(hasRecipe(document.querySelector("[data-composer-stop]"), "btn"), true));
		await page.user.click(field);
		await page.user.paste("draft");
		await waitFor(() => {
			assert.equal(field.textContent, "draft");
			assert.equal(Boolean(document.querySelector("[data-composer-stop]")), false);
			assert.equal(hasRecipe(document.querySelector("[data-composer-send]"), "btn"), true);
		});
		assert.equal(sends, 0);
		assert.equal(stops, 0);
		const send = document.querySelector<HTMLButtonElement>("[data-composer-send]")!;
		await page.user.pointer({ target: send, keys: "[MouseRight]" });
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-composer-send-menu]")), true));
		await page.user.keyboard("{Escape}");
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-composer-send-menu]")), false));
		assert.equal(sends, 0);
		await page.user.click(send);
		await waitFor(() => assert.equal(sends, 1));
		assert.equal(stops, 0);
	} finally {
		await page.close(ctx);
	}
});

it("停用时保留原生输入和粘贴，快捷入口消失", { timeout: 30000 }, async () => {
	const page = await setup({ enabled: false });
	try {
		page.render(<Example />);
		const field = await page.screen.findByRole("textbox");
		await page.user.click(field);
		await page.user.paste("draft");
		await waitFor(() => {
			assert.equal(field.textContent, "draft");
			assert.equal(Boolean(page.screen.queryByText("@")), false);
			assert.equal(Boolean(document.querySelector("[data-composer-send]")), true);
		});
	} finally {
		await page.close(ctx);
	}
});

// Pi 会保留已关闭的选项。通过触发器关联的列表或弹层定位当前菜单。
function pointerReady(node: HTMLElement) {
	return (
		node.isConnected &&
		!node.closest('[hidden], [inert], [data-closed], [disabled], [data-disabled], [aria-disabled="true"]') &&
		window.getComputedStyle(node).pointerEvents !== "none"
	);
}

async function openPicker(
	page: Awaited<ReturnType<typeof setup>>,
	panel: HTMLElement,
	triggerSelector: string,
	popupSelector: string,
	optionSelector: string,
) {
	const trigger = await waitFor(() => {
		const button = panel.querySelector<HTMLButtonElement>(`[data-composer-footer] ${triggerSelector}`);
		assert.ok(button && pointerReady(button));
		assert.equal(button.getAttribute("aria-expanded"), "false");
		return button;
	});
	await page.user.click(trigger);
	const { popup, option } = await waitFor(() => {
		assert.equal(trigger.getAttribute("aria-expanded"), "true");
		const id = trigger.getAttribute("aria-controls");
		assert.ok(id);
		const popup = document.getElementById(id)?.closest<HTMLElement>(`${popupSelector}[data-open]`);
		assert.ok(popup && pointerReady(popup));
		const option = popup.querySelector<HTMLElement>(optionSelector);
		assert.ok(option && pointerReady(option));
		return { popup, option };
	});
	return { trigger, popup, option };
}

async function waitForPickerClose(trigger: HTMLElement, popup: HTMLElement) {
	await waitFor(() => {
		assert.equal(trigger.getAttribute("aria-expanded"), "false");
		assert.equal(popup.isConnected && popup.hasAttribute("data-open"), false);
	});
}

it("主会话和子会话分别打开原生选择菜单，位置错误保留在对应页脚", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		let sends = 0;
		const send = async () => {
			sends++;
		};
		page.render(
			<>
				<Example send={send} />
				<Example conversation="2" withError send={send} />
			</>,
		);
		await waitFor(() => assert.equal(document.querySelectorAll(".shell-here").length, 2));
		const [main, child] = document.querySelectorAll<HTMLElement>("[data-composer]");
		assert.equal(Boolean(main.querySelector("[data-error-line]")), false);
		assert.equal(child.querySelector("[data-error-line]")?.textContent, "位置更新失败");
		await waitFor(() => {
			assert.equal(main.querySelectorAll('[data-rb-picker-icon][aria-hidden="true"]').length, 2);
			assert.equal(child.querySelectorAll('[data-rb-picker-arrow][aria-hidden="true"]').length, 2);
			assert.equal(Boolean(main.querySelector("[data-rb-attach]")), false);
		});
		const levels = await openPicker(
			page,
			child,
			"[data-providers-thinking]",
			"[data-providers-levels]",
			'[data-providers-level="high"]',
		);
		await page.user.click(levels.option);
		await waitForPickerClose(levels.trigger, levels.popup);
		await waitFor(() => {
			assert.equal(child.querySelector("[data-providers-thinking]")?.textContent, "high");
			assert.equal(child.querySelectorAll("[data-providers-thinking] > [data-rb-picker-icon]").length, 1);
			assert.equal(child.querySelectorAll("[data-providers-thinking] > [data-rb-picker-arrow]").length, 1);
			assert.equal(main.querySelector("[data-providers-thinking]")?.textContent?.includes("medium"), true);
		});
		const models = await openPicker(
			page,
			main,
			"[data-providers-model-trigger]",
			"[data-providers-models]",
			'[data-providers-model="second"]',
		);
		await page.user.click(models.option);
		await waitForPickerClose(models.trigger, models.popup);
		await waitFor(() => {
			assert.equal(
				main.querySelector("[data-providers-model-trigger] [data-providers-name]")?.textContent,
				"另一个模型",
			);
			assert.equal(
				child.querySelector("[data-providers-model-trigger] [data-providers-name]")?.textContent,
				"测试模型",
			);
			assert.equal(main.querySelectorAll("[data-providers-model-trigger] > [data-rb-picker-icon]").length, 1);
			assert.equal(main.querySelectorAll("[data-providers-model-trigger] > [data-rb-picker-arrow]").length, 1);
		});
		const reopened = await openPicker(
			page,
			main,
			"[data-providers-model-trigger]",
			"[data-providers-models]",
			'[data-providers-model="second"]',
		);
		await page.user.keyboard("{Escape}");
		await waitForPickerClose(reopened.trigger, reopened.popup);
		assert.equal(
			main.querySelector("[data-providers-model-trigger] [data-providers-name]")?.textContent,
			"另一个模型",
		);
		assert.equal(sends, 0);
	} finally {
		await page.close(ctx);
	}
});

it("上下文轨道沿用 Elanor 的百分比与告警，其他读数及 Shell 页脚独立", { timeout: 30000 }, async () => {
	const page = await setup();
	let track: Element | undefined;
	let bar: HTMLElement | undefined;
	try {
		for (const [value, semantic] of [
			[79, "neutral"],
			[80, "warning"],
			[95, "negative"],
		] as const) {
			const figures = (
				<div data-composer-figures="">
					<button type="button" data-figure="context" aria-label="上下文">
						<Meter.Root aria-hidden semantic={semantic} value={value} render={<span />}>
							<Meter.Track className="original-track" render={<span />}>
								<Meter.Indicator className="original-indicator" render={<span />} />
							</Meter.Track>
						</Meter.Root>
						<span data-figure-value="">{value}%</span>
					</button>
					<button type="button" data-figure="cost">
						<span data-figure-value="">0</span>
					</button>
				</div>
			);
			page.render(<Example figures={figures} />);
			await waitFor(() => {
				const meter = document.querySelector('[data-figure="context"] > [role="meter"]');
				track = meter?.querySelector(".original-track") ?? undefined;
				bar = track?.querySelector<HTMLElement>(".original-indicator") ?? undefined;
				assert.equal(hasRecipe(track, "meter"), true);
				assert.equal(hasRecipe(bar, "meter-bar"), true);
				assert.equal(meter?.getAttribute("data-semantic"), semantic);
				assert.equal(meter?.getAttribute("aria-valuenow"), String(value));
				assert.equal(bar?.style.width, `${value}%`);
				const gauge = document.querySelector("[data-rb-context-gauge]");
				assert.equal(gauge?.getAttribute("data-rb-context-gauge"), semantic);
				assert.equal(gauge?.getAttribute("aria-hidden"), "true");
				assert.equal(gauge?.textContent, `${value}%`);
				assert.equal(
					document.querySelector('[data-figure="context"] [data-figure-value]')?.textContent,
					`${value}%`,
				);
				assert.equal(hasRecipe(document.querySelector('[data-figure="cost"] span'), "meter-bar"), false);
				assert.equal(document.querySelectorAll(".shell-here").length, 1);
			});
		}
	} finally {
		await page.close(ctx);
	}
	assert.equal(hasRecipe(track, "meter"), false);
	assert.equal(hasRecipe(bar, "meter-bar"), false);
	assert.equal(track?.classList.contains("original-track"), true);
	assert.equal(bar?.classList.contains("original-indicator"), true);
});

function ContextFigure({ value, loading = false }: { value: number; loading?: boolean }) {
	const popup = usePopup();
	return (
		<Popover.Root popup={popup}>
			<Popover.Trigger data-figure="context" aria-label="上下文详情">
				<Meter.Root aria-hidden value={value} semantic="neutral" render={<span />}>
					<Meter.Track render={<span />}>
						<Meter.Indicator render={<span />} />
					</Meter.Track>
				</Meter.Root>
				{loading ? <span data-figure-loading="" /> : <span data-figure-value="">完整读数</span>}
			</Popover.Trigger>
			<Popover.Portal>
				<Popover.Positioner>
					<Popover.Popup data-figure-detail="context">上下文使用详情</Popover.Popup>
				</Popover.Positioner>
			</Popover.Portal>
		</Popover.Root>
	);
}

it("上下文圆环仅使用已知正值，按四舍五入阈值显示，原按钮仍打开详情", { timeout: 30000 }, async () => {
	const page = await setup();
	try {
		const show = (value: number, loading = false, key = "original") => {
			page.render(
				<Example
					figures={
						<div data-composer-figures="">
							<ContextFigure key={key} value={value} loading={loading} />
						</div>
					}
				/>,
			);
		};
		show(69.49);
		const button = await page.screen.findByRole("button", { name: "上下文详情" });
		await waitFor(() => {
			const ring = button.querySelector("[data-rb-context-gauge]");
			assert.equal(ring?.textContent, "");
			assert.equal(
				ring?.querySelector("circle[pathLength]")?.getAttribute("stroke-dashoffset"),
				String(100 - 69.49),
			);
		});
		show(69.5);
		await waitFor(() => {
			assert.equal(button.querySelector("[data-rb-context-gauge]")?.textContent, "70%");
			assert.equal(button.querySelector("[data-figure-value]")?.textContent, "完整读数");
			assert.equal(button.querySelector('[role="meter"]')?.getAttribute("aria-hidden"), "true");
		});
		await page.user.click(button);
		await waitFor(() =>
			assert.equal(Boolean(document.querySelector('[data-figure-detail="context"][data-open]')), true),
		);
		await page.user.keyboard("{Escape}");
		await waitFor(() =>
			assert.equal(Boolean(document.querySelector('[data-figure-detail="context"][data-open]')), false),
		);
		show(0);
		await waitFor(() => {
			assert.equal(button.querySelector('[role="meter"]')?.getAttribute("aria-valuenow"), "0");
			assert.equal(Boolean(button.querySelector("[data-rb-context-gauge]")), false);
		});
		show(75, true);
		await waitFor(() => {
			assert.equal(Boolean(button.querySelector("[data-figure-loading]")), true);
			assert.equal(Boolean(button.querySelector("[data-rb-context-gauge]")), false);
		});
		show(75, false, "replacement");
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-rb-context-gauge]").length, 1);
			assert.equal(document.querySelector("[data-rb-context-gauge]")?.textContent, "75%");
			assert.equal(Boolean(button.querySelector("[data-rb-context-gauge]")), false);
		});
		const meter = document.querySelector('[data-figure="context"] [role="meter"]')!;
		meter.setAttribute("aria-valuenow", "NaN");
		await waitFor(() => assert.equal(Boolean(document.querySelector("[data-rb-context-gauge]")), false));
	} finally {
		await page.close(ctx);
	}
});

for (const phone of [false, true]) {
	it(phone ? "窄屏恢复原生页脚" : "无配置权限只读模型，关闭后归还样式", { timeout: 30000 }, async () => {
		const page = await setup({ phone });
		let send: HTMLElement | undefined;
		try {
			page.render(<Example readOnly />);
			await waitFor(() => {
				assert.equal(document.querySelectorAll('[data-providers-picker="read"]').length, 2);
				assert.equal(Boolean(document.querySelector("[data-providers-model-trigger]")), false);
				assert.equal(Boolean(document.querySelector("[data-rb-picker-icon], [data-rb-picker-arrow]")), false);
				assert.equal(Boolean(document.querySelector("[data-test-pickers]")), true);
				assert.equal(Boolean(document.querySelector(".shell-here")), true);
				assert.equal(hasRecipe(document.querySelector("[data-composer-send]"), "btn"), !phone);
			});
			const toggle = page.screen.getByRole("button", { name: "右侧栏" });
			await page.user.click(toggle);
			await waitFor(() => assert.equal(toggle.getAttribute("aria-expanded"), "true"));
			assert.equal(hasRecipe(toggle, "btn"), false);
			send = document.querySelector<HTMLElement>("[data-composer-send]")!;
			send.className = "test-original";
			await waitFor(() => assert.equal(hasRecipe(send, "btn"), !phone));
		} finally {
			await page.close(ctx);
		}
		assert.equal(hasRecipe(send, "btn"), false);
		assert.equal(send?.className, "test-original");
	});
}

it("文件面板只使用当前会话提供的入口，已有标签直接切回", () => {
	const pane = "side:pi.files.pane" as PaneId;
	const calls: string[] = [];
	const tabs: SessionTabs = {
		views: [],
		entries: [],
		area: { current: null },
		shown: "transcript" as PaneId,
		things: { kind: "ready", rows: [] },
		make: undefined,
		close: () => assert.fail("不应关闭标签"),
		keep: () => assert.fail("不应固定标签"),
		show: (id) => calls.push(id),
		open: (pick) => {
			assert.deepEqual(pick, { kind: "part", part: "pi.files.pane" });
			calls.push("open");
		},
	};
	assert.equal(Boolean(fileAction(tabs)), false);
	fileAction({ ...tabs, entries: [{ part: "pi.files.pane", title: "文件", icon: FolderIcon }] })?.();
	fileAction({
		...tabs,
		views: [
			{
				pane,
				title: "文件",
				icon: FolderIcon,
				kind: "part",
				pending: false,
				unseen: false,
				closable: true,
				shown: false,
			},
		],
	})?.();
	assert.deepEqual(calls, ["open", pane]);
});
