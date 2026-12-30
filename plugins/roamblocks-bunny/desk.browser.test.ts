import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import { join } from "node:path";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { BROWSER_SKIP, type Browser, openPage, owner, TEST_MODEL_PROVIDER } from "@earendil-works/pi-roam/v1/testing";
import { botName, deskFixture, request, spaceName, taskTitle } from "./desk-fixture.ts";
import { plugin } from "./testing.ts";

const desk = '[aria-label="总管工作台"]';
const composer = "[data-composer] [contenteditable=true]";
const files = "[data-files-path]";
const transcript = "[data-transcript]";
const draft = "工作台切换时保留这份草稿";
const note = "同意核对第二份样本";
const title = "验收偏好";
const revised = "核对后附上样本编号";
const viewport = { width: 1500, height: 900, phone: false };
const query = (selector: string) => `document.querySelector(${JSON.stringify(selector)})`;

function controls(browser: Browser) {
	async function wait(expression: string) {
		const deadline = Date.now() + 10000;
		while (Date.now() < deadline) {
			if (await browser.evaluate<boolean>(`Boolean(${expression})`)) return;
			await new Promise((resolve) => setTimeout(resolve, 80));
		}
		assert.fail(`等待页面状态超时 ${expression}`);
	}
	const visible = (selector: string) => wait(`${query(selector)}?.checkVisibility()`);
	const contains = (selector: string, value: string) =>
		wait(`${query(selector)}?.innerText.includes(${JSON.stringify(value)})`);
	const ready = `${query(`${desk} header button`)}?.matches(':enabled')`;
	const target = "[data-desk-test-control]";
	// Wait for the workbench to finish updating before measuring the click target.
	async function click(name: string, selector = `${desk} button`) {
		const find = `[...document.querySelectorAll(${JSON.stringify(selector)})].find(e => e.checkVisibility() && !e.disabled && (e.getAttribute('aria-label') || e.innerText.trim()) === ${JSON.stringify(name)})`;
		const menu = selector === "[data-coding-add-item]";
		if (!menu) await wait(ready);
		await wait(find);
		await browser.evaluate(`(() => {
			${query(target)}?.removeAttribute('data-desk-test-control');
			${find}.setAttribute('data-desk-test-control', '');
		})()`);
		await browser.evaluate(`${query(target)}.scrollIntoView({block:'nearest'})`);
		await browser.settled(target);
		await browser.wait(`(async () => {
			const button = ${query(target)};
			const {x,y} = button.getBoundingClientRect();
			await new Promise(resolve => setTimeout(resolve, 100));
			const rect = button.getBoundingClientRect();
			return button.isConnected && !button.disabled && rect.x === x && rect.y === y;
		})()`);
		const toggle = await browser.evaluate<boolean>(`${query(target)}.hasAttribute('aria-pressed')`);
		await browser.click(target);
		if (toggle) {
			assert.equal(
				await browser.evaluate(`${query(target)}?.getAttribute('aria-pressed')`),
				"true",
				`未选中 ${name}`,
			);
		}
		if (name === "刷新") await wait(ready);
	}
	async function shot(name: string) {
		if (!process.env.PI_ROAM_SHOTS) return;
		await mkdir(process.env.PI_ROAM_SHOTS, { recursive: true });
		const path = join(process.env.PI_ROAM_SHOTS, `bunny-${process.pid}-${name}.png`);
		await browser.screenshot(path);
		console.log(`截图 ${path}`);
	}
	return { visible, contains, click, shot };
}

