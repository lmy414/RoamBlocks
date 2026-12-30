import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
	existsSync,
	mkdirSync,
	mkdtempSync,
	readdirSync,
	readFileSync,
	realpathSync,
	rmSync,
	statSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { type TestContext, test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { chooseListenerModel, chooseLocalModel, grantFor } from "../plugins/roamblocks-home/listener.ts";
import { registrationModel } from "../plugins/roamblocks-home/register.ts";
import { actorSources, fromPi } from "./agent.ts";
import {
	type AvailableModel,
	autoSelectAllowed,
	type BudgetRequest,
	catalogFromModelsJson,
	MODEL_THINKING_LEVELS,
	ModelUnavailableError,
	parseModelsConfig,
	resolveExecutorFromOffers,
	resolveExecutorModel,
	resolveModel,
	resolveReviewerFromOffers,
	resolveReviewerModel,
	updateModelsConfig,
} from "./roles.ts";
import { Service } from "./service.ts";

const dataDir = () => realpathSync(mkdtempSync(join(tmpdir(), "rb-roles-")));
const configDirOf = (data: string) => join(data, "roamblocks");
function writeJson(file: string, value: unknown) {
	mkdirSync(dirname(file), { recursive: true });
	writeFileSync(file, JSON.stringify(value));
}
function writeConfig(data: string, value: unknown) {
	writeJson(join(configDirOf(data), "config.json"), value);
}
function model(id: string, reasoning = true, levels?: string[]): AvailableModel {
	return {
		provider: "Magpie",
		name: "Magpie",
		model: id,
		reasoning,
		thinkingLevels: (levels ??
			(reasoning ? [...MODEL_THINKING_LEVELS] : ["off"])) as AvailableModel["thinkingLevels"],
	};
}
function fixture(t: TestContext) {
	const data = dataDir();
	t.after(() => rmSync(data, { recursive: true, force: true }));
	return { data, configDir: configDirOf(data) };
}
function modelsJson(data: string) {
	writeJson(join(data, "models.json"), {
		providers: {
			Magpie: {
				name: "Test",
				api: "openai-completions",
				baseUrl: "http://127.0.0.1:4010/v1",
				apiKey: "dummy-local",
				models: [
					{
						id: "test",
						name: "test",
						reasoning: false,
						contextWindow: 32000,
						maxTokens: 4000,
						cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
						input: ["text"],
					},
					{
						id: "high",
						name: "high",
						reasoning: true,
						thinkingLevelMap: { xhigh: null },
						contextWindow: 32000,
						maxTokens: 4000,
						cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
						input: ["text"],
					},
				],
			},
		},
	});
}

test("兼容旧配置，全局、项目、会话与独立审查模型互不干扰，改一处不影响其他会话", async (t) => {
	const { data, configDir } = fixture(t);
	const catalog = [
		model("base"),
		model("main"),
		model("listener"),
		model("planner"),
		model("globalexec"),
		model("review"),
		model("p1exec"),
		model("p1review"),
		model("s1"),
		model("s2"),
		model("s1b"),
	];
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "base",
		models: {
			roles: {
				main: { provider: "Magpie", model: "main" },
				listener: { provider: "Magpie", model: "listener", thinking: "low" },
				planner: { provider: "Magpie", model: "planner", thinking: "medium" },
				executor: { provider: "Magpie", model: "globalexec" },
				reviewer: { provider: "Magpie", model: "review" },
			},
			projects: {
				P1: {
					executor: { provider: "Magpie", model: "p1exec" },
					reviewer: { provider: "Magpie", model: "p1review", thinking: "high" },
				},
			},
			sessions: {
				S1: { executor: { provider: "Magpie", model: "s1", thinking: "high" } },
				S2: { executor: { provider: "Magpie", model: "s2", thinking: "low" } },
			},
		},
	});
	const exec = (sessionId?: string, projectId = "P1") =>
		resolveModel({ configDir, catalog, role: "executor", projectId, sessionId });
	const main = await resolveModel({ configDir, catalog, role: "main", projectId: "P1" });
	assert.deepEqual([main.model, main.source], ["main", "global"]);
	const listener = await resolveModel({ configDir, catalog, role: "listener", projectId: "P1" });
	assert.deepEqual([listener.model, listener.thinking], ["listener", "low"]);
	const planner = await resolveModel({ configDir, catalog, role: "planner", projectId: "P1" });
	assert.deepEqual([planner.model, planner.thinking], ["planner", "medium"]);
	const s1 = await exec("S1");
	const s2 = await exec("S2");
	const p1 = await exec("S3");
	const p2 = await exec("S9", "P2");
	assert.deepEqual([s1.model, s1.thinking, s1.source], ["s1", "high", "session"]);
	assert.deepEqual([s2.model, s2.thinking, s2.source], ["s2", "low", "session"]);
	assert.deepEqual([p1.model, p1.source], ["p1exec", "project"]);
	assert.deepEqual([p2.model, p2.source], ["globalexec", "global"]);
	const reviewer = await resolveReviewerModel({ configDir, catalog, projectId: "P1", sessionId: "S1" });
	assert.deepEqual([reviewer.model, reviewer.thinking, reviewer.source], ["p1review", "high", "project"]);
	const reviewer2 = await resolveReviewerModel({ configDir, catalog, projectId: "P2" });
	assert.deepEqual([reviewer2.model, reviewer2.source], ["review", "global"]);
	// 只切换 S1：S2、主聊、监听、统筹、审查都保持不变；已取得的会话结果快照不变。
	updateModelsConfig(configDir, (current) => ({
		...current,
		sessions: { ...(current.sessions ?? {}), S1: { executor: { provider: "Magpie", model: "s1b" } } },
	}));
	const changed = await exec("S1");
	assert.deepEqual([changed.model, changed.thinking, changed.source], ["s1b", "max", "session"]);
	assert.equal(s1.model, "s1");
	assert.equal(changed.thinking, "max");
	assert.equal((await exec("S2")).model, "s2");
	assert.equal((await resolveReviewerModel({ configDir, catalog, projectId: "P1" })).model, "p1review");
	// 旧配置：没有 models 字段时各角色沿用顶层 { provider, model }。
	writeConfig(data, { project: data, provider: "Magpie", model: "base" });
	for (const role of ["main", "listener", "planner", "executor", "reviewer"] as const) {
		const resolved = await resolveModel({ configDir, catalog, role, projectId: "P1", sessionId: "S1" });
		assert.deepEqual(
			[resolved.provider, resolved.model, resolved.thinking, resolved.source],
			["Magpie", "base", "max", "legacy"],
		);
	}
});

