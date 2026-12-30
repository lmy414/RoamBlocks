import assert from "node:assert/strict";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx, sessionOf } from "@earendil-works/pi-roam/v1";
import { makeWorkspace, Things } from "@earendil-works/pi-roam/v1/server";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	type Browser,
	ids,
	openPage,
	owner,
	TEST_MODEL_PROVIDER,
	type TestServer,
	testModelProvider,
} from "@earendil-works/pi-roam/v1/testing";

const search = 'input[aria-label="搜索示例 BOT"]';
const group = '[aria-label="列表布局"]';
const list = '[aria-label="示例 BOT 列表"]';
const rows = `${list} li button`;
const query = (selector: string) => `document.querySelector(${JSON.stringify(selector)})`;

async function createSession(server: TestServer) {
	const by = await owner(server, ctx);
	const home = await server.host.root(async (c) => (await c.get(Things, {})).pi({}, c), ctx);
	const provider = await testModelProvider(server, { workspace: home, by, script: [] }, ctx);
	const { workspace } = await server.host.root(
		async (c) =>
			makeWorkspace(
				await c.get(Things, {}),
				SessionWorkspace,
				{
					workspace: home,
					name: "Tone UI 验收",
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
	return sessionOf(workspace);
}

async function openPreview(browser: Browser) {
	await browser.click('[data-coding-add="g1"]');
	const menu = `[...document.querySelectorAll('[data-coding-add-item]')].find(e => e.innerText.trim() === 'Tone UI 预览')`;
	await browser.wait(menu);
	await browser.evaluate(`${menu}.setAttribute('data-tone-test-menu', '')`);
	await browser.click("[data-tone-test-menu]");
	await browser.settled(search);
	await browser.wait(`document.querySelectorAll(${JSON.stringify(rows)}).length === 4`);
}

function style(browser: Browser, selector: string, property: string) {
	return browser.evaluate<string>(
		`getComputedStyle(${query(selector)}).getPropertyValue(${JSON.stringify(property)}).trim()`,
	);
}

async function checkStyles(browser: Browser) {
	const button = `${group} button`;
	const badge = 'output[aria-label="匹配数量"] span';
	const avatar = `${rows} [aria-hidden] > span`;
	assert.equal(await style(browser, button, "display"), "flex");
	assert.equal(await style(browser, button, "justify-content"), "center");
	assert.equal(await style(browser, button, "cursor"), "pointer");
	assert.equal(await style(browser, badge, "font-variant-numeric"), "tabular-nums");
	assert.equal(await style(browser, avatar, "user-select"), "none");
	assert.ok(Number.parseFloat(await style(browser, search, "min-height")) > 0);
	assert.ok(Number.parseFloat(await style(browser, search, "border-radius")) > 0);
	assert.ok(await style(browser, search, "--tone-control-h"));
	assert.equal(await style(browser, "body", "--tone-control-h"), "");
	assert.equal(
		await browser.evaluate(`(() => {
		const probe = document.createElement('div');
		probe.innerHTML = '<button>外部按钮</button><input type="search"><span>外部文字</span>';
		document.body.append(probe);
		try {
			return [...probe.children].every(e => {
				const css = getComputedStyle(e);
				return !css.getPropertyValue('--tone-control-h') && css.display !== 'inline-flex' && css.fontVariantNumeric !== 'tabular-nums';
			});
		} finally { probe.remove(); }
	})()`),
		true,
		"宿主原生控件出现 Tone 样式",
	);
}

// 只截预览面板，排除宿主窗口中的账户名称和其他内容。
async function screenshot(browser: Browser, name: string) {
	if (!process.env.TONE_UI_SHOTS) return;
	const clip = await browser.evaluate(`(() => {
		const { x, y, width, height } = ${query(search)}.parentElement.getBoundingClientRect();
		return { x, y, width, height, scale: 1 };
	})()`);
	const { data } = (await browser.call("Page.captureScreenshot", { format: "png", clip })) as { data: string };
	const path = join(process.env.TONE_UI_SHOTS, `tone-${process.pid}-${name}.png`);
	await writeFile(path, Buffer.from(data, "base64"));
	console.log(`截图 ${path}`);
}

async function checkLayouts(browser: Browser, scheme?: string) {
	const height = () => browser.evaluate<number>(`${query(rows)}.getBoundingClientRect().height`);
	const standard = await height();
	for (const [index, name] of ["A", "B", "C"].entries()) {
		const control = `${group} button:nth-child(${index + 1})`;
		await browser.click(control);
		await browser.wait(`${query(control)}.getAttribute('aria-pressed') === 'true'`);
		await browser.settled(control);
		assert.equal(await browser.evaluate(`${query(control)}.innerText.startsWith('${name}')`), true);
		assert.equal(await browser.evaluate(`${query(rows)}.firstElementChild.checkVisibility()`), name !== "B");
		if (name === "B") assert.ok((await height()) < standard);
		assert.equal(
			await browser.evaluate(`(() => {
			const row = ${query(rows)};
			return row.lastElementChild.getBoundingClientRect().top >= row.children[1].getBoundingClientRect().bottom;
		})()`),
			name === "C",
		);
		if (scheme) await screenshot(browser, `${scheme}-${name}`);
		assert.equal(
			await browser.evaluate(`(() => {
			const panel = ${query(search)}.parentElement;
			const rect = panel.getBoundingClientRect();
			return panel.scrollWidth <= panel.clientWidth && rect.right <= innerWidth && rect.left >= 0;
		})()`),
			true,
			`${name} 布局超出可视区`,
		);
	}
}

async function checkSearch(browser: Browser) {
	await browser.type(search, "青禾");
	await browser.wait(
		`document.querySelectorAll(${JSON.stringify(rows)}).length === 1 && ${query(rows)}.innerText.includes('青禾')`,
	);
	for (let i = 0; i < 4; i++) {
		for (const type of ["keyDown", "keyUp"]) {
			await browser.call("Input.dispatchKeyEvent", { type, key: "Tab", code: "Tab", windowsVirtualKeyCode: 9 });
		}
	}
	assert.equal(
		await browser.evaluate(
			`document.activeElement === ${query(rows)} && document.activeElement.matches(':focus-visible')`,
		),
		true,
	);
	await browser.enter();
	await browser.wait(`${query(rows)}.getAttribute('aria-pressed') === 'true'`);
	await browser.click(search);
	await browser.escape();
	await browser.wait(`document.querySelectorAll(${JSON.stringify(rows)}).length === 4`);
	await browser.type(search, "待确认");
	await browser.wait(`${query(rows)}.innerText.includes('白鹭')`);
	await browser.call("Input.insertText", { text: "无" });
	await browser.wait(`document.body.innerText.includes('没有匹配的示例 BOT')`);
	await browser.escape();
	await browser.wait(`${query(`${rows}[aria-pressed=true]`)}?.innerText.includes('青禾')`);
}

it("Layout C 在真实 Coding 侧栏中加载共享 Tone UI 组件", async () => {
	let lightInk = "";
	for (const colorScheme of ["light", "dark"] as const) {
		const page = await openPage(
			{
				plugins: [join(import.meta.dirname, ".."), TEST_MODEL_PROVIDER],
				as: owner,
				viewport: { width: 1500, height: 900, phone: false },
				colorScheme,
				leaveOut: ["ssh"],
			},
			ctx,
		);
		const { browser, server } = page;
		try {
			const id = await createSession(server);
			await page.open(`/at/w/${id}/-/~side/pi.files.pane?app=pi.coding.app`);
			await openPreview(browser);
			await checkStyles(browser);
			const ink = await style(browser, search, "color");
			if (colorScheme === "light") lightInk = ink;
			else assert.notEqual(ink, lightInk, "明暗模式的搜索框文字颜色应有差异");
			await checkLayouts(browser, colorScheme);
			await checkSearch(browser);
			await browser.size({ width: 390, height: 844, phone: true });
			await browser.wait("innerWidth === 390");
			await browser.settled(search);
			await checkLayouts(browser);
		} finally {
			await page.close(ctx);
		}
		assert.equal(browser.errors.length, 0, browser.errors[0]?.slice(0, 500));
		assert.equal(server.pageErrors.length, 0, server.pageErrors[0]?.slice(0, 500));
		assert.equal(server.errors.length, 0, "隔离 Pi 报错");
	}
});
