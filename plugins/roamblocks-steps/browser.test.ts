import assert from "node:assert/strict";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { it } from "node:test";
import { fileURLToPath } from "node:url";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { makeWorkspace, Things } from "@earendil-works/pi-roam/v1/server";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	callAnswer,
	callsAnswer,
	ids,
	openPage,
	owner,
	TEST_MODEL_PROVIDER,
	testModelProvider,
} from "@earendil-works/pi-roam/v1/testing";

const plugins = ["steps", "shell", "lead"].map((name) =>
	fileURLToPath(new URL(`../roamblocks-${name}/`, import.meta.url)),
);
const code = `const fixture = "${"x".repeat(120)}";\nreturn { inlineFixture: "real transcript", length: fixture.length };`;
const failure = 'throw Error("two:second");';
const script = [
	callAnswer("codemode", { code }),
	"Fixture completed.",
	callsAnswer([
		{ tool: "codemode", args: { code: 'return "two:first";' } },
		{ tool: "codemode", args: { code: failure } },
	]),
	"Second completed.",
	callAnswer("codemode", {
		code: 'return await tools.pi__subagents__tools__spawn({name:"测试对话", task:"本地验证", wait:true});',
	}),
	"Third completed.",
];
const composer = "[data-composer] [contenteditable=true]";
const activity = "button[data-transcript-activity]";
const panel = '[aria-label="本次步骤"]';
const files = "[data-files-path]";
const draft = "保留主会话草稿";
const childDraft = "保留子会话草稿";

