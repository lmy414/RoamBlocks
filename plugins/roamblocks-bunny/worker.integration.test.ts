import assert from "node:assert/strict";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { type TestContext, test } from "node:test";
import {
	BACKGROUND_CONTEXT as background,
	type FacetHost,
	type FacetSelf,
	NO_THING,
	type PiRoamPrincipal,
	ShareList,
	ThingsList,
	withAbortSignal,
} from "@earendil-works/pi-roam/v1";
import { inputDraft } from "@earendil-works/pi-roam/v1/harness";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { pluginFacet } from "@earendil-works/pi-roam/v1/testing";
import {
	type Extension,
	type GenerationHooks,
	type PromptInput,
	type ToolExecutionApi,
	WorkerRuntime,
	withChordHost,
} from "@earendil-works/pi-roam/v1/worker";
import { HarnessPlugins, HeldThings, SessionHarness, SessionSettings } from "@earendil-works/pi-roam/v1/worker/harness";
import type { Assignment } from "./queue.ts";

const model = { provider: "sample", model: "one", thinking: "high" };
const job = { title: "核对", content: "查验样本", userWords: "仅本地保留", doneWhen: ["记录结果"] };

// Build the actual worker facet, with only its host registries and native tools replaced.
async function fixture(t: TestContext) {
	const access = { private: true, guest: false, person: "owner", author: "person", text: "相关词", placed: 1 };
	const hostScope = {
		root: (run: (ctx: object) => unknown) =>
			run({
				get({ name }: { name: string }, { thing }: { thing: string }) {
					const rows =
						name === ThingsList.name
							? [{ thing: "agent" }]
							: [
									{ party: { kind: "person", person: "owner" }, owner: true },
									{ party: { kind: "agent", session: "manager" }, owner: false },
									...(access.guest && thing !== NO_THING
										? [{ party: { kind: "person", person: "guest" }, owner: false }]
										: []),
								];
					assert.ok(name === ShareList.name || name === ThingsList.name);
					return { list: { watch: async () => ({ value: { rows } }) } };
				},
			}),
	};
	const context = withChordHost(hostScope as unknown as Parameters<typeof withChordHost>[0], background);
	const harness = {
		objects: {
			here: {
				state: { value: { kind: "live" } },
				info: {
					get value() {
						return { present: true, private: access.private, workspace: "manager", kind: SessionWorkspace.name };
					},
				},
			},
		},
		durable: {
			inspect: async () => ({
				submissions: Array.from({ length: access.placed }, (_, i) => ({
					status: "placed",
					type: "input",
					entry: i + 1,
					conversationId: 1,
				})),
			}),
		},
	};
	const folder = import.meta.dirname;
	const { facet } = await pluginFacet(folder, "worker", context, { root: dirname(folder) });
	const dir = mkdtempSync(join(tmpdir(), "bunny-"));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const settings = { value: { known: true, ended: false, main: "1" } };
	const calls: { name: string; args: Record<string, unknown> }[] = [];
	let interrupted = false;
	const api = {
		conversationId: 1,
		taskId: 0,
		entry() {
			const { entry, content } = inputDraft(
				{ kind: "person", person: access.person as never, name: "测试" },
				access.text,
				[],
			);
			return {
				...entry,
				conversationId: 1,
				data: { author: { kind: access.author, person: access.person } },
				model: [{ role: "user", content }],
			};
		},
		models: {
			getModel(provider: string, id: string) {
				if (provider === "sample" && ["one", "two"].includes(id))
					return { reasoning: true, thinkingLevelMap: { max: null } };
			},
		},
		async executeTool(name: string, args: Record<string, unknown>) {
			calls.push({ name, args });
			if (name.endsWith("__list")) {
				const spawn = calls.find((call) => call.name.endsWith("__spawn"));
				return {
					isError: false,
					structuredOutput: { agents: [{ name: spawn?.args.name, conversation: "8", archived: false }] },
				};
			}
			if (interrupted) throw new Error("private error");
			if (name.endsWith("__spawn"))
				return { isError: false, structuredOutput: { name: args.name, conversation: String(calls.length + 7) } };
			return { isError: false, structuredOutput: { as: "message" } };
		},
	};
	let extension: Extension;
	function reopen() {
		const self = {
			registry({ name }: { name: string }) {
				if (name === SessionSettings.name) return settings;
				if (name === WorkerRuntime.name) return { value: { dir, session: "manager", ending: false } };
				if (name === HeldThings.name) return { value: undefined };
				assert.equal(name, SessionHarness.name);
				return { value: harness };
			},
			contribute({ name }: { name: string }, extensions: Extension[]) {
				assert.equal(name, HarnessPlugins.name);
				extension = extensions[0];
			},
		};
		const host = {
			serve(_name: unknown, init: (params: object, part: typeof self) => void) {
				if ((_name as { name: string }).name !== "dev.roamblocks.bunny.manager-worker") init({}, self);
			},
		};
		facet.setup(host as unknown as FacetHost<PiRoamPrincipal>, {} as FacetSelf);
	}
	reopen();
	async function call<T = unknown>(name: string, args: object = {}, reject = false, signal?: AbortSignal): Promise<T> {
		const tool = extension.tools?.find((item) => item.name === `rb__bunny__${name}`);
		assert.ok(tool);
		api.taskId++;
		const result = await tool.execute(
			args,
			api as unknown as ToolExecutionApi,
			signal ? withAbortSignal(signal, context) : context,
		);
		assert.ok("output" in result);
		assert.equal(!!result.isError, reject, JSON.stringify(result.output));
		if (reject && name === "worktree_release") assert.match(JSON.stringify(result.output), /站长本人独享/);
		return result.structuredOutput as T;
	}
	function section() {
		return extension.sections?.[0].render(api as unknown as PromptInput, context);
	}
	function hook() {
		const { beforeRequest } = extension.hooks?.[0].handlers as GenerationHooks;
		return beforeRequest(
			{ messages: [] },
			api as unknown as Parameters<GenerationHooks["beforeRequest"]>[1],
			context,
		);
	}
	return {
		call,
		api,
		calls,
		access,
		settings,
		reopen,
		section,
		hook,
		interrupt() {
			interrupted = true;
		},
	};
}

