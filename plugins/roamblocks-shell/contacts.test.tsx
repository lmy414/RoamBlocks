import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { waitFor } from "@testing-library/dom";
import { useLayoutEffect, useRef, useState } from "react";
import { initial, watchNames } from "./contacts.ts";

it("首字保留一个 Unicode 字形，空名有占位符", () => {
	assert.equal(initial("  项目  "), "项");
	assert.equal(initial(" 👩‍💻计划"), "👩‍💻");
	assert.equal(initial("  "), "·");
});

it("增强原有会话、置顶和归档，更新改名及动态行", async () => {
	const page = await pageStandIns({}, ctx);
	let rename = () => {};
	let append = () => {};
	function Probe() {
		const browse = useRef<HTMLElement>(null);
		const [name, setName] = useState("桌边记录");
		const [extra, setExtra] = useState(false);
		rename = () => setName("会话改名");
		append = () => setExtra(true);
		useLayoutEffect(() => {
			if (browse.current) return watchNames(browse.current);
		}, []);
		return (
			<nav ref={browse}>
				<ul>
					<li data-coding-item-of="place">
						<a data-coding-row href="/w/project">
							<span data-coding-row-name>工作区</span>
						</a>
					</li>
					<li data-coding-item-of="session">
						<a data-coding-row href="/w/session">
							<span data-coding-row-name>{name}</span>
						</a>
					</li>
					<li data-coding-pinned-item>
						<a data-coding-row href="/w/pinned">
							<span data-coding-row-name>👩‍💻计划</span>
						</a>
					</li>
					<li data-coding-archived-row>
						<span data-coding-archived-name>旧会话</span>
					</li>
					{extra ? (
						<li data-coding-item-of="session">
							<a data-coding-row href="/w/new">
								<span data-coding-row-name>新聊天</span>
							</a>
						</li>
					) : null}
				</ul>
			</nav>
		);
	}
	try {
		page.render(<Probe />);
		async function find(selector: string) {
			return waitFor(() => {
				const element = document.querySelector<HTMLElement>(selector);
				assert.ok(element, selector);
				return element;
			});
		}
		const project = await find('[data-coding-item-of="place"] [data-coding-row-name]');
		const session = await find("[data-coding-item-of=session] [data-coding-row-name]");
		const pinned = await find("[data-coding-pinned-item] [data-coding-row-name]");
		const archived = await find("[data-coding-archived-name]");
		assert.equal(project.hasAttribute("data-rb-initial"), false);
		assert.equal(session.dataset.rbInitial, "桌");
		assert.equal(pinned.dataset.rbInitial, "👩‍💻");
		assert.equal(archived.dataset.rbInitial, "旧");
		assert.equal(session.title, "桌边记录");
		assert.equal((session.closest("a") as HTMLAnchorElement).getAttribute("href"), "/w/session");
		rename();
		await waitFor(() => assert.equal(session.dataset.rbInitial, "会"));
		assert.equal(session.title, "会话改名");
		append();
		await waitFor(() =>
			assert.equal(
				document.querySelector('[data-coding-item-of=session] [title="新聊天"]')?.getAttribute("data-rb-initial"),
				"新",
			),
		);
		assert.deepEqual(page.errors, []);
	} finally {
		await page.close(ctx);
	}
});