it(
	"总管工作台通过真实 worker 处理委托和记忆，切换布局时保留聊天草稿和 Files",
	{ skip: BROWSER_SKIP, timeout: 115000 },
	async () => {
		const page = await openPage(
			{
				plugins: [plugin, join(plugin, "../roamblocks-lead"), TEST_MODEL_PROVIDER],
				as: owner,
				viewport,
				colorScheme: "dark",
				leaveOut: ["ssh"],
			},
			ctx,
		);
		const { browser, server } = page;
		const { visible, contains, click, shot } = controls(browser);
		try {
			const { manager, bot, read, waitFor, delegate } = await deskFixture(server);
			assert.equal((await read()).enabled, false);
			await page.open(`/at/w/${manager.id}/-/~side/pi.files.pane?app=pi.coding.app`);
			await visible(composer);
			await visible(files);
			const path = await browser.evaluate<string>(`${query(files)}.dataset.filesPath`);
			assert.ok(path);
			await browser.click('[data-coding-add="g1"]');
			await click("总管工作台", "[data-coding-add-item]");
			await contains(desk, "尚未启用总管");
			await browser.type(composer, "开启总管并创建验收事项");
			await browser.enter();
			await manager.wait("已建立事项");
			await contains(transcript, "已建立事项");
			await click("刷新");
			await click("项目 BOT");
			const bots = `${desk} section[aria-label="项目 BOT"]`;
			await contains(`${desk} section[aria-label="其他会话"]`, botName);
			await click("设为 BOT", `${desk} section[aria-label="其他会话"] button`);
			await contains(bots, botName);
			const picker = `${bots} select[aria-label="为${botName}选择事项"]`;
			await visible(picker);
			assert.equal(await browser.evaluate(`${query(picker)}.options[1].text`), spaceName);
			await browser.evaluate(`(() => {
				const select = ${query(picker)};
				select.selectedIndex = 1;
				select.dispatchEvent(new Event('change', { bubbles: true }));
			})()`);
			await click("绑定事项", `${bots} button`);
			await waitFor((d) => d.spaces[0]?.sessions.includes(bot.id) === true, "项目 BOT 关联");
			await shot("bot");
			const id = await delegate();
			await contains(transcript, "已查单");
			await browser.type(composer, draft);
			await browser.wait(`${query(composer)}.innerText.trim() === ${JSON.stringify(draft)}`);
			const positions = () =>
				browser.evaluate<
					number[][]
				>(`[...${query(desk)}.querySelectorAll('nav button, fieldset button')].map(button => {
				const {x,y} = button.getBoundingClientRect();
				return [x,y];
			})`);
			const beforeRefresh = await positions();
			assert.equal(beforeRefresh.length, 7);
			await click("刷新");
			assert.deepEqual(await positions(), beforeRefresh, "刷新后标签与布局按钮发生位移");
			await click("审批中心");
			await contains(desk, request);
			await shot("pending");
			await browser.type(`${desk} textarea`, note);
			await click("批准");
			await click("取消");
			assert.equal((await read()).tasks[0]?.status, "waiting_approval");
			await click("批准");
			await click("确认批准");
			const saved = await waitFor((d) => d.tasks[0]?.status === "approved", "审批通过");
			assert.deepEqual(
				saved.events[id]?.map((e) => e.status),
				["queued", "dispatching", "running", "waiting_approval", "approved"],
			);
			assert.equal(saved.events[id]?.at(-1)?.data.person, page.as.person);
			assert.equal(saved.events[id]?.at(-1)?.data.note, note);
			await click("任务看板");
			await contains(desk, taskTitle);
			await browser.click(`${desk} details > summary`);
			await click("事件时间线 · 5 条", `${desk} summary`);
			await contains(desk, note);
			const decision = `${desk} ol li:last-child`;
			await contains(decision, note);
			await browser.evaluate(`${query(decision)}.scrollIntoView({block:'end'})`);
			await shot("approved");
			await click("个人记忆");
			await click("新增记忆");
			const notebook = "[data-notebook-layout]";
			await browser.type(`${notebook} input[required]`, title);
			await browser.type(`${notebook} textarea`, "附上核对结果");
			await click("保存记忆");
			await contains(notebook, "版本 1");
			await click("编辑");
			const text = `${notebook} textarea`;
			await browser.click(text);
			await browser.evaluate(`${query(text)}.select()`);
			await browser.call("Input.insertText", { text: revised });
			await click("保存记忆");
			await contains(notebook, "版本 2");
			const updated = await waitFor((d) => d.memories[0]?.revision === 2, "记忆更新");
			assert.equal(updated.memories[0]?.text, revised);
			const checkDraft = async () => {
				assert.equal(await browser.evaluate(`${query(composer)}.innerText.trim()`), draft);
				await contains(transcript, "已查单");
			};
			for (const layout of ["A 分组", "B 紧凑", "C 分栏"]) {
				await click(layout);
				await visible(`[data-notebook-layout="${layout[0]}"]`);
				await checkDraft();
				await shot(layout[0] ?? "layout");
				await click("任务看板");
				await contains(desk, taskTitle);
				await click("项目 BOT");
				await visible(`${desk} [data-layout="${layout[0]}"]`);
				await contains(bots, botName);
				await click("个人记忆");
				await visible(`[data-notebook-layout="${layout[0]}"]`);
				await checkDraft();
			}
			await browser.size({ ...viewport, width: 980 });
			await visible('[data-notebook-layout="C"]');
			const checkWidth = async () => {
				assert.ok(await browser.evaluate(`${query(desk)}.scrollWidth <= ${query(desk)}.clientWidth + 1`));
				await checkDraft();
			};
			await checkWidth();
			await shot("narrow");
			await click("任务看板");
			await contains(desk, taskTitle);
			await checkWidth();
			await shot("narrow-board");
			await click("项目 BOT");
			await contains(bots, botName);
			await checkWidth();
			await shot("narrow-bot");
			await browser.size(viewport);
			await visible(composer);
			await checkDraft();
			await browser.click('[data-pane-tab="side:pi.files.pane"]');
			await visible(files);
			assert.equal(await browser.evaluate(`${query(files)}.dataset.filesPath`), path);
			await checkDraft();
			await browser.call("Page.reload", {});
			await visible(files);
			await waitFor((d) => d.memories[0]?.text === revised, "刷新后读回");
			await contains(composer, draft);
			assert.equal(await browser.evaluate(`${query(files)}.dataset.filesPath`), path);
			await checkDraft();
			await shot("reloaded");
			await browser.click('[data-pane-tab="side:dev.roamblocks.bunny.desk"]');
			await click("个人记忆");
			await click("A 分组");
			await contains(notebook, revised);
			await contains(notebook, "版本 2");
			await click("项目 BOT");
			await contains(bots, botName);
			await contains(bots, spaceName);
			assert.equal(browser.errors.length, 0);
			assert.equal(server.errors.length, 0);
		} catch (error) {
			await shot("failure");
			throw error;
		} finally {
			await page.close(ctx);
		}
	},
);
