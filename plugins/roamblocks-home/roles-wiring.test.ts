import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { type TestContext, test } from "node:test";
import { chooseListenerModel, chooseLocalModel, grantFor } from "./listener.ts";
import { registrationModel } from "./register.ts";

const dataDir = () => realpathSync(mkdtempSync(join(tmpdir(), "rb-roles-")));
const configDirOf = (data: string) => join(data, "roamblocks");
function writeJson(file: string, value: unknown) {
	mkdirSync(dirname(file), { recursive: true });
	writeFileSync(file, JSON.stringify(value));
}
function writeConfig(data: string, value: unknown) {
	writeJson(join(configDirOf(data), "config.json"), value);
}
function fixture(t: TestContext) {
	const data = dataDir();
	t.after(() => rmSync(data, { recursive: true, force: true }));
	return { data, configDir: configDirOf(data) };
}

test("主聊与监听的模型入口消费同一解析结果，并按各自角色校验", async (t) => {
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
});

test("旧的 grantFor 兼容无顶层 provider/model、只配置监听角色的情况", (t) => {
	const { data } = fixture(t);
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
