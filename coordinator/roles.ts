// 分角色模型模块入口与本机配置命令。
// 使用本机 Node 26：node coordinator/roles.ts show --data <Pi 数据目录>
// 取消：node coordinator/roles.ts clear --data <目录> --scope global --role executor
// 命令只读写指定数据目录的 roamblocks/config.json，不改权限、身份、任务或工作树。
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import {
	catalogFromModelsJson,
	legacyModel,
	type ModelSetting,
	type ModelsConfig,
	ModelUnavailableError,
	parseModelSetting,
	parseModelsConfig,
	ROLES,
	type Role,
	readModelsConfig,
	readRawConfig,
	updateModelsConfig,
	validateModelSelection,
} from "../plugins/roamblocks-home/roles.ts";

export * from "../plugins/roamblocks-home/roles.ts";

const usage = `用法：
  node coordinator/roles.ts show --data <Pi 数据目录>
  node coordinator/roles.ts set --data <目录> --scope global|project|session --role <角色> --provider <名> --model <模型> [--thinking <档位>] [--project <编号>|--session <编号>]
  node coordinator/roles.ts clear --data <目录> --scope global|project|session --role <角色> [--project <编号>|--session <编号>]
  node coordinator/roles.ts allow --data <目录> --models <provider/model,...|none>
  node coordinator/roles.ts auto --data <目录> [--project <编号>] --on|--off
角色：${ROLES.join("、")}；推理档位：off、minimal、low、medium、high、xhigh、max。`;

type Flags = Record<string, string | boolean>;
const valueFlags = new Set([
	"--data",
	"--scope",
	"--role",
	"--provider",
	"--model",
	"--thinking",
	"--project",
	"--session",
	"--models",
]);
const boolFlags = new Set(["--on", "--off"]);

function parseFlags(args: string[]): Flags {
	const flags: Flags = {};
	for (let i = 0; i < args.length; i++) {
		const arg = args[i]!;
		if (valueFlags.has(arg)) {
			const value = args[i + 1];
			if (value === undefined || value.startsWith("--")) throw new ModelUnavailableError("参数缺少取值");
			const key = arg.slice(2);
			if (key in flags) throw new ModelUnavailableError("参数重复");
			flags[key] = value;
			i++;
		} else if (boolFlags.has(arg)) {
			const key = arg.slice(2);
			if (key in flags) throw new ModelUnavailableError("参数重复");
			flags[key] = true;
		} else throw new ModelUnavailableError("未知参数");
	}
	return flags;
}

function required(flags: Flags, name: string): string {
	const value = flags[name];
	if (typeof value !== "string" || !value) throw new ModelUnavailableError("缺少 --" + name);
	return value;
}

function optional(flags: Flags, name: string): string | undefined {
	const value = flags[name];
	if (value !== undefined && typeof value !== "string") throw new ModelUnavailableError("--" + name + " 缺少取值");
	return value || undefined;
}

function scopeKey(flags: Flags, scope: string): string | undefined {
	if (scope === "project") return required(flags, "project");
	if (scope === "session") return required(flags, "session");
	if (scope === "global") {
		if (flags.project !== undefined || flags.session !== undefined)
			throw new ModelUnavailableError("全局配置不接受 --project 或 --session");
		return undefined;
	}
	throw new ModelUnavailableError("--scope 只能是 global、project 或 session");
}

function roleOf(flags: Flags): Role {
	const role = required(flags, "role");
	if (!(ROLES as readonly string[]).includes(role)) throw new ModelUnavailableError("未知角色");
	return role as Role;
}

function setRole(
	current: ModelsConfig,
	scope: string,
	key: string | undefined,
	role: Role,
	setting: ModelSetting | undefined,
): ModelsConfig {
	if (scope === "global") {
		const roles = { ...(current.roles ?? {}) };
		if (setting) roles[role] = setting;
		else delete roles[role];
		const next: ModelsConfig = { ...current };
		if (Object.keys(roles).length) next.roles = roles;
		else delete next.roles;
		return next;
	}
	if (scope === "project") {
		const projects = { ...(current.projects ?? {}) };
		const roles = { ...(projects[key!] ?? {}) };
		if (setting) roles[role] = setting;
		else delete roles[role];
		if (Object.keys(roles).length) projects[key!] = roles;
		else delete projects[key!];
		const next: ModelsConfig = { ...current };
		if (Object.keys(projects).length) next.projects = projects;
		else delete next.projects;
		return next;
	}
	const sessions = { ...(current.sessions ?? {}) };
	const roles = { ...(sessions[key!] ?? {}) };
	if (setting) roles[role] = setting;
	else delete roles[role];
	if (Object.keys(roles).length) sessions[key!] = roles;
	else delete sessions[key!];
	const next: ModelsConfig = { ...current };
	if (Object.keys(sessions).length) next.sessions = sessions;
	else delete next.sessions;
	return next;
}

