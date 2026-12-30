import { createHash, randomUUID } from "node:crypto";
import { existsSync, lstatSync, readFileSync, realpathSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { isDeepStrictEqual } from "node:util";
import {
	type Ctx,
	callerKeyOf,
	type PersonId,
	type PiRoamPrincipal,
	sessionOf,
	type ThingId,
	ThingsList,
	until,
	Workspace,
	type WorkspaceId,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { MessagesKind } from "@earendil-works/pi-roam/v1/agent-to-agent";
import type { MachineId } from "@earendil-works/pi-roam/v1/environments";
import type { ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import { SessionModels } from "@earendil-works/pi-roam/v1/providers";
import { makeWorkspace, SessionAccess, Things } from "@earendil-works/pi-roam/v1/server";
import { AgentKind, ROOT_MAIN, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { release } from "./release.ts";
import {
	configuredModel,
	isLocalModelEndpoint,
	type ModelSetting,
	type Role,
	resolveFromOffers,
	type ThinkingLevel,
} from "./roles.ts";

export type Target = { owner: string; botId: string; projectId: string };
export type Root = Ctx<PiRoamPrincipal>;
export type Grant = Target & { folder: string; provider: string; model: string };
type ListenerSetting = {
	provider: string;
	model: string;
	thinking?: ThinkingLevel;
	resolvedThinking: ThinkingLevel;
};
const read = (file: string) => JSON.parse(readFileSync(file, "utf8"));
const digest = (bytes: string | Buffer) => createHash("sha256").update(bytes).digest("hex");
const listenerName = "RoamBlocks · 项目监听";

// Never resolve the monitor or the review CLI against a contact's checkout (which can be on any branch).
export function installedLoop(data: string) {
	const base = resolve(data, "..", "rb-releases");
	const state = read(join(base, "state.json"));
	const version = release.version;
	const folder = join(base, version);
	const manifest = join(folder, "manifest.json");
	if (state.installing || state.current !== version || realpathSync(manifest) !== manifest)
		throw Error("安装版本未确认");
	const raw = readFileSync(manifest, "utf8");
	if (digest(raw) !== state.builds[version]) throw Error("安装清单已变化");
	const { files, version: recorded } = JSON.parse(raw);
	if (recorded !== version) throw Error("安装清单不匹配");
	// Require the decision path even if the release list accidentally omitted a module.
	const required = [
		"monitor.mjs",
		"channels.mjs",
		"dispatch.mjs",
		"events.mjs",
		"cli.mjs",
		"RUNBOOK.md",
		"journal.mjs",
		"local.mjs",
		"flow.mjs",
		"operations.mjs",
		"review.mjs",
		"schedule.mjs",
		"checks.mjs",
		"ship.mjs",
		"publish.mjs",
	];
	for (const name of required) if (!Object.hasOwn(files, `github-loop/${name}`)) throw Error("安装清单缺少必要模块");
	// Include transitive dependencies shipped in the pinned build (coordinator, worktree and release gates).
	for (const key of Object.keys(files)) {
		if (
			!key.startsWith("github-loop/") &&
			!key.startsWith("coordinator/") &&
			!key.startsWith("scripts/") &&
			!key.startsWith("plugins/roamblocks-bunny/") &&
			!/^plugins\/roamblocks-home\/[^/]+\.ts$/.test(key)
		)
			continue;
		if (key.includes("..") || key.includes("\\")) throw Error("安装清单路径异常");
		const path = join(folder, key);
		if (realpathSync(path) !== path || digest(readFileSync(path)) !== files[key]) throw Error("安装文件已变化");
	}
	return { dir: join(folder, "github-loop"), problem: state.problem };
}

export function checkProjectGrant(data: string, { owner, botId, projectId }: Target) {
	const dir = join(data, "roamblocks");
	const grant = read(join(dir, "github-loop", "config.json"));
	if (
		grant.enabled !== true ||
		grant.repository !== "lmy414/RoamBlocks" ||
		!owner ||
		!botId ||
		!projectId ||
		grant.owner !== owner ||
		grant.botId !== botId ||
		grant.projectId !== projectId ||
		read(join(dir, "owner.json")).owner !== owner
	)
		throw Error("项目 Bot 授权已变化");
}

export function grantFor(data: string, { owner, botId, projectId }: Target): Grant {
	checkProjectGrant(data, { owner, botId, projectId });
	const config = read(join(data, "roamblocks", "config.json"));
	const { project: folder } = config;
	let provider = config.provider;
	let model = config.model;
	if (typeof provider !== "string" || !provider || typeof model !== "string" || !model) {
		try {
			const selected = configuredModel(config, { role: "listener", projectId }).setting;
			if (!selected) throw Error();
			provider = selected.provider;
			model = selected.model;
		} catch {
			throw Error("项目 Bot 授权已变化");
		}
	}
	if (
		typeof folder !== "string" ||
		/^[/\\]{2}/.test(folder) ||
		join(folder, ".local", "pi-roam") !== data ||
		realpathSync(folder) !== folder
	)
		throw Error("项目 Bot 授权已变化");
	return { owner, botId, projectId, folder, provider, model };
}

// 从真实 offers 与指定角色配置解析，并核对实际模型定义只指向本机。供监听、主聊与回归共用。
export async function chooseLocalModel(
	configDir: string,
	offers: unknown,
	definition: (choice: {
		provider: ModelChoice["provider"];
		model: ModelChoice["model"];
	}) => Promise<{ id: string; baseUrl: string; api: string }>,
	scope: { role: Role; projectId: string; sessionId?: string },
): Promise<ModelChoice> {
	const resolved = await resolveFromOffers({
		configDir,
		offers,
		role: scope.role,
		projectId: scope.projectId,
		sessionId: scope.sessionId,
	});
	const choice = {
		provider: resolved.provider as ModelChoice["provider"],
		model: resolved.model as ModelChoice["model"],
	};
	const def = await definition(choice);
	if (
		def?.id !== resolved.model ||
		!["openai-completions", "openai-responses"].includes(def.api) ||
		!isLocalModelEndpoint(def.baseUrl)
	)
		throw Error("只允许本机模型");
	return { ...choice, thinking: resolved.thinking as ModelChoice["thinking"] };
}

export function chooseListenerModel(
	configDir: string,
	offers: unknown,
	definition: (choice: {
		provider: ModelChoice["provider"];
		model: ModelChoice["model"];
	}) => Promise<{ id: string; baseUrl: string; api: string }>,
	scope: { projectId: string; sessionId?: string },
): Promise<ModelChoice> {
	return chooseLocalModel(configDir, offers, definition, { ...scope, role: "listener" });
}

// Query the actual provider definition, including model-specific endpoint overrides. No sign-in or inference.
export async function localModel(root: Root, grant: Grant, listener?: WorkspaceId): Promise<ModelChoice> {
	const offers = await root.get(SessionModels, {
		workspace: listener ?? (grant.projectId as WorkspaceId),
		agents: listener ? "own" : "new",
	});
	await until(offers.complete, Boolean, root);
	const lookup = offers.definition;
	if (!offers.list || !lookup) throw Error("无法核对本机模型");
	const providers = await offers.list({}, root);
	const configDir = join(grant.folder, ".local", "pi-roam", "roamblocks");
	return chooseListenerModel(
		configDir,
		providers,
		async (choice) => (await lookup(choice, root)) as { id: string; baseUrl: string; api: string },
		{ projectId: grant.projectId, sessionId: listener },
	);
}

const listenerConfigDir = (data: string) => join(data, "roamblocks");

type Binding = Grant & {
	session: WorkspaceId;
	agentThing: ThingId;
	providerId: string;
	listenerSetting?: ListenerSetting;
};
type ActiveSetting = {
	version: 1;
	session: string;
	agentThing: string;
	providerId: string;
	listenerSetting: ListenerSetting;
};
type AppliedModel = { provider: string; model: string; thinking: string };
const activeName = "listener.model.json";

const sameModel = (applied: AppliedModel | undefined, choice: ModelChoice) =>
	applied?.provider === String(choice.provider) &&
	applied.model === choice.model &&
	applied.thinking === String(choice.thinking ?? "off");

function readActive(dir: string, row: Binding): ActiveSetting | undefined {
	const file = join(dir, activeName);
	const info = lstatSync(file, { throwIfNoEntry: false });
	if (!info) return undefined;
	if (info.isSymbolicLink() || !info.isFile() || realpathSync(file) !== file || info.size > 4096)
		throw Error("监听会话绑定异常");
	let value: unknown;
	try {
		value = JSON.parse(readFileSync(file, "utf8"));
	} catch {
		throw Error("监听会话绑定异常");
	}
	const item = value as Partial<ActiveSetting>;
	const setting = item?.listenerSetting;
	if (
		!item ||
		item.version !== 1 ||
		item.session !== row.session ||
		item.agentThing !== row.agentThing ||
		typeof item.providerId !== "string" ||
		!item.providerId ||
		!setting ||
		typeof setting.provider !== "string" ||
		typeof setting.model !== "string" ||
		typeof setting.resolvedThinking !== "string"
	)
		throw Error("监听会话绑定异常");
	return item as ActiveSetting;
}

function writeActive(dir: string, row: Binding, choice: ModelChoice, setting: ModelSetting): void {
	const file = join(dir, activeName);
	const info = lstatSync(file, { throwIfNoEntry: false });
	if (info && (info.isSymbolicLink() || !info.isFile() || realpathSync(file) !== file))
		throw Error("监听会话绑定异常");
	const value: ActiveSetting = {
		version: 1,
		session: row.session,
		agentThing: row.agentThing,
		providerId: String(choice.provider),
		listenerSetting: {
			provider: setting.provider,
			model: setting.model,
			thinking: setting.thinking,
			resolvedThinking: choice.thinking,
		},
	};
	const tmp = join(dir, ".listener-model." + randomUUID() + ".tmp");
	try {
		writeFileSync(tmp, JSON.stringify(value), { flag: "wx", mode: 0o600, flush: true });
		renameSync(tmp, file);
	} catch (error) {
		try {
			rmSync(tmp, { force: true });
		} catch {
			/* preserve the original error */
		}
		throw error;
	}
}

async function inspectListenerModel(root: Root, row: Binding) {
	const agent = await root.get(AgentKind.contract, { workspace: sessionOf(row.session), thing: row.agentThing });
	const settings = await agent.settings.watch(root);
	const runs = await agent.conversations.watch(root);
	const current = settings.value.rows.find((item) => item.conversation === ROOT_MAIN)?.model ?? agent.model.value;
	return {
		agent,
		busy: runs.value.rows.some((item) => item.run.kind === "busy"),
		applied: current
			? {
					provider: String(current.provider),
					model: String(current.model),
					thinking: String(current.thinking ?? "off"),
				}
			: undefined,
	};
}

const creating = new Map<string, Promise<void>>();

// The exclusive reservation survives a crash. A missing or changed receipt must never select a different session.
export async function listenerFor(root: Root, data: string, grant: Grant, machine: MachineId, allowCreate: boolean) {
	const dir = join(data, "roamblocks", "github-loop");
	if (realpathSync(dir) !== dir) throw Error("监听目录不匹配");
	const file = join(dir, "listener.json");
	const receipt = join(dir, "listener.created");
	async function create() {
		if (existsSync(file) || existsSync(receipt)) return;
		// A name collision can stop a second creation after loss of both local files. Never adopt by name.
		const parent = await root.get(Workspace, { workspace: grant.projectId as WorkspaceId });
		const children = (await parent.children.watch(root)).value.rows;
		if (children.some((row) => row.kind === SessionWorkspace.name && row.name === listenerName))
			throw Error("监听会话绑定缺失");
		const model = await localModel(root, grant);
		const selected = configuredModel(read(join(listenerConfigDir(data), "config.json")), {
			role: "listener",
			projectId: grant.projectId,
		}).setting;
		const listenerSetting: ListenerSetting = selected
			? {
					provider: selected.provider,
					model: selected.model,
					thinking: selected.thinking,
					resolvedThinking: model.thinking,
				}
			: { provider: grant.provider, model: grant.model, resolvedThinking: model.thinking };
		const things = await root.get(Things, {});
		const by = { kind: "person", person: grant.owner as PersonId } as const;
		root.abortSignal?.throwIfAborted();
		if (!isDeepStrictEqual(grantFor(data, grant), grant)) throw Error("项目授权已变化");
		writeFileSync(receipt, "", { flag: "wx", mode: 0o600, flush: true });
		const { workspace: session } = await makeWorkspace(
			things,
			SessionWorkspace,
			{
				workspace: grant.projectId as WorkspaceId,
				name: listenerName,
				by,
				input: { shared: false, location: { kind: "folder", location: { machine, folder: grant.folder } }, model },
			},
			root,
		);
		// Disable Pi's inherited agent-to-agent network only here. A private inbox alone still permits outgoing sends.
		const networks = await root.get(ThingsList, { workspace: session, kind: MessagesKind.name, from: "" });
		const inherited = (await networks.list.watch(root)).value.rows.findLast((row) => !row.hidden);
		if (inherited) {
			const place = withTicks(await root.get(Workspace, { workspace: session }), "hide");
			if (!place || !inherited.from) throw Error("监听会话通信未隔离");
			await place.hideThing({ thing: inherited.thing, shown: false }, root);
		}
		const access = await root.get(SessionAccess, { session: sessionOf(session), callerKey: callerKeyOf(by) });
		const answer = await until(access.answer, (v) => v !== undefined, root);
		if (!answer) throw Error("监听会话创建结果不明");
		const row: Binding = {
			...grant,
			session,
			agentThing: answer.agentThing,
			providerId: model.provider,
			listenerSetting,
		};
		const raw = JSON.stringify(row);
		writeFileSync(file, raw, { flag: "wx", mode: 0o600, flush: true });
		writeFileSync(receipt, digest(raw), { flag: "a", flush: true });
	}
	const existed = existsSync(file) || existsSync(receipt);
	let pending = creating.get(file);
	if (!pending && allowCreate && !existed) {
		pending = create().finally(() => creating.delete(file));
		creating.set(file, pending);
	}
	await pending;
	root.abortSignal?.throwIfAborted();
	function checkedIdentity() {
		if (!existsSync(file) || !existsSync(receipt) || realpathSync(file) !== file || realpathSync(receipt) !== receipt)
			throw Error("监听会话绑定缺失");
		const raw = readFileSync(file, "utf8");
		if (digest(raw) !== readFileSync(receipt, "utf8")) throw Error("监听会话绑定已变化");
		const row = JSON.parse(raw) as Binding;
		if (
			row.owner !== grant.owner ||
			row.botId !== grant.botId ||
			row.projectId !== grant.projectId ||
			row.folder !== grant.folder ||
			!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(row.session) ||
			row.session === grant.botId ||
			!row.agentThing ||
			!row.providerId ||
			existsSync(join(data, "roamblocks", "task-sessions", `${row.session}.json`))
		)
			throw Error("监听会话绑定异常");
		return row;
	}
	function checked() {
		const row = checkedIdentity();
		const current = configuredModel(read(join(listenerConfigDir(data), "config.json")), {
			role: "listener",
			projectId: grant.projectId,
			sessionId: row.session,
		}).setting;
		const active = readActive(dir, row);
		const stored = active?.listenerSetting ?? row.listenerSetting;
		if (stored) {
			if (
				!current ||
				current.provider !== stored.provider ||
				current.model !== stored.model ||
				current.thinking !== stored.thinking
			)
				throw Error("监听会话绑定异常");
		} else if (row.provider !== grant.provider || row.model !== grant.model) throw Error("监听会话绑定异常");
		return { row, active };
	}
	// listener.json 固定会话身份。重绑只更新 listener.model.json，首次创建和重新打开的句柄都要核对它。
	function binding(row: Binding, model: string, providerId: string, thinking: ModelChoice["thinking"]) {
		const snapshot = checked();
		const setting = snapshot.active?.listenerSetting ?? row.listenerSetting;
		if (
			!isDeepStrictEqual(snapshot.row, row) ||
			(snapshot.active?.providerId ?? row.providerId) !== providerId ||
			(setting?.model ?? row.model) !== model ||
			(setting?.resolvedThinking ?? thinking) !== thinking
		)
			throw Error("监听会话授权已变化");
		return {
			...row,
			model,
			providerId,
			thinking,
			recheck() {
				if (!isDeepStrictEqual(checked(), snapshot) || !isDeepStrictEqual(grantFor(data, grant), grant))
					throw Error("监听会话授权已变化");
			},
		};
	}
	if (!existed) {
		const row = checkedIdentity();
		return binding(
			row,
			row.listenerSetting?.model ?? row.model,
			row.providerId,
			row.listenerSetting?.resolvedThinking ?? "off",
		);
	}
	const row = checkedIdentity();
	let choice: ModelChoice;
	let selected: ModelSetting | undefined;
	try {
		choice = await localModel(root, grant, row.session);
		selected = configuredModel(read(join(listenerConfigDir(data), "config.json")), {
			role: "listener",
			projectId: grant.projectId,
			sessionId: row.session,
		}).setting;
	} catch (error) {
		throw Error("监听会话绑定异常：" + (error instanceof Error ? error.message : "监听模型不可用"));
	}
	if (!selected) throw Error("监听会话绑定异常：监听模型未配置");
	const observed = await inspectListenerModel(root, row);
	const active = readActive(dir, row);
	const stored = active?.listenerSetting ?? row.listenerSetting;
	if (!sameModel(observed.applied, choice)) {
		// 只从已确认的模型切换。Pi 侧模型被清空或被改到第三个模型时，沿用 wake.test.ts 的拒投语义。
		if (
			observed.applied?.provider !== (active?.providerId ?? row.providerId) ||
			observed.applied.model !== (stored?.model ?? row.model) ||
			(stored && observed.applied.thinking !== stored.resolvedThinking)
		)
			throw Error("监听会话未授权：实际模型与绑定不符");
		if (!allowCreate) throw Error("监听会话绑定异常：监听模型配置已变化，等待重新绑定");
		const session = sessionOf(row.session);
		const access = await root.get(SessionAccess, {
			session,
			callerKey: callerKeyOf({ kind: "person", person: grant.owner as PersonId }),
		});
		const answer = await until(access.answer, (value) => value !== undefined, root);
		if (!answer || answer.agentThing !== row.agentThing || !answer.ticks.includes("configure"))
			throw Error("监听会话绑定异常：监听模型配置权限不可用");
		if (observed.busy) throw Error("监听会话绑定异常：监听会话正在执行，完成后重新绑定模型");
		const editor = withTicks(observed.agent, "configure");
		if (!editor) throw Error("监听会话绑定异常：不能调整监听模型");
		await editor.setModel({ conversation: ROOT_MAIN, model: choice }, root);
		const verified = await inspectListenerModel(root, row);
		if (verified.busy || !sameModel(verified.applied, choice)) throw Error("监听会话绑定异常：无法核实监听模型");
		writeActive(dir, row, choice, selected);
	} else if (stored) {
		if (
			stored.provider !== selected.provider ||
			stored.model !== selected.model ||
			stored.thinking !== selected.thinking
		) {
			if (!allowCreate) throw Error("监听会话绑定异常：监听模型配置已变化，等待重新绑定");
			writeActive(dir, row, choice, selected);
		}
	} else if (selected.provider !== row.provider || selected.model !== row.model) {
		if (!allowCreate) throw Error("监听会话绑定异常：监听模型配置已变化，等待重新绑定");
		writeActive(dir, row, choice, selected);
	}
	return binding(row, choice.model, String(choice.provider), choice.thinking);
}
