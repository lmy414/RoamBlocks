import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx, defineFacet, Translations } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { useComponent } from "@earendil-works/pi-roam/v1/web";
import { AnswerFoot, type AnswerFootProps, Composer } from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { toneClass } from "../shared/index.ts";
import { messages } from "./actions.tsx";
import web, { ReadingHold } from "./web.tsx";

const session = ids.session("test");

function secureClipboard() {
	const previous = Object.getOwnPropertyDescriptor(globalThis, "isSecureContext");
	Object.defineProperty(globalThis, "isSecureContext", { value: true, configurable: true });
	return () => {
		if (previous) Object.defineProperty(globalThis, "isSecureContext", previous);
		else Reflect.deleteProperty(globalThis, "isSecureContext");
	};
}

function Chat({ enabled }: { enabled: boolean }) {
	const Field = useComponent(Composer);
	if (!Field) return null;
	return (
		<>
			{enabled && <ReadingHold />}
			<section data-transcript="1">
				<div data-transcript-scroller="">
					<div data-selectable="">
						<div data-row-key="1">
							<article data-transcript-user="own">原消息</article>
						</div>
					</div>
				</div>
				<Field
					draft=""
					where={{ workspace: session, session, conversation: ids.conversation("1") }}
					send={async () => {}}
				/>
			</section>
		</>
	);
}

it("阅读区标记随挂载和卸载切换，保留消息和输入草稿", { timeout: 30000 }, async () => {
	const page = await pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences"],
		},
		ctx,
	);
	try {
		page.render(<Chat enabled />);
		await waitFor(() => {
			assert.equal(Boolean(document.querySelector('[data-rb-reading=""][hidden]')), true);
			assert.equal(Boolean(document.querySelector("[data-composer] [contenteditable=true]")), true);
		});
		await page.user.click(page.screen.getByRole("textbox"));
		await page.user.keyboard("draft");
		page.render(<Chat enabled={false} />);
		await waitFor(() => {
			assert.equal(Boolean(document.querySelector("[data-rb-reading]")), false);
			assert.equal(document.querySelector("[data-transcript-user]")?.textContent, "原消息");
			assert.equal(document.querySelector("[data-composer] [contenteditable=true]")?.textContent, "draft");
		});
	} finally {
		await page.close(ctx);
	}
});

const markdown = "# 标题\n\n| 列 | 值 |\n|---|---|\n| 一 | 二 |\n\n```ts\nconst text = '原文';\n```\n";

function AnswerExample({
	quote,
	text = markdown,
	noTime,
}: {
	quote: (() => void) | null;
	text?: string;
	noTime?: boolean;
}) {
	const time = { label: "09:30", dateTime: "2026-12-28T09:30:00" };
	return (
		<article data-transcript-answer="final">
			<div data-transcript-markdown="">回答正文</div>
			<AnswerFoot
				answer={{ key: "answer", markdown: text }}
				arrived
				time={noTime ? null : time}
				timeNode={<time>宿主时间</time>}
				quote={quote}
				quoteButton={
					quote && (
						<button type="button" onClick={quote}>
							宿主引用
						</button>
					)
				}
				copy={
					<button type="button" onClick={() => navigator.clipboard.writeText(text)}>
						宿主复制
					</button>
				}
				BuiltIn={OriginalFoot}
			/>
			<input aria-label="草稿" defaultValue="draft" />
		</article>
	);
}

function OriginalFoot({ copy, quoteButton, timeNode }: AnswerFootProps) {
	return (
		<div data-original-foot="">
			{copy}
			{quoteButton}
			{timeNode}
		</div>
	);
}