test("校验实际模型、推理档位、允许清单与站长指定优先，不可用时明确报错不换模型", async (t) => {
	const { data, configDir } = fixture(t);
	const catalog = [model("test", false), model("high", true, ["off", "low", "medium", "high"]), model("other")];
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "test",
		models: { roles: { main: { provider: "Magpie", model: "high", thinking: "high" } } },
	});
	const main = await resolveModel({ configDir, catalog, role: "main" });
	assert.deepEqual([main.model, main.thinking], ["high", "high"]);
	await assert.rejects(
		resolveModel({
			configDir,
			catalog,
			role: "main",
			explicit: { provider: "Magpie", model: "missing" },
		}),
		/不可用/,
	);
	await assert.rejects(
		resolveModel({
			configDir,
			catalog,
			role: "main",
			explicit: { provider: "Magpie", model: "test", thinking: "high" },
		}),
		/不支持推理档位/,
	);
	await assert.rejects(
		resolveModel({
			configDir,
			catalog,
			role: "main",
			explicit: { provider: "Magpie", model: "high", thinking: "max" },
		}),
		/不支持推理档位/,
	);
	const off = await resolveModel({
		configDir,
		catalog,
		role: "executor",
		explicit: { provider: "Magpie", model: "test", thinking: "off" },
	});
	assert.equal(off.thinking, "off");
	// 允许清单同样约束显式指定，不绕过。
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "test",
		models: { allowed: [{ provider: "Magpie", model: "high" }] },
	});
	await assert.rejects(resolveModel({ configDir, catalog, role: "main" }), /不在允许清单内/);
	const allowed = await resolveModel({
		configDir,
		catalog,
		role: "executor",
		explicit: { provider: "Magpie", model: "high", thinking: "medium" },
	});
	assert.deepEqual([allowed.model, allowed.thinking, allowed.source], ["high", "medium", "explicit"]);
	// 配置损坏或不完整时明确报错，不静默回退。
	writeConfig(data, { project: data, provider: "Magpie" });
	await assert.rejects(resolveModel({ configDir, catalog, role: "main" }), /不完整/);
	writeConfig(data, { project: data, models: { wrong: true } });
	await assert.rejects(resolveModel({ configDir, catalog, role: "main" }), /未知字段/);
	writeFileSync(join(configDir, "config.json"), "{bad");
	await assert.rejects(resolveModel({ configDir, catalog, role: "main" }), /无法读取/);
});