it("Coding 主会话与子对话的步骤在原处展开，保留侧栏和草稿", { timeout: 49000 }, async () => {
	const page = await openPage(
		{
			plugins: [...plugins, TEST_MODEL_PROVIDER],
			as: owner,
			viewport: { width: 1500, height: 900, phone: false },
			colorScheme: "dark",
			leaveOut: ["ssh"],
		},
		ctx,
	);
	const { browser, server, as: by } = page;
	const wait = async (expression: string, timeout = 9000) => {
		const end = Date.now() + timeout;
		while (Date.now() < end) {
			if (await browser.evaluate<boolean>(expression)) return;
			await new Promise((done) => setTimeout(done, 80));
		}
		throw new Error(`等待页面状态超时 ${expression}`);
	};
	const query = (selector: string) => `document.querySelector(${JSON.stringify(selector)})`;
	const visible = (selector: string) => `${query(selector)}?.checkVisibility()`;
	const shot = (name: string) =>
		browser.screenshot(join(process.env.PI_ROAM_SHOTS ?? tmpdir(), `steps-real-${name}.png`));
	const send = async (text: string, answer: string) => {
		await browser.type(composer, text);
		await browser.enter();
		await wait(`${query("[data-transcript]")}?.innerText.includes(${JSON.stringify(answer)})`);
		await wait(`${query(composer)}?.innerText.trim() === ""`);
	};
	const row = async (index: number) => {
		const { key, chat } = await browser.evaluate<{ key: string; chat: string }>(`(() => {
			const button = document.querySelectorAll('${activity}')[${index}];
			return { key: button.closest('[data-row-key]').dataset.rowKey, chat: button.closest('[data-transcript]').dataset.transcript };
		})()`);
		assert.ok(key && chat);
		return `[data-transcript=${JSON.stringify(chat)}] [data-row-key=${JSON.stringify(key)}]`;
	};
	const settleTarget = async (selector: string) => {
		await browser.evaluate(`${query(selector)}.scrollIntoView({block:'center'})`);
		await browser.settled(selector);
		await wait(`(async () => {
			const button = ${query(selector)};
			const top = button.getBoundingClientRect().top;
			await new Promise(resolve => setTimeout(resolve, 150));
			return button === ${query(selector)} && top === button.getBoundingClientRect().top;
		})()`);
	};
	const click = async (selector: string) => {
		await settleTarget(selector);
		await browser.click(selector);
	};
	const checkPosition = async (rowSelector: string, answer: string) => {
		const position = await browser.evaluate<{
			y: number;
			bottom: number;
			expanded: boolean;
			adjacent: boolean;
		}>(`(() => {
			const row = ${query(rowSelector)};
			const button = row.querySelector('${activity}');
			const mount = document.getElementById(button.getAttribute('aria-controls'));
			const next = [...row.closest('[data-transcript]').querySelectorAll('[data-transcript-answer="final"]')].find(e => e.innerText.includes(${JSON.stringify(answer)}));
			if (!next?.checkVisibility() || next.getBoundingClientRect().top >= innerHeight) throw Error('回答不可见');
			return { y: next.getBoundingClientRect().y, bottom: mount?.getBoundingClientRect().bottom ?? 0,
				expanded: button.getAttribute('aria-expanded') === 'true',
				adjacent: mount?.parentElement === row && mount.getBoundingClientRect().top >= button.getBoundingClientRect().bottom };
		})()`);
		if (position.expanded) {
			assert.ok(position.adjacent);
			assert.ok(position.bottom <= position.y);
		}
		return position.y;
	};
	const state = (recordNodes = false) =>
		browser.evaluate<{
			url: string;
			files: string | null;
			drafts: string[];
			sameFiles: boolean;
			sameEditors: boolean;
		}>(`(() => {
			const filePane = ${query(files)};
			const editors = [...document.querySelectorAll('${composer}')];
			if (${recordNodes}) window.stepsTestNodes = { filePane, editors };
			const original = window.stepsTestNodes;
			return {
				url: location.href, files: filePane?.checkVisibility() ? filePane.dataset.filesPath : null,
				drafts: editors.map(e => e.innerText.trim()),
				sameFiles: !!filePane && filePane === original.filePane,
				sameEditors: editors.length === original.editors.length && editors.every((editor, i) => editor === original.editors[i])
			};
		})()`);
	const sameState = async (expected: Awaited<ReturnType<typeof state>>) => {
		const actual = await state();
		assert.ok(actual.sameFiles, "Files 节点被替换");
		assert.ok(actual.sameEditors, "草稿编辑器节点被替换");
		assert.ok(actual.url === expected.url, "地址变化");
		assert.equal(actual.files, expected.files);
		assert.deepEqual(actual.drafts, expected.drafts);
	};
	const checkScript = async (selector: string) => {
		await wait(visible(`${selector} details[open] pre`));
		const result = await browser.evaluate<{
			input: string;
			output: string;
			wraps: boolean;
			summary: string;
		}>(`(() => {
			const detail = ${query(selector)}.querySelector('details');
			const [input, output] = detail.querySelectorAll('pre');
			return {input: input.innerText, output: output.innerText, summary: detail.querySelector('summary').innerText,
				wraps: input.scrollWidth <= input.clientWidth && input.getBoundingClientRect().height > 2 * parseFloat(getComputedStyle(input).lineHeight)};
		})()`);
		assert.equal(result.input, code);
		assert.match(result.output, /"inlineFixture":"real transcript"/);
		assert.doesNotMatch(result.summary, /const fixture|Script completed/);
		assert.ok(result.wraps, "长脚本应在面板内折行");
	};
	try {
		const pi = await server.host.root(async (c) => (await c.get(Things, {})).pi({}, c), ctx);
		const provider = await testModelProvider(server, { workspace: pi, by, script }, ctx);
		const { workspace } = await server.host.root(
			async (c) =>
				makeWorkspace(
					await c.get(Things, {}),
					SessionWorkspace,
					{
						workspace: pi,
						name: "步骤验收",
						input: {
							shared: false,
							model: { provider, model: ids.model("faux-1"), thinking: "off" },
							location: null,
						},
						by: { kind: "person", person: by.person },
					},
					c,
				),
			ctx,
		);
		await page.open(`/at/w/${workspace}/-/~side/pi.files.pane?app=pi.coding.app`);
		await wait(`${visible(composer)} && ${visible(files)}`);
		await send("运行一次本地工具，返回测试结果。", "Fixture completed.");
		await browser.type(composer, draft);
		await wait(`${query(composer)}.innerText.trim() === '${draft}'`);
		const first = await row(0);
		const button = `${first} ${activity}`;
		const mainPanel = `${first} ${panel}`;
		const original = await state(true);
		assert.ok(original.files);
		assert.deepEqual(original.drafts, [draft]);
		assert.equal(await browser.evaluate(`${query(button)}.getAttribute('aria-expanded')`), "false");
		assert.equal(await browser.evaluate(`!!${query(panel)}`), false);
		await wait(visible(`${first} + [data-row-key] [data-transcript-answer-foot]`));
		await browser.settled(button);
		const before = await checkPosition(first, "Fixture completed.");
		await shot("closed");
		await click(button);
		await checkScript(mainPanel);
		const after = await checkPosition(first, "Fixture completed.");
		assert.ok(after > before);
		await sameState(original);
		await shot("open");
		for (const layout of ["B", "C", "A"]) {
			await browser.evaluate(
				`(() => { const select = ${query(`${mainPanel} select`)}; select.value = '${layout}'; select.dispatchEvent(new Event('change', {bubbles:true})); })()`,
			);
			await wait(`${query(mainPanel)}.dataset.layout === '${layout}'`);
			await sameState(original);
		}
		await browser.click(button);
		await wait(`!${query(mainPanel)}`);
		const restored = await checkPosition(first, "Fixture completed.");
		assert.equal(restored, before);
		await sameState(original);
		console.log(`主会话回答 Y ${before} → ${after} → ${restored}`);
		await browser.evaluate(`${query(button)}.focus()`);
		await browser.enter();
		await checkScript(mainPanel);
		const space = { key: " ", code: "Space", windowsVirtualKeyCode: 32 };
		await browser.call("Input.dispatchKeyEvent", { type: "keyDown", ...space, text: " " });
		await browser.call("Input.dispatchKeyEvent", { type: "keyUp", ...space });
		await wait(`!${query(mainPanel)}`);
		await sameState(original);
		await browser.click(composer);
		await browser.enter();
		await wait(`${query("[data-transcript]")}.innerText.includes('Second completed.')`);
		const second = await row(1);
		await click(`${second} ${activity}`);
		const secondPanel = `${second} ${panel}`;
		await wait(visible(`${secondPanel} details[open] pre`));
		const failed = await browser.evaluate<string[]>(
			`[...${query(secondPanel)}.querySelectorAll('details')].map(e => e.innerText)`,
		);
		assert.equal(failed.length, 2);
		assert.match(failed[0]!, /two:first/);
		assert.match(failed[1]!, /失败/);
		assert.match(failed[1]!, /Script failed[\s\S]*Error: two:second/);
		assert.ok(failed[1]!.includes(failure));
		assert.doesNotMatch(failed.join(""), /inlineFixture/);
		await click(`${secondPanel} details:first-child summary`);
		assert.match(await browser.text(`${secondPanel} details:first-child pre + pre`), /two:first/);
		await settleTarget(`${second} ${activity}`);
		await browser.evaluate(`${query(`${second} ${activity}`)}.focus()`);
		await browser.enter();
		await wait(`!${query(secondPanel)}`);
		await send("在这里创建本机测试子会话", "Third completed.");
		await wait(visible("[data-subagent-card-open]"));
		await browser.click("[data-subagent-card-open]");
		await wait(
			`document.querySelectorAll('${activity}').length === 4 && document.querySelectorAll('${composer}').length === 2`,
		);
		const child = await row(3);
		const childPanel = `${child} ${panel}`;
		const childButton = `${child} ${activity}`;
		await wait(visible(`${child} + [data-row-key] [data-transcript-answer-foot]`));
		await browser.type(composer, draft);
		await browser.type(`[data-subagents-pane] ${composer}`, childDraft);
		const side = await state(true);
		assert.ok(await browser.evaluate(visible("[data-subagents-pane]")));
		assert.ok(side.sameFiles, "子对话打开后应保留 Files 节点");
		assert.deepEqual(side.drafts, [draft, childDraft]);
		assert.equal(await browser.evaluate(`!!${query(panel)}`), false);
		const childBefore = await checkPosition(child, "Fixture completed.");
		await browser.click(childButton);
		await checkScript(childPanel);
		const childAfter = await checkPosition(child, "Fixture completed.");
		assert.ok(childAfter > childBefore);
		await sameState(side);
		await shot("child");
		await click(button);
		await checkScript(mainPanel);
		assert.ok(await browser.evaluate(visible(childPanel)));
		await sameState(side);
		await click(button);
		await wait(`!${query(mainPanel)}`);
		assert.ok(await browser.evaluate(visible(childPanel)));
		await sameState(side);
		await browser.click(childButton);
		await wait(`!${query(childPanel)}`);
		const childRestored = await checkPosition(child, "Fixture completed.");
		assert.equal(childRestored, childBefore);
		await sameState(side);
		console.log(`子对话回答 Y ${childBefore} → ${childAfter} → ${childRestored}`);
		assert.equal(browser.errors.length, 0);
		assert.equal(server.errors.length, 0);
	} catch (error) {
		await shot("debug");
		throw error;
	} finally {
		await page.close(ctx);
	}
});