it("替换回答操作行，保留复制和引用，按原文下载并在无引用权限时隐藏入口", { timeout: 30000 }, async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences"],
			language: "zh-Hans",
			facets: [{ name: "dev.roamblocks.conversation", facet: web }],
		},
		ctx,
	);
	const restore = secureClipboard();
	try {
		const quote = t.mock.fn();
		const copy = t.mock.method(navigator.clipboard, "writeText", async () => {});
		const create = t.mock.method(URL, "createObjectURL", () => "blob:answer");
		const revoke = t.mock.method(URL, "revokeObjectURL", () => {});
		let filename = "";
		let href = "";
		t.mock.method(HTMLAnchorElement.prototype, "click", function (this: HTMLAnchorElement) {
			filename = this.download;
			href = this.href;
		});

		page.render(<AnswerExample quote={quote} />);
		await waitFor(() => {
			assert.equal(document.querySelectorAll("[data-rb-reading]").length, 1);
			assert.equal(document.querySelectorAll("[data-rb-answer-foot][data-arrived]").length, 1);
			assert.equal(Boolean(document.querySelector("[data-original-foot]")), false);
			assert.equal(document.querySelector("time")?.textContent, "09:30");
		});
		await page.user.click(page.screen.getByText("回答正文"));
		assert.equal(quote.mock.callCount(), 0);
		assert.equal(copy.mock.callCount(), 0);
		assert.equal(create.mock.callCount(), 0);
		assert.equal(Boolean(page.screen.queryByRole("button", { name: "宿主复制" })), false);
		assert.equal(Boolean(page.screen.queryByRole("button", { name: "宿主引用" })), false);
		assert.equal(document.querySelector("time")?.getAttribute("datetime"), "2026-12-28T09:30:00");
		assert.equal(Boolean(document.querySelector("[data-transcript-quote] svg")), true);
		const field = page.screen.getByRole<HTMLInputElement>("textbox", { name: "草稿" });
		await page.user.click(field);
		await page.user.click(page.screen.getByRole("button", { name: "复制回答" }));
		await page.user.click(page.screen.getByRole("button", { name: "引用" }));
		assert.equal(copy.mock.calls[0]?.arguments[0], markdown);
		assert.equal(quote.mock.callCount(), 1);
		assert.equal(document.activeElement === field, true);
		quote.mock.mockImplementationOnce(() => {
			throw new Error("拒绝引用");
		});
		await page.user.click(page.screen.getByRole("button", { name: "引用" }));
		const retryQuote = await page.screen.findByRole("button", { name: "引用失败，重试" });
		assert.equal(document.activeElement === field, true);
		retryQuote.focus();
		await page.user.keyboard(" ");
		await waitFor(() => assert.equal(quote.mock.callCount(), 3));
		await page.user.click(field);
		await page.user.tab({ shift: true });
		assert.equal(document.activeElement?.getAttribute("aria-label"), "下载 Markdown");
		await page.user.keyboard("{Enter}");
		await waitFor(() => assert.equal(document.querySelector("output")?.textContent, "已请求下载"));
		assert.equal(filename, "answer.md");
		assert.equal(href, "blob:answer");
		const blob = create.mock.calls[0]?.arguments[0];
		assert.ok(blob instanceof Blob);
		assert.equal(blob.type, "text/markdown;charset=utf-8");
		assert.equal(await blob.text(), markdown);

		page.render(<AnswerExample quote={null} />);
		await waitFor(() => {
			assert.equal(Boolean(page.screen.queryByRole("button", { name: "引用" })), false);
			assert.equal(Boolean(page.screen.queryByRole("button", { name: "复制回答" })), true);
		});
		await waitFor(() => assert.equal(revoke.mock.calls[0]?.arguments[0], "blob:answer"), { timeout: 3000 });

		create.mock.mockImplementationOnce(() => {
			throw new Error("无法创建文件地址");
		});
		await page.user.click(field);
		await page.user.click(page.screen.getByRole("button", { name: "下载 Markdown" }));
		const retry = await page.screen.findByRole("button", { name: "下载失败，重试" });
		assert.equal(document.activeElement === field, true);
		await page.user.click(retry);
		assert.equal(document.activeElement === field, true);
		assert.equal(field.value, "draft");
		await waitFor(() => {
			assert.equal(Boolean(page.screen.queryByRole("button", { name: "下载 Markdown" })), true);
			assert.equal(create.mock.callCount(), 3);
		});
		await waitFor(() => assert.equal(revoke.mock.callCount(), 2), { timeout: 3000 });
		page.render(<AnswerExample quote={null} text=" " noTime />);
		await waitFor(() => {
			assert.equal(Boolean(document.querySelector("[data-rb-download], time")), false);
			assert.equal(Boolean(document.querySelector("[data-transcript-quote]")), false);
		});
		page.behavior.setLanguage("en");
		const english = await page.screen.findByRole("button", { name: "Copy answer" });
		copy.mock.mockImplementationOnce(async () => {
			throw new Error("denied");
		});
		await page.user.click(english);
		await waitFor(() => assert.equal(english.dataset.copyState, "error"));
		await page.user.click(english);
		await waitFor(() => assert.equal(english.dataset.copyState, "copied"));
		assert.equal(copy.mock.calls.at(-1)?.arguments[0], " ");
		Object.defineProperty(globalThis, "isSecureContext", { value: false, configurable: true });
		page.render(<AnswerExample quote={null} text="" />);
		await waitFor(() => assert.equal(Boolean(page.screen.queryByRole("button", { name: "宿主复制" })), true));
		assert.equal(Boolean(document.querySelector("[data-copy-state]")), false);
	} finally {
		restore();
		await page.close(ctx);
	}
	assert.equal(Boolean(document.querySelector("[data-rb-answer-foot], [data-rb-reading]")), false);
});