test("自动选型需授权、允许清单和预算判定；预算不通过不绕行，也不更换站长指定模型", async (t) => {
	const { data, configDir } = fixture(t);
	const catalog = [model("fallback"), model("auto1"), model("auto2"), model("auto3"), model("pinned")];
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "fallback",
		models: {
			roles: { executor: { provider: "Magpie", model: "fallback" } },
			projects: { P1: { executor: { provider: "Magpie", model: "auto3" } } },
			sessions: { S1: { executor: { provider: "Magpie", model: "auto3" } } },
			allowed: [
				{ provider: "Magpie", model: "auto1" },
				{ provider: "Magpie", model: "auto2" },
				{ provider: "Magpie", model: "auto3" },
			],
			autoSelect: { enabled: true },
		},
	});
	const calls: string[] = [];
	const budget = (choices: Record<string, boolean>): Parameters<typeof resolveExecutorModel>[0]["budget"] => {
		return async (request: BudgetRequest) => {
			calls.push(request.model.model + ":" + String(request.automatic));
			return choices[request.model.model] ? { ok: true } : { ok: false, reason: "预算不足：" + request.model.model };
		};
	};
	const selected = await resolveExecutorModel({
		configDir,
		catalog,
		projectId: "P2",
		sessionId: "S2",
		auto: true,
		budget: budget({ auto2: true }),
	});
	assert.deepEqual([selected.model, selected.source], ["auto2", "auto"]);
	assert.deepEqual(calls, ["auto1:true", "auto2:true"]);
	calls.length = 0;
	await assert.rejects(
		resolveExecutorModel({
			configDir,
			catalog,
			projectId: "P2",
			sessionId: "S2",
			auto: true,
			budget: budget({}),
		}),
		/没有预算内的可用执行模型.*预算不足/,
	);
	assert.deepEqual(calls, ["auto1:true", "auto2:true", "auto3:true"]);
	await assert.rejects(
		resolveExecutorModel({ configDir, catalog, projectId: "P2", sessionId: "S2", auto: true }),
		/缺少预算判定/,
	);
	// 站长明确指定（会话或项目覆盖）优先，自动选型不得更换，也不调用预算。
	calls.length = 0;
	const lockedSession = await resolveExecutorModel({
		configDir,
		catalog,
		projectId: "P2",
		sessionId: "S1",
		auto: true,
		budget: budget({ auto1: true }),
	});
	assert.deepEqual([lockedSession.model, lockedSession.source], ["auto3", "session"]);
	const lockedProject = await resolveExecutorModel({
		configDir,
		catalog,
		projectId: "P1",
		sessionId: "S9",
		auto: true,
		budget: budget({ auto1: true }),
	});
	assert.deepEqual([lockedProject.model, lockedProject.source], ["auto3", "project"]);
	const lockedExplicit = await resolveExecutorModel({
		configDir,
		catalog,
		projectId: "P2",
		sessionId: "S2",
		explicit: { provider: "Magpie", model: "auto3" },
		auto: true,
		budget: budget({ auto1: true }),
	});
	assert.deepEqual([lockedExplicit.model, lockedExplicit.source], ["auto3", "explicit"]);
	assert.deepEqual(calls, []);
	// 未授权时使用配置默认值，不自动选型；项目可单独关闭授权。
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "fallback",
		models: {
			roles: { executor: { provider: "Magpie", model: "fallback" } },
			allowed: [
				{ provider: "Magpie", model: "fallback" },
				{ provider: "Magpie", model: "auto1" },
			],
			autoSelect: { enabled: true, projects: { P1: false } },
		},
	});
	const unauthorized = await resolveExecutorModel({
		configDir,
		catalog,
		projectId: "P1",
		sessionId: "S2",
		auto: true,
		budget: budget({ auto1: true }),
	});
	assert.deepEqual([unauthorized.model, unauthorized.source], ["fallback", "global"]);
	assert.equal(calls.length, 0);
	assert.equal(
		autoSelectAllowed(parseModelsConfig({ autoSelect: { enabled: true, projects: { P1: false } } }), "P1"),
		false,
	);
	assert.equal(autoSelectAllowed(parseModelsConfig({ autoSelect: { enabled: true } }), "P2"), true);
	// 授权但未配置允许清单时失败，不自行扩大范围。
	writeConfig(data, { project: data, provider: "Magpie", model: "fallback", models: { autoSelect: true } });
	await assert.rejects(
		resolveExecutorModel({
			configDir,
			catalog,
			projectId: "P2",
			sessionId: "S2",
			auto: true,
			budget: budget({ auto1: true }),
		}),
		/未设置允许使用的模型/,
	);
});