test("模型设置跨重开保留，错误配置不覆盖默认值，单次指定优先", async (t) => {
	const { call, calls, reopen } = await fixture(t);
	await call("enable", { model });
	await call("enable", { model: { ...model, model: "missing" } }, true);
	await call("enable", { model: { ...model, thinking: "invalid" } }, true);
	await call("enable", { model: { ...model, thinking: "max" } }, true);
	await call("disable");
	reopen();
	await call("enable");
	const { id: space } = await call<{ id: string }>("space_create", { name: "测试" });
	await call("assignment_create", { ...job, space });
	assert.deepEqual(calls[0].args.model, model);
	const override = { ...model, model: "two", thinking: "off" };
	await call("assignment_create", { ...job, space, model: override });
	assert.deepEqual(calls[1].args.model, override);
	await call("space_link", { id: space, session: "bot" });
	await call("assignment_create", { ...job, space, target: "bot" });
	assert.equal(calls[2].args.model, undefined);
	assert.equal(calls[2].args.session, "bot");
});

test("核实待确认的派发，临时身份来自原生列表，确认未送达时不重派", async (t) => {
	const { call, calls, interrupt } = await fixture(t);
	await call("enable");
	const { id: space } = await call<{ id: string }>("space_create", { name: "测试" });
	interrupt();
	const task = await call<Assignment>("assignment_create", { ...job, space });
	assert.equal(task.status, "uncertain");
	const check = { id: task.id, round: 1, delivered: true, note: "原生记录已核实" };
	await call("assignment_reconcile", { ...check, note: " " }, true);
	await call("assignment_reconcile", { ...check, round: 2 }, true);
	await call("assignment_reconcile", { ...check, conversation: "9" }, true);
	assert.equal(calls.length, 1);
	const running = await call<Assignment>("assignment_reconcile", check);
	assert.equal(running.status, "running");
	assert.equal(running.conversation, "8");
	assert.equal(calls[1].name, "pi__subagents__tools__list");
	for (const note of [" ", "\0", "\ud800"]) await call("assignment_stop", { id: task.id, round: 1, note }, true);
	await call("assignment_reconcile", check, true);
	assert.equal(calls.length, 2);
	await call("space_link", { id: space, session: "bot" });
	const bot = await call<Assignment>("assignment_create", { ...job, space, target: "bot" });
	const failed = await call<Assignment>("assignment_reconcile", { ...check, id: bot.id, delivered: false });
	assert.equal(failed.status, "failed");
	assert.equal(calls.length, 3);
});