async function main(args: string[]): Promise<number> {
	if (!args.length || args[0] === "help" || args[0] === "--help") {
		console.log(usage);
		return 0;
	}
	const command = args[0];
	const flags = parseFlags(args.slice(1));
	const data = resolve(required(flags, "data"));
	const configDir = resolve(data, "roamblocks");
	if (command === "show") {
		const raw = readRawConfig(configDir);
		const models = parseModelsConfig(raw.models);
		console.log(JSON.stringify({ models, legacy: legacyModel(raw) ?? null }, null, 2));
		return 0;
	}
	if (command === "set") {
		const scope = required(flags, "scope");
		const key = scopeKey(flags, scope);
		const role = roleOf(flags);
		const value: Record<string, unknown> = {
			provider: required(flags, "provider"),
			model: required(flags, "model"),
		};
		const thinking = optional(flags, "thinking");
		if (thinking !== undefined) value.thinking = thinking;
		const setting = parseModelSetting(value, "模型设置");
		const catalog = catalogFromModelsJson(configDir);
		const next = setRole(readModelsConfig(configDir), scope, key, role, setting);
		const resolved = validateModelSelection(next, setting, catalog, {
			role,
			source: scope === "project" ? "project" : scope === "session" ? "session" : "global",
		});
		const saved = updateModelsConfig(configDir, () => next);
		console.log(JSON.stringify({ ok: true, role, scope, key: key ?? null, resolved, saved }, null, 2));
		return 0;
	}
	if (command === "clear") {
		const scope = required(flags, "scope");
		const key = scopeKey(flags, scope);
		const role = roleOf(flags);
		const next = setRole(readModelsConfig(configDir), scope, key, role, undefined);
		const saved = updateModelsConfig(configDir, () => next);
		console.log(JSON.stringify({ ok: true, role, scope, key: key ?? null, saved }, null, 2));
		return 0;
	}
	if (command === "allow") {
		const raw = required(flags, "models");
		const catalog = catalogFromModelsJson(configDir);
		const current = readModelsConfig(configDir);
		let allowed: { provider: string; model: string }[] | undefined;
		if (raw !== "none") {
			allowed = [];
			const seen = new Set<string>();
			for (const token of raw
				.split(",")
				.map((v) => v.trim())
				.filter(Boolean)) {
				const slash = token.indexOf("/");
				if (slash <= 0 || slash === token.length - 1)
					throw new ModelUnavailableError("允许使用的模型需写 provider/model");
				const provider = parseModelSetting(
					{ provider: token.slice(0, slash), model: token.slice(slash + 1) },
					"允许使用的模型",
				);
				const identity = provider.provider + "\0" + provider.model;
				if (seen.has(identity)) continue;
				seen.add(identity);
				allowed.push({ provider: provider.provider, model: provider.model });
			}
		}
		const next: ModelsConfig = { ...current };
		if (allowed === undefined) delete next.allowed;
		else next.allowed = allowed;
		for (const item of allowed ?? [])
			validateModelSelection(next, item, catalog, { role: "executor", source: "auto" });
		const saved = updateModelsConfig(configDir, () => next);
		console.log(JSON.stringify({ ok: true, saved }, null, 2));
		return 0;
	}
	if (command === "auto") {
		const on = flags.on === true;
		const off = flags.off === true;
		if (on === off) throw new ModelUnavailableError("请指定 --on 或 --off 其中一项");
		const project = optional(flags, "project");
		const current = readModelsConfig(configDir);
		const auto: NonNullable<ModelsConfig["autoSelect"]> = { ...(current.autoSelect ?? {}) };
		if (project) {
			const projects = { ...(auto.projects ?? {}) };
			projects[project] = on;
			auto.projects = projects;
		} else auto.enabled = on;
		const saved = updateModelsConfig(configDir, () => ({ ...current, autoSelect: auto }));
		console.log(JSON.stringify({ ok: true, saved }, null, 2));
		return 0;
	}
	throw new ModelUnavailableError("未知命令");
}

const entry = process.argv[1] ? pathToFileURL(resolve(process.argv[1])).href : "";
if (entry && entry === import.meta.url) {
	main(process.argv.slice(2))
		.then((code) => {
			process.exitCode = code;
		})
		.catch((error: unknown) => {
			console.error(error instanceof Error ? error.message : "模型配置失败");
			process.exitCode = 1;
		});
}
