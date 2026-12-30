import assert from "node:assert/strict";
import { it } from "node:test";
import { Message } from "@earendil-works/elanor-react";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/pi-roam/v1";
import { ids } from "@earendil-works/pi-roam/v1/testing";
import { pageStandIns } from "@earendil-works/pi-roam/v1/testing/page";
import {
	type OpenConversation,
	OpenConversationProvider,
	SenderLine,
	type SenderLineProps,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { waitFor } from "@testing-library/dom";
import { toneClass } from "../shared/index.ts";
import web from "./web.tsx";

const conversation = ids.conversation("7");
const longName = "长名称".repeat(32);
const senders: SenderLineProps["sender"][] = [
	{ kind: "person", name: "小林" },
	{ kind: "person", name: undefined },
	{ kind: "agent", title: undefined },
	{ kind: "agent", title: "助手" },
	{ kind: "plugin", name: "通知" },
	{ kind: "subagent", name: longName, conversation },
	{ kind: "subagent", name: "甲", conversation, outcome: "answered" },
	{ kind: "subagent", name: "乙", conversation, outcome: "failed" },
	{ kind: "subagent", name: "丙", conversation, outcome: "stopped" },
];

function Senders({ open }: { open?: OpenConversation }) {
	return (
		<OpenConversationProvider value={open}>
			{senders.map((sender) => (
				<Message.Root key={sender.kind === "agent" ? (sender.title ?? "agent") : (sender.name ?? "person")}>
					<Message.Bubble>
						<SenderLine sender={sender} />
					</Message.Bubble>
				</Message.Root>
			))}
			<input aria-label="草稿" defaultValue="未发送" />
		</OpenConversationProvider>
	);
}

it("SenderLine 只在有入口时打开真实会话，工作消息不推断回报结果", { timeout: 30000 }, async (t) => {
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
		const open = t.mock.fn<OpenConversation>();
		page.render(<Senders open={open} />);
		const sender = "[data-rb-sender]";
		const entry = "[data-transcript-sender-open]";
		const outcome = "[data-rb-sender-outcome]";
		await waitFor(
			() => {
				assert.equal(document.querySelectorAll(sender).length, senders.length);
				assert.equal(document.querySelectorAll(entry).length, 4);
				assert.equal(document.querySelectorAll(outcome).length, 3);
			},
			{ timeout: 2500 },
		);
		const lines = Array.from(document.querySelectorAll<HTMLElement>(sender));
		assert.deepEqual(
			lines.map((line) => line.dataset.transcriptSender),
			senders.map((item) => item.kind),
		);
		assert.equal(lines[1].textContent, "某人");
		assert.equal(lines[2].textContent, "代理");
		assert.equal(lines[3].textContent, "助手");
		assert.equal(lines[4].textContent, "通知");
		assert.equal(lines[5].textContent, longName);
		assert.equal(Boolean(lines[5].querySelector(outcome)), false);
		assert.equal(
			lines.every(
				(line) => line.closest("article")?.getAttribute("aria-labelledby") === line.id && Boolean(line.id),
			),
			true,
		);
		assert.equal(
			lines.slice(0, 5).some((line) => Boolean(line.querySelector("button"))),
			false,
		);
		assert.equal(
			lines.slice(2).every((line) => Boolean(line.querySelector("svg"))),
			true,
		);
		const status = Array.from(document.querySelectorAll<HTMLElement>(outcome));
		assert.deepEqual(
			status.map((node) => node.dataset.rbSenderOutcome),
			["answered", "failed", "stopped"],
		);
		assert.deepEqual(
			status.map((node) => node.textContent),
			["已回答", "失败", "已停止"],
		);
		assert.equal(
			toneClass("badge")
				.split(/\s+/)
				.every((name) => status[0].classList.contains(name)),
			true,
		);
		const button = page.screen.getByRole("button", { name: "打开 乙 · 失败 的会话" });
		assert.equal(button.getAttribute("data-transcript-sender-open"), conversation);
		assert.equal(
			toneClass("btn")
				.split(/\s+/)
				.every((name) => button.classList.contains(name)),
			true,
		);
		const field = page.screen.getByRole<HTMLInputElement>("textbox", { name: "草稿" });
		await page.user.click(field);
		assert.equal(open.mock.callCount(), 0);
		await page.user.click(button);
		assert.equal(open.mock.calls[0]?.arguments[0], conversation);
		assert.equal(document.activeElement === field, true);
		assert.equal(field.value, "未发送");
		button.focus();
		await page.user.keyboard("{Enter}");
		assert.equal(open.mock.callCount(), 2);
		assert.equal(open.mock.calls[1]?.arguments[0], conversation);
		page.behavior.setLanguage("en");
		await waitFor(
			() => {
				assert.equal(lines[1].textContent, "Someone");
				assert.equal(lines[2].textContent, "Agent");
				assert.equal(Boolean(page.screen.queryByRole("button", { name: "Open 甲 · answered" })), true);
				assert.equal(Boolean(page.screen.queryByRole("button", { name: "Open 丙 · stopped" })), true);
			},
			{ timeout: 2500 },
		);
		page.render(<Senders />);
		await waitFor(
			() => {
				assert.equal(document.querySelectorAll(entry).length, 0);
				assert.equal(document.querySelectorAll(outcome).length, 3);
				assert.equal(document.querySelectorAll(sender).length, senders.length);
			},
			{ timeout: 2500 },
		);
		assert.equal(open.mock.callCount(), 2);
		assert.equal(document.querySelectorAll("[data-transcript-sender] button").length, 0);
	} finally {
		await page.close(ctx);
	}
	assert.equal(document.querySelectorAll("[data-rb-sender], [data-transcript-sender-open]").length, 0);
});
