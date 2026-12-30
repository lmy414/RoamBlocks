import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { waitFor } from "@testing-library/dom";
import { useLayoutEffect } from "react";
import { toneClass } from "../shared/index.ts";
import web from "./web.tsx";

type ListProps = {
	id: string;
	width?: number;
	count?: number;
	hidden?: boolean;
	reversed?: boolean;
	duplicate?: boolean;
	end: () => void;
};

function List({ id, width = 706, count = 8, hidden, reversed, duplicate, end }: ListProps) {
	// stand-in 没有布局回调，提交新的模拟尺寸后通知监听器。
	useLayoutEffect(() => {
		window.dispatchEvent(new Event("resize"));
	});
	const rows = Array.from({ length: count }, (_, index) => ({ key: `row-${index}`, index }));
	const height = 240;
	const extent = count * 100;
	const start = reversed ? height - extent : 0;
	const box = (node: HTMLElement | null) => {
		if (node) node.getBoundingClientRect = () => new DOMRect(0, 20, width, height);
	};
	const viewport = (node: HTMLDivElement | null) => {
		if (!node) return;
		box(node);
		Object.defineProperties(node, {
			clientWidth: { configurable: true, value: width - 12 },
			clientHeight: { configurable: true, value: height },
			scrollHeight: { configurable: true, value: extent },
			scrollWidth: { configurable: true, value: width - 12 },
		});
	};
	return (
		<section data-transcript={id} hidden={hidden}>
			<div style={{ position: "relative" }} ref={box}>
				<div data-transcript-scroller="" data-reversed={reversed ? "" : undefined} ref={viewport}>
					<div
						data-selectable=""
						style={{ paddingRight: 30 }}
						ref={(node) => {
							if (node) node.getBoundingClientRect = () => new DOMRect(0, 20, width - 12, extent);
						}}
					>
						{rows.map(({ key, index }) => (
							<div
								key={key}
								data-row-key={key}
								ref={(node) => {
									if (node)
										node.getBoundingClientRect = () => {
											const scroll = node.closest<HTMLElement>("[data-transcript-scroller]")?.scrollTop ?? 0;
											return new DOMRect(0, 20 + index * 100 + start - scroll, width - 12, 100);
										};
								}}
							>
								{index % 2 === 0 ? (
									<article data-transcript-user="own">测试问题</article>
								) : (
									<article data-transcript-answer="final">测试回答</article>
								)}
							</div>
						))}
						<div data-row-key="tool">
							<div>
								<article data-transcript-user="own">嵌套节点</article>
							</div>
						</div>
					</div>
				</div>
				{duplicate && <div data-transcript-scroller="" />}
				<div>
					<span data-transcript-to-end="" data-shown="">
						<button type="button" onClick={end}>
							原生跟随
						</button>
					</span>
				</div>
			</div>
			<input aria-label={`草稿 ${id}`} defaultValue="未发送" />
		</section>
	);
}

const track = "[data-rb-turn-track]";
const scroller = "[data-transcript-scroller]";
const active = "[data-rb-turn-current]";