test("事项简报按需读取，切换主对话和停用后旧对话无权读写", async (t) => {
	const { call, section, hook, api, settings, reopen } = await fixture(t);
	await call("enable");
	const { id: space } = await call<{ id: string }>("space_create", { name: "测试", context: "私有事项背景" });
	await call("ledger_add", { space, kind: "constraint", text: "仅本事项" });
	assert.match(await call<string>("space_brief", { id: space }), /私有事项背景[\s\S]*仅本事项/);
	assert.doesNotMatch(JSON.stringify(await hook()), /私有事项背景|仅本事项/);
	settings.value.main = "2";
	assert.equal(await section(), undefined);
	assert.equal(await hook(), undefined);
	await call("space_brief", { id: space }, true);
	api.conversationId = 2;
	assert.match((await section()) ?? "", /总管/);
	await call("disable");
	reopen();
	assert.equal(await section(), undefined);
	assert.equal(await hook(), undefined);
	await call("space_brief", { id: space }, true);
});

test("记忆按站长直接输入授权，个人回忆跨重启保留，切换、共享和回报时拒绝", async (t) => {
	const { call, hook, access, settings, api, reopen } = await fixture(t);
	await call("memory_list", {}, true);
	await call("enable");
	const { id: space } = await call<{ id: string }>("space_create", { name: "测试" });
	await call("memory_add", { title: "置顶", text: "全局置顶", pinned: true });
	await call("memory_add", { title: "词条", text: "相关词条" });
	const project = await call<{ id: string }>("memory_add", { title: "项目", text: "事项限定", pinned: true, space });
	assert.deepEqual(await call("memory_history", { id: project.id }), []);
	assert.deepEqual(await call("memory_history", { id: project.id, space }), [project]);
	assert.doesNotMatch(JSON.stringify(await hook()), /全局置顶|相关词条|事项限定/);
	await call("enable", { recall: true });
	reopen();
	access.text = `相关词 ${"字".repeat(1100)}`;
	const recalled = JSON.stringify(await hook());
	assert.match(recalled, /全局置顶/);
	assert.match(recalled, /相关词条/);
	assert.doesNotMatch(recalled, /事项限定/);
	assert.match(await call<string>("memory_summary", { space }), /事项限定/);
	assert.ok(Array.isArray(await call("memory_suggestions")));
	await call("memory_add", { title: "取消", text: "已中止" }, true, AbortSignal.abort());
	assert.doesNotMatch(JSON.stringify(await call("memory_list")), /已中止/);
	for (const denied of [
		{ private: false },
		{ guest: true },
		{ person: "guest" },
		{ author: "plugin" },
		{ author: "agent" },
		{ author: "subagent" },
		{ placed: 2 },
	]) {
		const saved = { ...access };
		Object.assign(access, denied);
		assert.doesNotMatch(JSON.stringify(await hook()), /全局置顶|相关词条/);
		await call("memory_summary", {}, true);
		await call("worktree_release", { id: "测试" }, true);
		Object.assign(access, saved);
	}
	settings.value.main = "2";
	await call("memory_list", {}, true);
	api.conversationId = 2;
	assert.doesNotMatch(JSON.stringify(await hook()), /全局置顶|相关词条/);
	settings.value.main = "1";
	api.conversationId = 1;
	await call("disable");
	await call("enable");
	assert.doesNotMatch(JSON.stringify(await hook()), /全局置顶|相关词条/);
});

test("未知设备和未授权路径拒绝派发，保留原有派单能力", async (t) => {
	const { call, calls } = await fixture(t);
	await call("enable");
	const { id: space } = await call<{ id: string }>("space_create", { name: "测试" });
	await call("assignment_create", { ...job, space, worktree: true }, true);
	await call("assignment_create", { ...job, space, repo: "伪造路径" }, true);
	await call("assignment_create", { ...job, space }, true, AbortSignal.abort());
	assert.deepEqual(await call("assignment_list"), []);
	assert.deepEqual(calls, []);
	await call("assignment_create", { ...job, space });
	assert.equal(calls.length, 1);
});