// pageStandIns 自动挂载完整 facet 的 pageHold。这里只提供译文，由 Tables 控制挂载和卸载。
const translationsOnly = defineFacet((_host, self) => {
	self.contribute(Translations, messages.translations);
});

function Tables({
	enabled,
	value,
	revision,
	hidden,
	streaming,
	collapsed,
}: {
	enabled: boolean;
	value: string;
	revision: number;
	hidden?: boolean;
	streaming?: boolean;
	collapsed?: boolean;
}) {
	return (
		<>
			{enabled && <ReadingHold />}
			<section data-transcript="">
				<div data-transcript-scroller="">
					<div data-selectable="">
						<div data-row-key="user">
							<article data-transcript-user="own" data-align="end">
								<div className="original">
									用户消息
									<blockquote data-transcript-quoted="" className="quoted">
										引用原文
									</blockquote>
								</div>
							</article>
						</div>
						<div data-row-key="answer">
							<article
								data-transcript-answer={streaming ? "note" : "final"}
								hidden={hidden}
								data-truncated={collapsed ? "" : undefined}
							>
								<div data-transcript-markdown="">
									<div data-fade="" className="scroll">
										<table className="first">
											<thead>
												<tr>
													<th>项目</th>
												</tr>
											</thead>
											<tbody>
												<tr>
													<td>{value}</td>
												</tr>
											</tbody>
										</table>
									</div>
									<div key={revision} data-fade="">
										<table className="second">
											<thead>
												<tr>
													<th>值</th>
												</tr>
											</thead>
											<tbody>
												<tr>
													<td>第{revision}版</td>
												</tr>
											</tbody>
										</table>
									</div>
									<div data-code-snippet="" data-variant="block" className="snippet">
										<div data-fade="">
											<pre>
												<code>
													<span>const x = </span>
													{value}
													{"\n"}
												</code>
											</pre>
										</div>
										<span>
											<button type="button" data-copy-state="idle" className="native">
												复制代码
											</button>
										</span>
									</div>
								</div>
								{!streaming && <div data-transcript-answer-foot="" />}
							</article>
						</div>
					</div>
				</div>
				<input aria-label="草稿" defaultValue="未发送" />
			</section>
			<table className="outside">
				<tbody>
					<tr>
						<td>其他页面</td>
					</tr>
				</tbody>
			</table>
		</>
	);
}