test("本机配置原子写入保留其他字段，拒绝符号链接，本机命令可查看、设置、清空与校验", async (t) => {
	const { data, configDir } = fixture(t);
	modelsJson(data);
	writeConfig(data, { project: data, provider: "Magpie", model: "test", modules: "keep", nested: { ok: true } });
	updateModelsConfig(configDir, (current) => ({
		...current,
		roles: { main: { provider: "Magpie", model: "high", thinking: "high" } },
	}));
	const saved = JSON.parse(readFileSync(join(configDir, "config.json"), "utf8"));
	assert.equal(saved.project, data);
	assert.equal(saved.provider, "Magpie");
	assert.equal(saved.modules, "keep");
	assert.deepEqual(saved.nested, { ok: true });
	assert.deepEqual(saved.models.roles.main, { provider: "Magpie", model: "high", thinking: "high" });
	assert.deepEqual(
		catalogFromModelsJson(configDir)
			.map((entry) => entry.model)
			.sort(),
		["high", "test"],
	);
	assert.equal(
		readdirSync(configDir).some((name) => name.endsWith(".tmp")),
		false,
	);
	if (process.platform !== "win32") assert.equal(statSync(join(configDir, "config.json")).mode & 0o077, 0);
	await assert.rejects(
		resolveModel({
			configDir,
			catalog: catalogFromModelsJson(configDir),
			role: "main",
			explicit: { provider: "Magpie", model: "high", thinking: "xhigh" },
		}),
		/不支持推理档位/,
	);
	const link = join(data, "linked");
	symlinkSync(configDir, link, process.platform === "win32" ? "junction" : "dir");
	assert.throws(() => parseModelsConfig(JSON.parse('{"unknown":1}')), /未知字段/);
	await assert.rejects(
		resolveModel({ configDir: link, catalog: catalogFromModelsJson(configDir), role: "main" }),
		/目录不可用/,
	);
	const cli = resolve(import.meta.dirname, "roles.ts");
	const run = (...args: string[]) =>
		spawnSync(process.execPath, [cli, ...args], { encoding: "utf8", windowsHide: true });
	writeConfig(data, { project: data, provider: "Magpie", model: "test" });
	const shown = run("show", "--data", data);
	assert.equal(shown.status, 0, shown.stderr);
	assert.equal(JSON.parse(shown.stdout).legacy.model, "test");
	const set = run(
		"set",
		"--data",
		data,
		"--scope",
		"project",
		"--project",
		"P1",
		"--role",
		"executor",
		"--provider",
		"Magpie",
		"--model",
		"high",
		"--thinking",
		"high",
	);
	assert.equal(set.status, 0, set.stderr);
	assert.equal(
		JSON.parse(readFileSync(join(configDir, "config.json"), "utf8")).models.projects.P1.executor.model,
		"high",
	);
	const denied = run(
		"set",
		"--data",
		data,
		"--scope",
		"global",
		"--role",
		"main",
		"--provider",
		"Magpie",
		"--model",
		"test",
		"--thinking",
		"high",
	);
	assert.notEqual(denied.status, 0);
	assert.match(denied.stderr, /不支持推理档位/);
	assert.equal(JSON.parse(readFileSync(join(configDir, "config.json"), "utf8")).models.roles, undefined);
	const allowed = run("allow", "--data", data, "--models", "Magpie/high");
	assert.equal(allowed.status, 0, allowed.stderr);
	const auto = run("auto", "--data", data, "--project", "P1", "--on");
	assert.equal(auto.status, 0, auto.stderr);
	const cleared = run("clear", "--data", data, "--scope", "project", "--project", "P1", "--role", "executor");
	assert.equal(cleared.status, 0, cleared.stderr);
	const finalConfig = JSON.parse(readFileSync(join(configDir, "config.json"), "utf8"));
	assert.equal(finalConfig.models.projects, undefined);
	assert.deepEqual(finalConfig.models.allowed, [{ provider: "Magpie", model: "high" }]);
	assert.equal(finalConfig.models.autoSelect.projects.P1, true);
	assert.equal(existsSync(join(configDir, "config.json")), true);
});

