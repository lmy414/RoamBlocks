import assert from "node:assert/strict";
import { it } from "node:test";
import {
	BACKGROUND_CONTEXT as background,
	idOf,
	type PersonId,
	type PiRoamPrincipal,
	type SessionId,
	ThingsList,
	until,
	uuidv7,
	Workspace,
	withAbortSignal,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { AgentKind } from "@earendil-works/pi-roam/v1/sessions";
import {
	ids,
	owner,
	person,
	TEST_MODEL_PROVIDER,
	type TestServer,
	testHarness,
	testServer,
	thingsStore,
} from "@earendil-works/pi-roam/v1/testing";
import { SessionSettings } from "@earendil-works/pi-roam/v1/worker/harness";
import { type Assignment, type Command, Manager, ManagerWorker, type Memory } from "./contract.ts";
import { call, connect, plugin, session } from "./testing.ts";

async function page(server: TestServer, sessionId: SessionId, caller: PiRoamPrincipal) {
	const client = await server.client(caller, background);
	const params = { session: sessionId };
	return {
		read: () => client.root(async (ctx) => (await ctx.get(Manager, params)).read({}, ctx), background),
		run: (command: Command, signal?: AbortSignal) =>
			client.root(
				async (ctx) => (await ctx.get(Manager, params)).run(command, ctx),
				signal ? withAbortSignal(signal, background) : background,
			),
		privateRun: (person: PersonId, command: Command) =>
			client.root(async (ctx) => (await ctx.get(ManagerWorker, params)).run({ person, command }, ctx), background),
	};
}

const empty = { enabled: false, spaces: [], tasks: [], memories: [], events: {}, trees: [] };
const space = { kind: "space", name: "隔离事项", requestId: "space-1" } as const;
const capture = { kind: "capture", enabled: true } as const;
const unavailable = { available: false, enabled: false, candidates: [] };
const inactive = { available: true, enabled: false, candidates: [] };
const reply = `
 const {entries}=await tools.pi__context__tools__read({mode:"range",from:1,limit:50});
 const letter=entries.find(entry=>entry.role==="user" && entry.author?.startsWith("session "));
 const source=letter.text.split(" ")[1].split("，")[0];
 const header=letter.text.match(/RB-BUNNY\\/1 ([a-f0-9-]+) (\\d+) reported/);
 return await tools.pi__agent_to_agent__messages__send({
   session:source,message:"RB-BUNNY/1 "+header[1]+" "+header[2]+" waiting_approval\\n请核准下一轮"
 });
`;

it("站长页面和主对话共用账本，隔离身份、会话、停用状态和审批轮次", async () => {
	let server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	try {
		const by = await owner(server, background);
		const peer = await session(server, "隔离执行者", [call(reply), "待批准"], true);
		const agent = await session(server, "隔离总管", [
			call("return tools.rb__bunny__enable({})"),
			"启用",
			call(`
			 const [space]=await tools.rb__bunny__space_list({});
			 return tools.rb__bunny__assignment_create({
			   space:space.id,target:space.sessions[0],title:"核对",userWords:"测试",content:"核对样本",
			   doneWhen:["回报"],requestId:"task-1"
			 });
			`),
			"派单",
			call("return tools.rb__bunny__assignment_list({})"),
			"查询",
			call("return tools.rb__bunny__memory_list({})"),
			"查询记忆",
			call("return tools.rb__bunny__memory_list({})"),
			"候选隔离",
			call("return tools.rb__bunny__disable({})"),
			"停用",
			call("return tools.rb__bunny__enable({})"),
			"重开",
		]);
		let manager = await page(server, agent.id, by);
		assert.deepEqual(await manager.read(), empty);
		await assert.rejects(manager.run(space));
		await agent.send("开启总管");
		await agent.wait("启用");
		await assert.rejects(manager.run(space, AbortSignal.abort()));
		assert.deepEqual((await manager.read()).spaces, []);
		await manager.run(space);
		await manager.run(space);
		const { spaces } = await manager.read();
		assert.equal(spaces.length, 1);
		const link = { kind: "link", id: spaces[0]!.id, session: peer.id, remove: false } as const;
		await assert.rejects(manager.run({ ...link, session: agent.id }));
		await assert.rejects(manager.run({ ...link, session: "fake-session" }));
		await manager.run(link);
		assert.deepEqual((await manager.read()).spaces[0]?.sessions, [peer.id]);
		const other = await page(server, peer.id, by);
		assert.deepEqual(await other.read(), empty);
		await assert.rejects(other.run(space));
		await manager.run({
			kind: "remember",
			title: "测试偏好",
			text: "使用中文",
			tags: [],
			pinned: true,
			requestId: "memo-1",
		});
		await agent.send("核对样本");
		const task = await agent.wait<Assignment>("派单");
		assert.equal(task.target, peer.id);
		await peer.wait("待批准");
		const [waiting] = await agent.wait<Assignment[]>("查询");
		assert.equal(waiting?.status, "waiting_approval");
		await agent.send("读回记忆");
		assert.deepEqual(await agent.wait<Memory[]>("查询记忆"), (await manager.read()).memories);
		assert.deepEqual((await manager.read()).capture, inactive);
		await assert.rejects(manager.run({ ...capture, person: "伪造身份" } as Command));
		await manager.run(capture);
		await agent.send("我喜欢用中文写注释");
		assert.deepEqual(await agent.wait<Memory[]>("候选隔离"), (await manager.read()).memories);
		const pending = (await manager.read()).capture!;
		assert.equal(pending.candidates.length, 1);
		assert.match(pending.candidates[0]!.text, /中文写注释/);
		const decide = { kind: "decide", id: task.id, round: task.round, approve: true, note: "确认" } as const;
		const guest = await person(server, { name: "测试访客", in: [agent.id], role: "admin" }, background);
		for (const caller of [guest, { kind: "worker", session: agent.id } as const]) {
			const denied = await page(server, agent.id, caller);
			await assert.rejects(denied.read());
			await assert.rejects(denied.run(decide));
			await assert.rejects(denied.run(capture));
			await assert.rejects(denied.privateRun(by.person, capture));
			await assert.rejects(denied.privateRun(by.person, decide));
		}
		assert.deepEqual((await manager.read()).capture, unavailable);
		await assert.rejects(manager.run(capture));
		await assert.rejects(manager.run({ kind: "discardCandidate", id: pending.candidates[0]!.id }));
		await assert.rejects(manager.privateRun(by.person, decide));
		await assert.rejects(manager.run({ ...decide, round: task.round + 1 }));
		await assert.rejects(manager.run({ ...decide, person: guest.person } as Command));
		assert.equal((await manager.read()).tasks[0]?.status, "waiting_approval");
		await manager.run(decide);
		await assert.rejects(manager.run(decide));
		const saved = await manager.read();
		assert.equal(saved.tasks[0]?.status, "approved");
		assert.equal(saved.events[task.id]?.at(-1)?.data.person, by.person);
		assert.equal(saved.memories[0]?.text, "使用中文");
		server = await server.restart(background);
		manager = await page(server, agent.id, await owner(server, background));
		assert.deepEqual(await manager.read(), saved);
		const reopened = await connect(server, agent.id);
		await reopened.send("关闭总管");
		await reopened.wait("停用");
		assert.deepEqual(await manager.read(), empty);
		await assert.rejects(manager.run({ ...link, remove: true }));
		await assert.rejects(manager.run(capture));
		await reopened.send("再开总管");
		await reopened.wait("重开");
		assert.deepEqual(await manager.read(), saved);
		const original = saved.memories[0]!;
		const edit: Command = {
			kind: "edit",
			id: original.id,
			revision: original.revision,
			title: original.title,
			text: "使用简体中文",
			tags: ["语言"],
			pinned: true,
		};
		await manager.run(edit);
		await assert.rejects(manager.run(edit));
		await manager.run({
			kind: "remember",
			title: "测试记录",
			text: "全局",
			tags: [],
			pinned: false,
			requestId: "memo-2",
		});
		const { memories } = await manager.read();
		assert.equal(memories.length, 2);
		await manager.run({
			kind: "merge",
			title: "归并",
			text: "使用简体中文",
			tags: ["语言"],
			requestId: "merge-1",
			ids: memories.map((memory) => memory.id),
			revisions: memories.map((memory) => memory.revision),
		});
		const merged = (await manager.read()).memories;
		assert.equal(merged.length, 1);
		assert.equal(merged[0]?.title, "归并");
		await manager.run({ kind: "forget", id: merged[0]!.id, revision: merged[0]!.revision });
		assert.deepEqual((await manager.read()).memories, []);

		const things = await thingsStore(server.host, background);
		const remove = { ...link, remove: true };
		await things.setArchived({ workspace: peer.id, parent: things.pi, archived: true }, background);
		await assert.rejects(manager.run(remove));
		await things.removeWorkspace({ workspace: peer.id, parent: things.pi }, background);
		await assert.rejects(manager.run(link));
		await assert.rejects(manager.run({ ...remove, session: "fake-session" }));
		await manager.run(remove);
		assert.deepEqual((await manager.read()).spaces[0]?.sessions, []);
		await assert.rejects(manager.run(remove));
	} finally {
		await server.close(background);
	}
});

it("独享主对话只提取新输入，候选逐条确认，切换主对话和停用隔离授权", async () => {
	const server = await testServer({ plugins: [plugin, TEST_MODEL_PROVIDER], leaveOut: ["ssh"] }, background);
	const ctx = withAbortSignal(AbortSignal.timeout(60000), background);
	try {
		const harness = await testHarness(server, { plugins: [plugin], settings: "agent thing" }, ctx);
		try {
			const by = await owner(server, ctx);
			const client = await server.client(by, ctx);
			// testHarness keeps its own worker in process. The server's session route starts a different worker.
			const manager = {
				read: () =>
					harness.host.root(
						async (c) => {
							const worker = await c.get(ManagerWorker, { session: harness.session });
							return worker.read({ person: by.person }, c);
						},
						ctx,
						{ principal: { kind: "server" } },
					),
				run: (command: Command, signal?: AbortSignal) =>
					harness.host.root(
						async (c) => {
							const worker = await c.get(ManagerWorker, { session: harness.session });
							return worker.run({ person: by.person, command }, c);
						},
						signal ? withAbortSignal(signal, ctx) : ctx,
						{ principal: { kind: "server" } },
					),
			};
			const share = (privateSession: boolean) =>
				client.root(async (c) => {
					const here = await c.get(Workspace, { workspace: harness.workspace });
					await withTicks(here, "share")!.setPrivate({ private: privateSession }, c);
				}, ctx);
			await share(true);
			const toolOutput = () => JSON.parse(harness.results().at(-1)!.text.split("\nOutput:\n").at(-1)!);
			const ask = async (text: string, code?: string) => {
				const response = {
					role: "assistant",
					api: "faux",
					provider: "faux",
					model: "faux-1",
					timestamp: Date.now(),
					usage: {
						input: 0,
						output: 0,
						cacheRead: 0,
						cacheWrite: 0,
						totalTokens: 0,
						cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
					},
				} as const;
				const snapshots: string[] = [];
				harness.respond([
					...(code
						? [
								{
									...response,
									stopReason: "toolUse" as const,
									content: [
										{ type: "toolCall" as const, id: uuidv7(), name: "codemode", arguments: { code } },
									],
								},
							]
						: []),
					({ messages }) => {
						for (const message of messages) {
							if (
								message.role === "user" &&
								typeof message.content === "string" &&
								message.content.startsWith("本次请求附带的总管状态数据")
							) {
								snapshots.push(message.content);
							}
						}
						return { ...response, stopReason: "stop", content: [{ type: "text", text: "收到" }] };
					},
				]);
				assert.equal((await harness.ask(text, ctx)).status, "done");
				if (code) assert.equal(harness.results().at(-1)?.isError, false, harness.results().at(-1)?.text);
				return snapshots;
			};

			await ask("开启总管", "return tools.rb__bunny__enable({recall:true})");
			await ask("我喜欢提前整理旧资料");
			assert.deepEqual((await manager.read()).capture, inactive);
			await assert.rejects(manager.run(capture, AbortSignal.abort()));
			await manager.run(capture);
			assert.deepEqual((await manager.read()).capture, { ...inactive, enabled: true });
			await ask("我喜欢用中文写工作报告");
			const first = (await manager.read()).capture!;
			assert.equal(first.candidates.length, 1);
			const candidate = first.candidates[0]!;
			assert.match(candidate.text, /中文/);
			const snapshots = await ask(
				"请检查中文偏好",
				`
				return { list:await tools.rb__bunny__memory_list({}), search:await tools.rb__bunny__memory_search({query:"中文"}) };
			`,
			);
			assert.ok(snapshots.length > 0);
			assert.doesNotMatch(snapshots.join("\n"), /中文|候选|提前整理/);
			assert.deepEqual(toolOutput(), { list: [], search: [] });
			assert.deepEqual((await manager.read()).memories, []);
			await harness.restart(ctx);
			assert.deepEqual((await manager.read()).capture, first);

			const settings = await harness.host.registry(SessionSettings, ctx);
			const initial = settings.value;
			assert.ok(initial?.known);
			const main = initial.main;
			const selectMain = async (conversation: typeof main) => {
				await client.root(async (c) => {
					const workspace = harness.workspace;
					const agents = await c.get(ThingsList, { workspace, kind: AgentKind.name, from: "" });
					const rows = (await agents.list.watch(c)).value.rows;
					const agent = await c.get(AgentKind.contract, { workspace, thing: idOf(AgentKind, rows[0]!)! });
					await withTicks(agent, "configure")!.setMain({ conversation }, c);
				}, ctx);
				await until(settings, (value) => value?.known === true && value.main === conversation, ctx);
			};
			await selectMain(ids.conversation("2"));
			assert.deepEqual((await manager.read()).capture, inactive);
			await assert.rejects(manager.run({ kind: "discardCandidate", id: candidate.id }));
			await selectMain(main);
			assert.deepEqual((await manager.read()).capture, first);

			await manager.run(space);
			const destination = (await manager.read()).spaces[0]!.id;
			const accept = {
				kind: "acceptCandidate",
				id: candidate.id,
				title: "报告语言",
				text: "工作报告用简体中文",
				space: destination,
			} as const;
			await share(false);
			const shared = await manager.read();
			assert.deepEqual(shared.capture, unavailable);
			assert.equal(shared.spaces[0]?.id, destination);
			await assert.rejects(manager.run(accept));
			await assert.rejects(manager.run(capture));
			await ask("我喜欢用英文写会议纪要");
			await share(true);
			assert.deepEqual((await manager.read()).capture, first);
			await manager.run(accept);
			const accepted = await manager.read();
			assert.deepEqual(accepted.capture?.candidates, []);
			assert.equal(accepted.memories.length, 1);
			assert.equal(accepted.memories[0]?.space, destination);
			assert.equal(accepted.memories[0]?.title, accept.title);
			assert.equal(accepted.memories[0]?.text, accept.text);
			assert.equal(accepted.memories[0]?.source, "capture");
			await ask("查阅事项记忆", `return tools.rb__bunny__memory_list({space:"${destination}"})`);
			assert.deepEqual(toolOutput(), accepted.memories);

			await ask("我喜欢用短句写简报");
			const discard = (await manager.read()).capture!.candidates[0]!;
			await manager.run({ kind: "discardCandidate", id: discard.id });
			assert.deepEqual((await manager.read()).capture?.candidates, []);
			await assert.rejects(manager.run({ ...accept, id: discard.id }));
			await ask("我喜欢用表格比较方案");
			assert.equal((await manager.read()).capture?.candidates.length, 1);
			await manager.run({ kind: "capture", enabled: false });
			assert.deepEqual((await manager.read()).capture, inactive);
			await manager.run(capture);
			assert.deepEqual((await manager.read()).capture?.candidates, []);
			await ask("我喜欢用图表展示数据");
			assert.equal((await manager.read()).capture?.candidates.length, 1);
			await ask("停用总管", "return tools.rb__bunny__disable({})");
			assert.deepEqual(await manager.read(), empty);
			await ask("重开总管", "return tools.rb__bunny__enable({})");
			assert.deepEqual((await manager.read()).capture, inactive);
			assert.deepEqual((await manager.read()).memories, accepted.memories);
		} finally {
			await harness.close(background);
		}
	} finally {
		await server.close(background);
	}
});