it("表格操作读取当前内容，流式重挂载后只保留一组操作，停用时恢复 Pi 的节点和类", { timeout: 30000 }, async (t) => {
	const page = await pageStandIns(
		{
			tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
			builtIns: ["things", "transcript", "mentions", "preferences"],
			language: "zh-Hans",
			facets: [{ name: "dev.roamblocks.conversation", facet: translationsOnly }],
		},
		ctx,
	);
	const restore = secureClipboard();
	try {
		const copy = t.mock.method(navigator.clipboard, "writeText", async () => {});
		const create = t.mock.method(URL, "createObjectURL", () => "blob:table");
		const revoke = t.mock.method(URL, "revokeObjectURL", () => {});
		let filename = "";
		t.mock.method(HTMLAnchorElement.prototype, "click", function (this: HTMLAnchorElement) {
			filename = this.download;
		});
		page.render(<Tables enabled value="旧值" revision={1} />);
		const selector = "[data-rb-table-tools]";
		await waitFor(
			() => {
				assert.equal(document.querySelectorAll("[data-rb-reading]").length, 1);
				assert.equal(document.querySelectorAll(selector).length, 2);
				assert.equal(document.querySelectorAll("[data-rb-code-tools]").length, 1);
				for (const name of ["first", "second"]) {
					const toolbar = document.querySelector(`.${name}`)?.parentElement?.previousElementSibling;
					assert.equal(toolbar?.querySelectorAll(selector).length, 1);
				}
				assert.equal(document.querySelector(".outside")?.className, "outside");
				for (const [node, recipe] of [
					[".original", "list-cell"],
					[".scroll", "table-wrap"],
					[".first", "table"],
					[".snippet", "code-block"],
					[".native", "btn"],
					[".quoted", "list-cell"],
				]) {
					const classes = document.querySelector(node)?.classList;
					assert.equal(
						toneClass(recipe)
							.split(/\s+/)
							.every((name) => classes?.contains(name)),
						true,
					);
				}
			},
			{ timeout: 2500 },
		);
		const original = document.querySelector(".first");
		const code = document.querySelector(".native");
		const field = page.screen.getByRole<HTMLInputElement>("textbox", { name: "草稿" });
		await page.user.click(field);
		await page.user.click(page.screen.getAllByRole("button", { name: "复制表格" })[0]);
		await waitFor(() => assert.equal(copy.mock.calls[0]?.arguments[0], "| 项目 |\n| --- |\n| 旧值 |"));
		assert.equal(document.activeElement === field, true);
		page.render(<Tables enabled value="新值" revision={2} />);
		await waitFor(
			() => {
				assert.equal(document.querySelectorAll(selector).length, 2);
				assert.equal(document.querySelector(".second")?.textContent, "值第2版");
				assert.equal(
					Boolean(
						document.querySelector(".second")?.parentElement?.previousElementSibling?.querySelector(selector),
					),
					true,
				);
			},
			{ timeout: 2500 },
		);
		await page.user.click(page.screen.getAllByRole("button", { name: "复制表格" })[0]);
		await page.user.click(page.screen.getAllByRole("button", { name: "下载表格 CSV" })[1]);
		assert.equal(copy.mock.calls[1]?.arguments[0], "| 项目 |\n| --- |\n| 新值 |");
		assert.equal(filename, "table.csv");
		const file = create.mock.calls[0]?.arguments[0];
		assert.ok(file instanceof Blob);
		assert.equal(file.type, "text/csv;charset=utf-8");
		assert.equal(await file.text(), '"值"\r\n"第2版"\r\n');
		assert.equal(document.activeElement === field, true);
		assert.equal(field.value, "未发送");
		await waitFor(() => assert.equal(revoke.mock.callCount(), 1), { timeout: 3000 });
		copy.mock.mockImplementationOnce(async () => {
			throw new Error("拒绝复制");
		});
		await page.user.click(page.screen.getAllByRole("button", { name: "复制表格" })[0]);
		await waitFor(() =>
			assert.equal(document.querySelector(selector)?.querySelector("output")?.dataset.feedback, "复制失败，重试"),
		);
		await page.user.click(page.screen.getByRole("button", { name: "下载代码文本" }));
		assert.equal(filename, "code.txt");
		const plain = create.mock.calls[1]?.arguments[0];
		assert.ok(plain instanceof Blob);
		assert.equal(plain.type, "text/plain;charset=utf-8");
		assert.equal(await plain.text(), "const x = 新值\n");
		assert.equal(document.activeElement === field, true);
		assert.equal(document.querySelector(".snippet code span")?.textContent, "const x = ");
		await waitFor(() => assert.equal(revoke.mock.callCount(), 2), { timeout: 3000 });
		for (const flags of [{ hidden: true }, { streaming: true }, { collapsed: true }, {}]) {
			page.render(<Tables enabled value="新值" revision={2} {...flags} />);
			await waitFor(
				() => {
					const expected = flags.hidden || flags.streaming || flags.collapsed ? 0 : 1;
					assert.equal(document.querySelectorAll("[data-rb-code-tools]").length, expected);
					assert.equal(document.querySelectorAll(selector).length, expected * 2);
				},
				{ timeout: 2500 },
			);
		}
		const table = document.querySelector(".first");
		const img = document.createElement("img");
		table?.querySelector("td")?.append(img);
		await waitFor(() => assert.equal(document.querySelectorAll(selector).length, 1));
		img.remove();
		await waitFor(() => assert.equal(document.querySelectorAll(selector).length, 2));
		page.render(<Tables enabled={false} value="新值" revision={2} />);
		await waitFor(
			() => {
				assert.equal(document.querySelectorAll(selector).length, 0);
				assert.equal(document.querySelectorAll("[data-rb-code-tools]").length, 0);
				assert.equal(document.querySelectorAll("[data-rb-reading]").length, 0);
				for (const name of ["original", "scroll", "first", "second", "snippet", "quoted", "native"]) {
					assert.equal(document.querySelector(`.${name}`)?.className, name);
				}
			},
			{ timeout: 2500 },
		);
		assert.equal(document.querySelector(".first") === original, true);
		assert.equal(document.querySelector(".native") === code, true);
		assert.equal(document.querySelector(".first")?.textContent, "项目新值");
	} finally {
		restore();
		await page.close(ctx);
	}
	assert.equal(
		Boolean(document.querySelector("[data-rb-reading], [data-rb-table-tools], [data-rb-code-tools]")),
		false,
	);
});