test("主聊、监听、执行与审查入口消费同一解析结果，并按各自角色校验", async (t) => {
	const { data, configDir } = fixture(t);
	const offers = [
		{
			provider: "prov-id",
			name: "Magpie",
			models: [
				{ model: "test", reasoning: false },
				{ model: "high", reasoning: true },
				{ model: "exec", reasoning: true },
				{ model: "review", reasoning: true },
			],
		},
	];
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "test",
		models: {
			roles: {
				main: { provider: "Magpie", model: "high", thinking: "high" },
				listener: { provider: "Magpie", model: "test" },
				planner: { provider: "Magpie", model: "high", thinking: "low" },
				executor: { provider: "Magpie", model: "exec" },
				reviewer: { provider: "Magpie", model: "review", thinking: "medium" },
			},
		},
	});
	const main = await registrationModel(configDir, offers, "P1");
	assert.deepEqual([main.provider, main.model, main.thinking], ["prov-id", "high", "high"]);
	const listener = await chooseListenerModel(
		configDir,
		offers,
		async (choice) => ({ id: choice.model, baseUrl: "http://127.0.0.1:4123/v1", api: "openai-completions" }),
		{ projectId: "P1" },
	);
	assert.deepEqual([listener.provider, listener.model, listener.thinking], ["prov-id", "test", "off"]);
	await assert.rejects(
		chooseListenerModel(
			configDir,
			offers,
			async (choice) => ({ id: choice.model, baseUrl: "https://remote.invalid/v1", api: "openai-completions" }),
			{ projectId: "P1" },
		),
		/只允许本机模型/,
	);
	const executor = await resolveExecutorFromOffers({
		configDir,
		offers,
		projectId: "P1",
		sessionId: "S1",
		explicit: { provider: "Magpie", model: "high", thinking: "low" },
	});
	assert.deepEqual([executor.provider, executor.model, executor.thinking], ["prov-id", "high", "low"]);
	const reviewer = await resolveReviewerFromOffers({ configDir, offers, projectId: "P1", sessionId: "S1" });
	assert.deepEqual([reviewer.provider, reviewer.model, reviewer.thinking], ["prov-id", "review", "medium"]);
	// 协调服务的真实入口使用解析器；不可用时保留原任务并给出明确原因。
	const service = new Service(data, data, "owner", undefined, undefined, undefined, () => {
		throw new ModelUnavailableError("主聊模型 Magpie/missing 在本机不可用");
	});
	try {
		service.command("owner", service.ledger.root, {
			kind: "chat",
			request: "roles-chat-0001",
			text: "测试模型不可用",
		});
		for (let i = 0; i < 200 && service.running.size; i++) await sleep(5);
		await Promise.all([...service.running]);
		const messages = service.ledger.view().messages;
		assert.equal(messages.at(-1)?.text, "主聊模型 Magpie/missing 在本机不可用");
		assert.equal(service.ledger.read().turns.length, 0);
	} finally {
		await service.close();
	}
});