it("各分栏独立定位，保留草稿焦点、选区和原生跟随，行回收后移除旧目标", { timeout: 30000 }, async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences"],
			language: "zh-Hans",
			facets: [{ name: "dev.roamblocks.conversation", facet: web }],
		},
		ctx,
	);
	try {
		const end = t.mock.fn();
		const render = (props: Partial<ListProps> = {}) =>
			page.render(
				<>
					<List id="1" end={end} {...props} />
					<List id="2" end={end} reversed />
				</>,
			);
		render();
		await waitFor(() => assert.equal(document.querySelectorAll(track).length, 2), { timeout: 2500 });
		const main = document.querySelector<HTMLElement>("[data-transcript='1']")!;
		const side = document.querySelector<HTMLElement>("[data-transcript='2']")!;
		const list = main.querySelector<HTMLElement>(scroller)!;
		const other = side.querySelector<HTMLElement>(scroller)!;
		const native = main.querySelector<HTMLButtonElement>("[data-transcript-to-end] > button")!;
		const draft = main.querySelector<HTMLInputElement>("input")!;
		assert.equal(main.querySelectorAll("[data-rb-turn]").length, 4);
		assert.equal(main.querySelectorAll("[data-selectable] [data-rb-turn]").length, 0);
		assert.equal(main.querySelector(active)?.getAttribute("data-rb-turn"), "1");
		assert.equal(side.querySelector(active)?.getAttribute("data-rb-turn"), "4");
		assert.equal(
			toneClass("btn")
				.split(/\s+/)
				.every((name) => main.querySelector(active)?.classList.contains(name)),
			true,
		);
		assert.equal(main.querySelector("[data-rb-turn='1']")?.getAttribute("aria-label"), "已加载的第 1 轮");
		assert.equal(main.querySelector("[data-rb-turn='1']")?.getAttribute("title")?.includes("测试"), false);
		await page.user.click(draft);
		const target = main.querySelector<HTMLButtonElement>("[data-rb-turn='3']")!;
		await page.user.click(target);
		assert.equal(document.activeElement === draft, true);
		assert.equal(draft.value, "未发送");
		assert.equal(list.scrollTop, 368);
		assert.equal(other.scrollTop, 0);
		list.dispatchEvent(new Event("scroll"));
		await waitFor(() => assert.equal(main.querySelector(active)?.getAttribute("data-rb-turn"), "3"), {
			timeout: 2500,
		});
		await page.user.click(main.querySelector<HTMLButtonElement>("[data-rb-previous-turn]")!);
		assert.equal(list.scrollTop, 168);
		assert.equal(document.activeElement === draft, true);
		const selection = document.getSelection()!;
		selection.selectAllChildren(main.querySelector("[data-row-key='row-1']")!);
		const anchor = selection.anchorNode;
		const offset = selection.anchorOffset;
		side.querySelector<HTMLButtonElement>("[data-rb-turn='2']")!.click();
		assert.equal(other.scrollTop, -392);
		assert.equal(list.scrollTop, 168);
		assert.equal(selection.anchorNode === anchor, true);
		assert.equal(selection.anchorOffset, offset);
		selection.removeAllRanges();
		target.focus();
		await page.user.keyboard("{Home}");
		assert.equal(document.activeElement?.getAttribute("data-rb-turn"), "1");
		await page.user.keyboard("{ArrowDown}");
		assert.equal(document.activeElement?.getAttribute("data-rb-turn"), "2");
		await page.user.keyboard("{End}");
		assert.equal(document.activeElement?.getAttribute("data-rb-turn"), "4");
		await page.user.keyboard("{Enter}");
		assert.equal(list.scrollTop, 560);
		assert.equal(other.scrollTop, -392);
		await page.user.click(native);
		assert.equal(end.mock.callCount(), 1);
		assert.equal(main.querySelector("[data-transcript-to-end] > button") === native, true);
		render({ count: 6 });
		await waitFor(() => assert.equal(main.querySelectorAll("[data-rb-turn]").length, 3), { timeout: 2500 });
		for (const change of [{ count: 5 }, { width: 520 }, { hidden: true }, { duplicate: true }, { id: "" }]) {
			render(change);
			await waitFor(
				() => {
					assert.equal(main.querySelectorAll(track).length, 0);
					assert.equal(side.querySelectorAll(track).length, 1);
				},
				{ timeout: 2500 },
			);
			render();
			await waitFor(() => assert.equal(main.querySelectorAll(track).length, 1), { timeout: 2500 });
		}
		const pane = main.parentElement!;
		pane.setAttribute("data-pane-kept", "1");
		await waitFor(() => assert.equal(document.querySelectorAll(track).length, 0), { timeout: 2500 });
		pane.removeAttribute("data-pane-kept");
		await waitFor(() => assert.equal(document.querySelectorAll(track).length, 2), { timeout: 2500 });
		const stale = main.querySelector<HTMLButtonElement>("[data-rb-turn='2']")!;
		main.dataset.transcript = "3";
		const position = list.scrollTop;
		stale.click();
		assert.equal(list.scrollTop, position);
		await waitFor(() => assert.equal(main.querySelector("[data-rb-turn='2']") === stale, false), { timeout: 2500 });
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll("[data-rb-turn-track], [data-rb-previous-turn]").length, 0);
});
