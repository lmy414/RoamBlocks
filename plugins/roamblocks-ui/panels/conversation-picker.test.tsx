import assert from "node:assert/strict";
import { it } from "node:test";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import { componentOf } from "@earendil-works/pi-roam/v1/web";
import { ConversationPicker, type ConversationPickerProps, type PaneConversations } from "@earendil-works/pi-roam/v1/web/sessions";
import { waitFor } from "@testing-library/dom";
import { useState } from "react";
import { PickerView } from "./conversation-picker.tsx";

const session = ids.session("11111111-1111-7111-8111-111111111111");
const main = ids.conversation("1");
const child = ids.conversation("2");
const other = ids.conversation("3");
const primary = { kind: "main", conversation: main } as const;
const first = { kind: "subagent", conversation: child, name: "Editor" } as const;
const second = { kind: "subagent", conversation: other, name: "Reviewer" } as const;
const ready: PaneConversations = { kind: "ready", conversations: [primary, second, first] };

function setup(language = "en") {
	return pageStandIns({
		tree: { workspace: ids.workspace("pi"), kind: ids.kind("pi.things.pi"), name: "Pi" },
		builtIns: ["things"],
		language,
		components: [componentOf(ConversationPicker, Fixture, { replaces: true })],
	}, ctx);
}

// 用同一 token 注入可变化的列表，回调只模拟面板持有的选择。
function Fixture(props: ConversationPickerProps) {
	const [listed, update] = useState<PaneConversations>(ready);
	return <>
		<PickerView {...props} listed={listed} />
		<button type="button" onClick={() => update({kind: "ready", conversations: [primary, second, {...first, name: "Renamed"}]})}>重命名</button>
		<button type="button" onClick={() => update({kind: "ready", conversations: [primary]})}>归档</button>
		<button type="button" onClick={() => update({kind: "unavailable", why: undefined})}>收回权限</button>
	</>;
}

function Pane({ kind, initial, calls }: {kind: "files" | "changes"; initial: typeof main; calls: string[]}) {
	const [value, setValue] = useState(initial);
	return <section data-coding-view={kind === "files" ? "side:pi.files.pane" : "side:pi.vcs.changes"}>
		<ConversationPicker session={session} value={value} onPick={(next) => {
			calls.push(`${kind}:${next}`);
			setValue(next);
		}} />
	</section>;
}

function trigger(kind: "files" | "changes") {
	const panel = kind === "files" ? "side:pi.files.pane" : "side:pi.vcs.changes";
	const button = document.querySelector<HTMLElement>(`[data-coding-view="${panel}"] [data-pane-conversation]`);
	if (!button) assert.fail("缺少会话选择器");
	return button;
}

it("文件和更改独立选择，键盘移动只改变焦点，Esc 回焦且不切换", async () => {
	const page = await setup();
	const calls: string[] = [];
	try {
		page.render(<>
			<Pane kind="files" initial={child} calls={calls} />
			<Pane kind="changes" initial={main} calls={calls} />
		</>);
		const { screen, user } = page;
		await screen.findByText("Editor");
		assert.equal(trigger("files").getAttribute("data-pane-conversation"), child);
		assert.equal(trigger("changes").getAttribute("data-pane-conversation"), main);
		await user.click(trigger("files"));
		await screen.findByRole("listbox");
		assert.deepEqual(Array.from(document.querySelectorAll("[data-pane-conversation-item]"), (node) => node.getAttribute("data-pane-conversation-item")), [main, other, child]);
		assert.equal(document.querySelector('[role="option"][aria-selected="true"]')?.textContent, "Editor");
		await waitFor(() => assert.equal(document.activeElement?.getAttribute("data-pane-conversation-item"), child));
		await user.keyboard("{Home}{ArrowDown}");
		assert.equal(document.activeElement?.getAttribute("data-pane-conversation-item"), other);
		await user.keyboard("{Escape}");
		await waitFor(() => assert.equal(document.activeElement?.getAttribute("data-pane-conversation"), child));
		assert.equal(calls.length, 0);
		await user.click(trigger("changes"));
		await screen.findByRole("listbox");
		await waitFor(() => assert.equal(document.activeElement?.getAttribute("data-pane-conversation-item"), main));
		await user.keyboard("{End}{Enter}");
		await waitFor(() => assert.equal(trigger("changes").getAttribute("data-pane-conversation"), child));
		assert.deepEqual(calls, ["changes:2"]);
		assert.equal(trigger("files").getAttribute("data-pane-conversation"), child);
		await user.click(trigger("files"));
		await user.click(await screen.findByRole("option", {name: "Reviewer"}));
		assert.deepEqual(calls, ["changes:2", "files:3"]);
		assert.equal(trigger("changes").getAttribute("data-pane-conversation"), child);
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll("[data-rb-pane-popup], [data-pane-conversation]").length, 0);
});

it("重命名和归档保留当前值，切回唯一主项后隐藏入口，权限收回关闭弹层", async () => {
	const page = await setup("zh-Hans");
	const calls: string[] = [];
	try {
		page.render(<Pane kind="files" initial={child} calls={calls} />);
		const { screen, user } = page;
		const click = async (name: string) => user.click(await screen.findByRole("button", {name}));
		await click("重命名");
		await screen.findByText("Renamed");
		await click("归档");
		assert.equal(trigger("files").textContent, child);
		assert.equal(calls.length, 0);
		await user.click(trigger("files"));
		await user.click(await screen.findByRole("option", {name: "主会话"}));
		await waitFor(() => assert.equal(document.querySelectorAll("[data-pane-conversation]").length, 0));
		assert.deepEqual(calls, ["files:1"]);
		page.render(<Pane key="new" kind="files" initial={child} calls={calls} />);
		await screen.findByText("Editor");
		await user.click(trigger("files"));
		await screen.findByRole("listbox");
		await click("收回权限");
		await waitFor(() => assert.equal(document.querySelectorAll("[data-pane-conversation], [data-rb-pane-popup]").length, 0));
		assert.deepEqual(calls, ["files:1"]);
	} finally {
		await page.close(ctx);
	}
});

it("粗指针与窄屏回退原生选择，恢复桌面后沿用当前项", async () => {
	const page = await setup();
	const calls: string[] = [];
	try {
		page.render(<Pane kind="changes" initial={main} calls={calls} />);
		await page.screen.findByText("Main conversation");
		page.behavior.setViewport({width: 1200, height: 900, phone: true});
		const select = await page.screen.findByRole("combobox", {name: "Conversation"});
		assert.equal(select.getAttribute("data-rb-pane-picker"), "native");
		await page.user.selectOptions(select, child);
		assert.deepEqual(calls, ["changes:2"]);
		page.behavior.setViewport({width: 390, height: 844, phone: false});
		await waitFor(() => assert.equal(trigger("changes").getAttribute("data-rb-pane-picker"), "native"));
		page.behavior.setViewport({width: 1280, height: 900, phone: false});
		await waitFor(() => assert.equal(trigger("changes").getAttribute("data-rb-pane-picker"), "tone"));
		assert.equal(trigger("changes").getAttribute("data-pane-conversation"), child);
	} finally {
		await page.close(ctx);
	}
});