test("协调服务 fromPi 支持显式推理档位并拒绝不支持的档位；清单只保留本机可用模型", async (t) => {
	const { data, configDir } = fixture(t);
	modelsJson(data);
	const catalog = catalogFromModelsJson(configDir);
	assert.equal(
		catalog.some((entry) => entry.model === "high" && entry.reasoning),
		true,
	);
	assert.equal(catalog.find((entry) => entry.model === "high")?.thinkingLevels.includes("xhigh"), false);
	const high = fromPi(data, "Magpie", "high", "high");
	assert.equal(high.thinking, "high");
	const off = fromPi(data, "Magpie", "high", "off");
	assert.equal(off.thinking, undefined);
	assert.throws(() => fromPi(data, "Magpie", "high", "xhigh"), /不支持所选推理档位/);
	assert.throws(() => fromPi(data, "Magpie", "test", "max"), /不支持所选推理档位/);
	// Same configDir and ledger path as host.ts. Resolve without opening a provider request.
	mkdirSync(configDir, { recursive: true });
	const sources = actorSources(data);
	const service = new Service(configDir, data, "owner", undefined, undefined, undefined, sources);
	try {
		const { ledger, usage } = service;
		ledger.accept("owner", ledger.root, { kind: "assign", request: "model-scope", text: "inspect" });
		const task = ledger.claim()!;
		const plain = { provider: "Magpie", model: "test" };
		const specific = { provider: "Magpie", model: "high", thinking: "low" };
		writeConfig(data, {
			models: {
				roles: { main: plain, executor: plain },
				sessions: { [task.worker]: { main: specific, executor: specific } },
			},
		});
		const main = await sources("main", undefined, usage, ledger.root);
		const executor = await sources("executor", task, usage, ledger.root);
		assert.equal(main.ref.modelId, "test");
		assert.equal(executor.ref.modelId, "high");
		assert.equal(executor.thinking, "low");
		usage.hold("task", task.id, "owner");
		await assert.rejects(async () => sources("executor", task, usage, ledger.root), /预算/);
		assert.equal((await sources("main", undefined, usage, ledger.root)).ref.modelId, "test");
	} finally {
		await service.close();
	}
	// 旧的 grantFor 兼容无顶层 provider/model、只配置监听角色的情况。
	const folder = data;
	const piData = join(folder, ".local", "pi-roam");
	mkdirSync(join(piData, "roamblocks", "github-loop"), { recursive: true });
	writeJson(join(piData, "roamblocks", "github-loop", "config.json"), {
		enabled: true,
		repository: "lmy414/RoamBlocks",
		owner: "owner",
		botId: "bot",
		projectId: "project",
	});
	writeJson(join(piData, "roamblocks", "owner.json"), { owner: "owner" });
	writeJson(join(piData, "roamblocks", "config.json"), {
		project: folder,
		models: { roles: { listener: { provider: "Magpie", model: "high", thinking: "high" } } },
	});
	const grant = grantFor(piData, { owner: "owner", botId: "bot", projectId: "project" });
	assert.equal(grant.provider, "Magpie");
	assert.equal(grant.model, "high");
});

test("预算请求携带角色、项目、会话和任务，自动选型保留映射后的提供方", async (t) => {
	const { data, configDir } = fixture(t);
	const catalog = [
		{ ...model("auto"), provider: "prov-id", name: "Magpie" },
		{ ...model("other"), provider: "prov-id", name: "Magpie" },
	];
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "auto",
		models: { allowed: [{ provider: "Magpie", model: "auto" }], autoSelect: { enabled: true } },
	});
	let seen: Record<string, unknown> | undefined;
	const resolved = await resolveExecutorModel({
		configDir,
		catalog,
		projectId: "P1",
		sessionId: "S1",
		taskId: "T1",
		auto: true,
		budget: async (request) => {
			seen = request as unknown as Record<string, unknown>;
			return { allowed: true };
		},
	});
	assert.deepEqual([resolved.provider, resolved.model, resolved.source], ["prov-id", "auto", "auto"]);
	assert.equal(seen?.role, "executor");
	assert.equal(seen?.projectId, "P1");
	assert.equal(seen?.sessionId, "S1");
	assert.equal(seen?.taskId, "T1");
	assert.equal(seen?.automatic, true);
});

test("主聊与监听共用真实模型清单校验，拒绝远程模型并保留显式推理档位", async (t) => {
	const { data, configDir } = fixture(t);
	const offers = [
		{
			provider: "prov-id",
			name: "Magpie",
			models: [
				{ model: "test", reasoning: false },
				{ model: "high", reasoning: true },
			],
		},
	];
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "test",
		models: {
			roles: {
				main: { provider: "Magpie", model: "high", thinking: "low" },
				listener: { provider: "Magpie", model: "test" },
			},
		},
	});
	const main = await chooseLocalModel(
		configDir,
		offers,
		async (choice) => ({ id: choice.model, baseUrl: "http://127.0.0.1:4123/v1", api: "openai-completions" }),
		{ role: "main", projectId: "P1", sessionId: "bot-1" },
	);
	assert.deepEqual([main.provider, main.model, main.thinking], ["prov-id", "high", "low"]);
	await assert.rejects(
		chooseLocalModel(
			configDir,
			offers,
			async (choice) => ({ id: choice.model, baseUrl: "https://remote.invalid/v1", api: "openai-completions" }),
			{ role: "main", projectId: "P1", sessionId: "bot-1" },
		),
		/只允许本机模型/,
	);
	writeConfig(data, {
		project: data,
		provider: "Magpie",
		model: "test",
		models: { roles: { main: { provider: "Magpie", model: "missing" } } },
	});
	await assert.rejects(
		chooseLocalModel(
			configDir,
			offers,
			async (choice) => ({ id: choice.model, baseUrl: "http://127.0.0.1:4123/v1", api: "openai-completions" }),
			{ role: "main", projectId: "P1", sessionId: "bot-1" },
		),
		/不可用/,
	);
});
