import { createHash } from "node:crypto";
import { existsSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { isDeepStrictEqual } from "node:util";
import {
	type Ctx,
	callerKeyOf,
	type PersonId,
	type PiRoamPrincipal,
	sessionOf,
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
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { release } from "./release.ts";

export type Target = { owner: string; botId: string; projectId: string };
type Root = Ctx<PiRoamPrincipal>;
export type Grant = Target & { folder: string; provider: string; model: string };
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
	const { project: folder, provider, model } = read(join(data, "roamblocks", "config.json"));
	if (
		typeof provider !== "string" ||
		!provider ||
		typeof model !== "string" ||
		!model ||
		typeof folder !== "string" ||
		/^[/\\]{2}/.test(folder) ||
		join(folder, ".local", "pi-roam") !== data ||
		realpathSync(folder) !== folder
	)
		throw Error("项目 Bot 授权已变化");
	return { owner, botId, projectId, folder, provider, model };
}

// Query the actual provider definition, including model-specific endpoint overrides. No sign-in or inference.
export async function localModel(root: Root, grant: Grant, listener?: WorkspaceId): Promise<ModelChoice> {
	const offers = await root.get(SessionModels, {
		workspace: listener ?? (grant.projectId as WorkspaceId),
		agents: listener ? "own" : "new",
	});
	await until(offers.complete, Boolean, root);
	if (!offers.list || !offers.definition) throw Error("无法核对本机模型");
	const matches = (await offers.list({}, root)).filter((p) => p.name === grant.provider);
	const model = matches[0]?.models.find((m) => m.model === grant.model);
	if (matches.length !== 1 || !model) throw Error("本机模型已变化");
	const choice = { provider: matches[0].provider, model: model.model };
	const def = (await offers.definition(choice, root)) as { id: string; baseUrl: string; api: string };
	const endpoint = /^http:\/\/127\.0\.0\.1:([1-9]\d{0,4})\/v1\/?$/.exec(def?.baseUrl);
	if (
		def?.id !== grant.model ||
		!["openai-completions", "openai-responses"].includes(def.api) ||
		!endpoint ||
		Number(endpoint[1]) > 65535
	)
		throw Error("监听只允许本机模型");
	return { ...choice, thinking: model.reasoning ? "max" : "off" };
}

type Binding = Grant & { session: WorkspaceId; agentThing: string; providerId: string };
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
		const row: Binding = { ...grant, session, agentThing: answer.agentThing, providerId: model.provider };
		const raw = JSON.stringify(row);
		writeFileSync(file, raw, { flag: "wx", mode: 0o600, flush: true });
		writeFileSync(receipt, digest(raw), { flag: "a", flush: true });
	}
	let pending = creating.get(file);
	if (!pending && allowCreate) {
		pending = create().finally(() => creating.delete(file));
		creating.set(file, pending);
	}
	await pending;
	root.abortSignal?.throwIfAborted();
	function checked() {
		if (!existsSync(file) || !existsSync(receipt) || realpathSync(file) !== file || realpathSync(receipt) !== receipt)
			throw Error("监听会话绑定缺失");
		const raw = readFileSync(file, "utf8");
		if (digest(raw) !== readFileSync(receipt, "utf8")) throw Error("监听会话绑定已变化");
		const row = JSON.parse(raw) as Binding;
		if (
			Object.entries(grant).some(([key, value]) => row[key as keyof Grant] !== value) ||
			!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(row.session) ||
			row.session === grant.botId ||
			!row.agentThing ||
			!row.providerId ||
			existsSync(join(data, "roamblocks", "task-sessions", `${row.session}.json`))
		)
			throw Error("监听会话绑定异常");
		return row;
	}
	const row = checked();
	return {
		...row,
		recheck() {
			if (!isDeepStrictEqual(checked(), row) || !isDeepStrictEqual(grantFor(data, grant), grant))
				throw Error("监听会话授权已变化");
		},
	};
}
