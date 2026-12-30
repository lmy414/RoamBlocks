// Synthetic private sessions only. No listener, worker, browser sign-in or model involved.
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { INPUT_ENTRY } from "@earendil-works/pi-roam/v1/harness";
import { ChatEntry } from "@earendil-works/pi-roam/v1/sessions";
import { checkedTarget, messagesOf } from "./isolated-chat.ts";

test("隔离会话只展示可见正文、工具状态和排队消息，过滤内部模型输入", () => {
	const text = (value: string) => ({ type: "text", text: value });
	const privatePart = text("hidden");
	const entry = {
		kind: INPUT_ENTRY,
		data: { author: { kind: "person" }, chat: { messages: 1 }, mentions: [{ blocks: 1 }] },
	};
	const content = [privatePart, privatePart, text("可见正文"), privatePart];
	const unknown = [
		"pi.things.reply",
		"pi.things.request-status",
		"pi.things.elevation-ended",
		"pi.user",
		"pi.compaction",
		"plugin.input",
	];
	const view = messagesOf({
		entries: [
			...unknown.map((kind) => ({ kind, model: [{ role: "user", content: [privatePart] }] })),
			{ kind: "plugin.answer", model: [{ role: "assistant", content: [privatePart] }] },
			{ kind: ChatEntry.kind, data: { author: { kind: "person" }, said: "聊天正文", sentAt: 9 } },
			{ ...entry, model: [{ role: "user", content }] },
			{
				...entry,
				data: { author: { kind: "service" } },
				model: [{ role: "user", content: [privatePart, privatePart] }],
			},
			{
				kind: "pi.assistant",
				model: [
					{
						role: "assistant",
						content: [
							text("答复"),
							{ type: "thinking", text: "hidden" },
							{ type: "toolCall", name: "read", id: "1" },
							{ type: "toolCall", name: "check", id: "2" },
						],
					},
				],
			},
			{
				kind: "pi.tool-result",
				model: [{ role: "toolResult", toolCallId: "1", content: [privatePart], isError: true }],
			},
		],
		docs: {
			"pi.live": {
				generation: { message: { role: "assistant", content: [text("正在答复")] } },
				run: {},
				tools: [
					{ callId: "1", status: "running", name: "read" },
					{ callId: "2", status: "running", name: "check" },
				],
				nestedTools: [{ callId: "2/1", status: "waiting", name: "wait" }],
			},
			"pi.inbox": {
				items: [
					{ entry, content, mode: "followUp" },
					{ entry, content, mode: "write" },
					{ entry: { kind: "pi.things.reply" }, content: [privatePart], mode: "steer" },
				],
			},
		},
	});
	assert.equal(view.busy, true);
	assert.deepEqual(
		view.messages.map((m) => m.text),
		[
			"聊天正文",
			"可见正文",
			"答复",
			"read · 失败",
			"check · 执行中",
			"正在答复",
			"wait · 等待中",
			"排队中 · 可见正文",
		],
	);
	assert.equal(view.messages[0].at, 9);
	assert.equal(JSON.stringify(view).includes("hidden"), false);
	assert.deepEqual(messagesOf({}), { messages: [], busy: false });
});

test("核对实例、项目位置、主会话与归档，每次从只读存储重新检查", (t) => {
	const repo = realpathSync(mkdtempSync(join(tmpdir(), "run-chat-")));
	const source = join(repo, "instance");
	const folder = join(repo, ".local", "worktrees", "sample");
	const target = {
		data: join(repo, "desk"),
		repo,
		address: "http://127.0.0.1:4141/at/w/11111111-2222-4333-8444-555555555555",
	};
	mkdirSync(join(source, "server"), { recursive: true });
	mkdirSync(folder, { recursive: true });
	const db = new DatabaseSync(join(source, "server", "store.sqlite"));
	t.after(() => {
		db.close();
		rmSync(repo, { recursive: true, force: true, maxRetries: 3 });
	});
	const workspaces = '"pi.things.store:pi.things.workspaces"';
	const agents = '"pi.sessions.store:pi.sessions.agents"';
	const conversations = '"pi.sessions.store:pi.sessions.conversations"';
	db.exec(`CREATE TABLE ${workspaces}(workspace TEXT,parent TEXT,kind TEXT,private INTEGER,archived INTEGER,madeAt INTEGER);
		CREATE TABLE ${agents}(session TEXT,agentThing TEXT,main TEXT,location TEXT,machine TEXT,seq INTEGER,incarnation TEXT);
		CREATE TABLE ${conversations}(agentThing TEXT,conversation TEXT,location TEXT,subagent INTEGER,archived INTEGER);
		INSERT INTO ${workspaces} VALUES('project',null,'pi.coding.project',0,0,1),
		('11111111-2222-4333-8444-555555555555','project','pi.sessions.session',1,0,2);`);
	const location = JSON.stringify({ folder, machine: "local" });
	db.prepare(`INSERT INTO ${agents} VALUES('11111111-2222-4333-8444-555555555555','agent','1',?,'local',0,'')`).run(
		location,
	);
	const check = () => checkedTarget(target, source);
	const initial = check();
	db.prepare(`INSERT INTO ${conversations} VALUES('agent','1',?,0,0)`).run(location);
	db.exec(`UPDATE ${agents} SET seq=1, incarnation='worker'`);
	assert.deepEqual(check(), initial);
	assert.throws(() => checkedTarget({ ...target, data: source }, source));
	assert.throws(() => checkedTarget({ ...target, repo: target.data }, source));
	assert.throws(() => checkedTarget({ ...target, address: target.address.replace("11111111", "22222222") }, source));
	assert.notEqual(
		checkedTarget({ ...target, address: target.address.replace("4141", "4242") }, source).revision,
		initial.revision,
	);
	for (const sql of [
		`UPDATE ${workspaces} SET private=0`,
		`UPDATE ${workspaces} SET archived=1 WHERE workspace='project'`,
		`UPDATE ${workspaces} SET archived=1 WHERE parent='project'`,
		`UPDATE ${workspaces} SET kind='other' WHERE workspace='project'`,
		`UPDATE ${conversations} SET subagent=1`,
		`UPDATE ${conversations} SET archived=1`,
		`UPDATE ${conversations} SET location='{}'`,
		`UPDATE ${agents} SET machine='other'`,
		`UPDATE ${agents} SET main='2'`,
		`DELETE FROM ${conversations}`,
	]) {
		db.exec("BEGIN");
		db.exec(sql);
		db.exec("COMMIT");
		assert.throws(check);
		if (sql.startsWith("DELETE")) break;
		db.exec(`UPDATE ${workspaces} SET private=(parent IS NOT NULL), archived=0, kind=CASE WHEN parent IS NULL THEN 'pi.coding.project' ELSE 'pi.sessions.session' END;
			UPDATE ${agents} SET main='1', machine='local';`);
		db.prepare(`UPDATE ${conversations} SET subagent=0, archived=0, location=?`).run(location);
		assert.deepEqual(check(), initial);
	}
});
