import { timingSafeEqual } from "node:crypto";
import { mkdirSync, writeFileSync, readFileSync, realpathSync } from "node:fs";
import { join } from "node:path";
import {
	allow,
	constant,
	contribute,
	defineFacet,
	deny,
	forbidden,
	NO_THING,
	sessionOf,
	ShareList,
	ThingsList,
	until,
	Workspace,
	withTicks,
	type Ctx,
	type PiRoamPrincipal,
	type SessionId,
	type WorkspaceId,
	type PersonId,
} from "@earendil-works/pi-roam/v1";
import { ThisDevice, type MachineId } from "@earendil-works/pi-roam/v1/environments";
import { SessionModels } from "@earendil-works/pi-roam/v1/providers";
import {
	callerKey,
	makeWorkspace,
	OneThing,
	OwnerAccess,
	ServerRuntime,
	SessionAccess,
	Things,
} from "@earendil-works/pi-roam/v1/server";
import { AgentKind, ROOT_MAIN, SessionControl, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { type ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import { Bridge, Task, Receipt } from "./contract.ts";
import { bridgePlugin } from "./plugin.ts";
import { projectFile } from "./files.ts";
import { launch } from "./launch.ts";

type Identity = {
	session: SessionId;
	owner: PersonId;
	agent: string;
	folder: string;
	model: ModelChoice;
	machine: MachineId;
	parent: WorkspaceId;
};
type Active = {
	identity: Identity;
	request: string;
	write: boolean;
	paths: string[];
	changed: Set<string>;
	expires: number;
};
function requireValid(value: unknown) {
	if (!value) throw forbidden("Mio 原生授权无效");
}
function authorize(key: string) {
	const config = process.env.MIO_BRIDGE_KEY;
	requireValid(
		config &&
			config.length >= 32 &&
			key.length === config.length &&
			timingSafeEqual(Buffer.from(key), Buffer.from(config)),
	);
}
function local(url: string) {
	return /^http:\/\/127\.0\.0\.1:[1-9]\d{0,4}\/v1\/?$/.test(url);
}
// Desktop-managed Pi uses only the exact local model rows projected into its own models.json.
// Keep the legacy /v1 and explicit HTTPS policy unchanged for externally configured runtimes.
function managedRoutes(dataDir: string): Set<string> | undefined {
	if (process.env.MIO_MANAGED_LOCAL_MODELS !== "1") return;
	const file = join(dataDir, "models.json");
	const routes = new Set<string>();
	try {
		requireValid(realpathSync.native(file) === file);
		const { providers } = JSON.parse(readFileSync(file, "utf8")) as {
			providers: Record<
				string,
				{
					baseUrl: string;
					models: { id: string; api: string; baseUrl: string }[];
				}
			>;
		};
		for (const [provider, entry] of Object.entries(providers))
			for (const model of entry.models) {
				const root = /^http:\/\/127\.0\.0\.1:([1-9]\d{0,4})(\/)?$/.exec(model.baseUrl);
				if (!(local(model.baseUrl) || (model.api === "anthropic-messages" && root && Number(root[1]) <= 65535)))
					continue;
				if (new URL(entry.baseUrl).origin !== new URL(model.baseUrl).origin) continue;
				routes.add(JSON.stringify([provider, model.id, model.api, model.baseUrl]));
			}
	} catch {
		return new Set();
	}
	return routes;
}
async function offers(ctx: Ctx<PiRoamPrincipal>, workspace: WorkspaceId, agents: "own" | "new", dataDir: string) {
	const models = await ctx.get(SessionModels, { workspace, agents });
	await until(models.complete, Boolean, ctx);
	const result = [];
	const routes = managedRoutes(dataDir);
	const configured = JSON.parse(process.env.MIO_NATIVE_MODELS ?? "[]") as {
		provider: string;
		model: string;
		api: string;
		baseUrl: string;
	}[];
	requireValid(models.list && models.definition && Array.isArray(configured));
	for (const group of await models.list!({}, ctx)) {
		for (const item of group.models) {
			const def = (await models.definition!({ provider: group.provider, model: item.model }, ctx)) as {
				baseUrl: string;
				api: string;
				provider: string;
				thinkingLevelMap?: Record<string, unknown>;
			};
			const explicitlyAllowed = configured.some(
				(allowed) =>
					allowed.provider === group.provider &&
					allowed.model === item.model &&
					allowed.api === def.api &&
					allowed.baseUrl === def.baseUrl,
			);
			const supported = ["openai-completions", "openai-responses", "anthropic-messages"].includes(def.api);
			if (
				supported &&
				(routes
					? routes.has(JSON.stringify([group.name, item.model, def.api, def.baseUrl]))
					: local(def.baseUrl) || (explicitlyAllowed && /^https:\/\/[^@?#]+$/.test(def.baseUrl)))
			) {
				result.push({
					provider: group.provider,
					model: item.model,
					api: def.api,
					providerType: def.provider,
					thinking: item.reasoning
						? ["off", "minimal", "low", "medium", "high", "xhigh", "max"].filter(
								(level) => level === "off" || def.thinkingLevelMap?.[level] !== null,
							)
						: ["off"],
					baseUrl: def.baseUrl,
				});
			}
		}
	}
	return result;
}
async function verify(ctx: Ctx<PiRoamPrincipal>, id: Identity, dataDir: string, update = false) {
	const { session, owner, parent, machine, folder, model } = id;
	const person = { kind: "person", person: owner, name: "Mio" } as const;
	const caller = callerKey(person);
	const access = await ctx.get(SessionAccess, { session, callerKey: caller });
	const answer = await until(access.answer, (v) => v !== undefined, ctx);
	requireValid(
		answer?.ticks.includes("send") && answer.ticks.includes("stop") && (!id.agent || answer.agentThing === id.agent),
	);
	const agentThing = answer!.agentThing;
	const here = await ctx.get(Workspace, { workspace: session });
	const state = (await here.info.watch(ctx)).value;
	requireValid(state.present && state.private && state.kind === SessionWorkspace.name && state.parent === parent);
	for (const thing of [NO_THING, agentThing]) {
		const share = await ctx.get(ShareList, { workspace: session, thing });
		const { rows } = (await share.list.watch(ctx)).value;
		requireValid(
			rows.some((row) => row.owner && row.party.kind === "person" && row.party.person === owner) &&
				rows.every(({ party }) =>
					party.kind === "person" ? party.person === owner : party.kind === "agent" && party.session === session,
				),
		);
	}
	const agents = await ctx.get(ThingsList, {
		workspace: session,
		kind: AgentKind.name,
		from: "",
	});
	const rows = (await agents.list.watch(ctx)).value.rows;
	requireValid(rows.length === 1 && rows[0].thing === agentThing);
	const agent = await ctx.get(AgentKind.contract, {
		workspace: session,
		thing: agentThing,
	});
	const location = (await agent.location.watch(ctx)).value;
	requireValid(
		location?.machine === machine &&
			location.folder === folder &&
			realpathSync.native(folder) === folder &&
			(await agent.main.watch(ctx)).value === ROOT_MAIN,
	);
	const settings = (await agent.settings.watch(ctx)).value.rows;
	requireValid(
		settings.every(
			(row) =>
				row.conversation === ROOT_MAIN &&
				(!row.location || (row.location.folder === folder && row.location.machine === machine)),
		),
	);
	const offered = (await offers(ctx, session, "own", dataDir)).find(
		(item) => item.provider === model.provider && item.model === model.model && item.thinking.includes(model.thinking),
	);
	requireValid(offered);
	const choice = (await agent.model.watch(ctx)).value;
	if (choice?.provider !== model.provider || choice.model !== model.model || choice.thinking !== model.thinking) {
		requireValid(update);
		const edit = withTicks(agent, "configure");
		requireValid(edit);
		await edit!.setModel({ conversation: ROOT_MAIN, model }, ctx);
	}
	return { agent: agentThing, baseUrl: offered!.baseUrl, api: offered!.api };
}

export default defineFacet((host) => {
	const active = new Map<string, Active>();
	contribute(host, bridgePlugin.id("managed"), (self) => {
		self.open(
			async () => launch(),
			async (stop) => {
				active.clear();
				await stop();
			},
		);
	});
	host.serve(
		Task,
		({ session }, _principal, _admitted, self) => {
			const runtime = self.registry(ServerRuntime);
			return {
				act: async (call, context) => {
					const job = active.get(session);
					requireValid(job && job.request === call.request && job.expires > Date.now());
					const current = job!;
					const { baseUrl, api } = await runtime.value.host.root(
						(root) => verify(root, current.identity, runtime.value.dataDir),
						context,
					);
					requireValid(
						active.get(session) === current && current.expires > Date.now() && !context.abortSignal?.aborted,
					);
					if (call.op === "check")
						return {
							model: current.identity.model,
							baseUrl,
							api,
							write: current.write,
							read: current.paths.length > 0,
						};
					requireValid(current.paths.length > 0);
					try {
						return projectFile(current.identity.folder, current.paths, current.write, call, current.changed);
					} catch {
						throw forbidden("Mio 项目工具拒绝访问");
					}
				},
			};
		},
		{
			admit: ({ session }, principal) =>
				constant(principal.kind === "worker" && principal.session === session ? allow({}) : deny("仅限本会话")),
		},
	);
	host.serve(
		Bridge,
		(_params, principal, _admitted, self) => {
			if (principal.kind !== "person") throw forbidden("仅限站长");
			const owner = principal.person;
			const runtime = self.registry(ServerRuntime);
			return {
				invoke: async ({ key, body, op }, ctx) => {
					authorize(key);
					return runtime.value.host.root(async (root) => {
						const things = await root.get(Things, {});
						const parent = await things.pi({}, root);
						const machine = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value as MachineId;
						requireValid(machine);
						if (op === "probe")
							return {
								owner,
								parent,
								machine,
								offers: await offers(root, parent, "new", runtime.value.dataDir),
							};
						const args = body as {
							session: SessionId;
							folder: string;
							model: ModelChoice;
							request: string;
							paths: string[];
							write: boolean;
							text: string;
							agent: string;
						};
						const { session, folder, model, request } = args;
						if (op === "create") {
							const result = await makeWorkspace(
								things,
								SessionWorkspace,
								{
									workspace: parent,
									name: "Mio",
									by: { kind: "person", person: owner },
									input: {
										shared: false,
										model,
										location: { kind: "folder", location: { machine, folder } },
									},
								},
								root,
							);
							const id = sessionOf(result.workspace);
							const verified = await verify(
								root,
								{
									owner,
									parent,
									machine,
									session: id,
									agent: "",
									folder,
									model,
								},
								runtime.value.dataDir,
							);
							const dir = join(runtime.value.dataDir, "mio-bridge");
							mkdirSync(dir, { recursive: true, mode: 0o700 });
							requireValid(realpathSync.native(dir) === dir);
							writeFileSync(join(dir, id), verified.agent, {
								flag: "wx",
								mode: 0o600,
								flush: true,
							});
							return { session: id, agent: verified.agent };
						}
						requireValid(
							/^[a-f0-9-]{36}$/.test(session) &&
								readFileSync(join(runtime.value.dataDir, "mio-bridge", session), "utf8") === args.agent,
						);
						const identity = {
							session,
							owner,
							parent,
							machine,
							folder,
							model,
							agent: args.agent,
						};
						const running = active.get(session);
						if (running && running.expires <= Date.now()) active.delete(session);
						if (op === "release") {
							requireValid(!running || running.request === request);
							active.delete(session);
							return { changed: [...(running?.changed ?? [])] };
						}
						await verify(
							root,
							identity,
							runtime.value.dataDir,
							op === "verify" && !running && (args as { update?: boolean }).update === true,
						);
						if (op === "verify") return { ok: true };
						if (op === "read") {
							if (running?.request === request && active.has(session)) running.expires = Date.now() + 30000;
							return (await root.get(Receipt, { session })).get({ request }, root);
						}
						if (op === "arm") {
							const receipt = await (await root.get(Receipt, { session })).get({ request }, root);
							requireValid(receipt === null);
							requireValid(
								!active.has(session) &&
									Array.isArray(args.paths) &&
									args.paths.every((path) => typeof path === "string") &&
									typeof args.write === "boolean" &&
									typeof request === "string",
							);
							active.set(session, {
								identity,
								request,
								paths: args.paths,
								write: args.write,
								changed: new Set(),
								expires: Date.now() + 30000,
							});
							return { ok: true };
						}
						requireValid(
							running?.request === request &&
								active.has(session) &&
								request.startsWith("inputs:plugin:" + bridgePlugin.name + ":"),
						);
						await (await root.get(SessionControl, { session })).send(
							{
								conversation: ROOT_MAIN,
								author: {
									kind: "plugin",
									plugin: bridgePlugin.name,
									name: "Mio",
								},
								requestId: request.slice(("inputs:plugin:" + bridgePlugin.name + ":").length),
								text: args.text,
								whenBusy: "followUp",
							},
							root,
						);
						return { ok: true };
					}, ctx);
				},
			};
		},
		{
			admit: (_params, principal, self) => {
				if (principal.kind !== "person") return constant(deny("仅限站长"));
				const owner = self.get(OwnerAccess, {
					callerKey: callerKey(principal),
				}).owner;
				return self.derive([owner], ([ok]) => (ok ? allow({}) : deny("仅限站长")));
			},
		},
	);
});
