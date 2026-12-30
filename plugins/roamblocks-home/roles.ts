// 分角色模型配置与选型。只读配置、校验实际模型与档位、请求预算判定；不改权限、身份、任务或工作树。
// 配置文件为 <Pi 数据目录>/roamblocks/config.json，兼容旧的顶层 { provider, model }。
// 本文件位于插件根目录内，供插件入口、协调服务和本机配置命令共用，不依赖 Pi 运行时。
import { randomUUID } from "node:crypto";
import { chmodSync, existsSync, lstatSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

export const ROLES = ["main", "listener", "planner", "executor", "reviewer"] as const;
export type Role = (typeof ROLES)[number];
export const MODEL_THINKING_LEVELS = ["off", "minimal", "low", "medium", "high", "xhigh", "max"] as const;
export type ThinkingLevel = (typeof MODEL_THINKING_LEVELS)[number];
export type ModelSource = "explicit" | "session" | "project" | "global" | "legacy" | "auto";

export type ModelSetting = { provider: string; model: string; thinking?: ThinkingLevel };
export type ModelsConfig = {
	roles?: Partial<Record<Role, ModelSetting>>;
	projects?: Record<string, Partial<Record<Role, ModelSetting>>>;
	sessions?: Record<string, Partial<Record<Role, ModelSetting>>>;
	allowed?: { provider: string; model: string }[];
	autoSelect?: { enabled?: boolean; projects?: Record<string, boolean> };
};
export type AvailableModel = {
	provider: string;
	name?: string;
	model: string;
	reasoning: boolean;
	thinkingLevels: readonly ThinkingLevel[];
};
export type ResolvedModel = {
	provider: string;
	model: string;
	thinking: ThinkingLevel;
	role: Role;
	source: ModelSource;
};
export type SettingRequest = { role: Role; projectId?: string; sessionId?: string; explicit?: ModelSetting };
export type SelectedSetting = { setting?: ModelSetting; source?: ModelSource };
export type BudgetRequest = {
	role: Role;
	projectId?: string;
	sessionId?: string;
	taskId?: string;
	model: ResolvedModel;
	automatic: true;
};
export type BudgetDecision = { ok?: boolean; allowed?: boolean; reason?: string };
export type BudgetGate = (request: BudgetRequest) => BudgetDecision | Promise<BudgetDecision>;
export type ModelRequest = {
	configDir?: string;
	config?: Record<string, unknown>;
	catalog: readonly AvailableModel[];
	role: Role;
	projectId?: string;
	sessionId?: string;
	taskId?: string;
	explicit?: ModelSetting;
	auto?: boolean;
	budget?: BudgetGate;
};

export class ModelUnavailableError extends Error {
	constructor(message: string) {
		super(message);
		this.name = "ModelUnavailableError";
	}
}

const roleNames: Record<Role, string> = {
	main: "主聊",
	listener: "监听",
	planner: "统筹",
	executor: "执行",
	reviewer: "审查",
};
const MODELS_KEYS = ["roles", "projects", "sessions", "allowed", "autoSelect"];
const LOCAL_ENDPOINT = /^http:\/\/127\.0\.0\.1:([1-9]\d{0,4})\/v1\/?$/;

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function text(value: unknown, where: string): string {
	if (
		typeof value !== "string" ||
		!value.trim() ||
		value !== value.trim() ||
		value.length > 200 ||
		!value.isWellFormed() ||
		/[\p{Cc}\p{Zl}\p{Zp}]/u.test(value)
	)
		throw new ModelUnavailableError(where + "无效");
	return value;
}

function parseThinking(value: unknown, where: string): ThinkingLevel {
	if (typeof value !== "string" || !(MODEL_THINKING_LEVELS as readonly string[]).includes(value))
		throw new ModelUnavailableError(where + "无效");
	return value as ThinkingLevel;
}

export function parseModelSetting(value: unknown, where = "模型设置"): ModelSetting {
	if (!isRecord(value)) throw new ModelUnavailableError(where + "需填写 provider 和 model");
	for (const key of Object.keys(value))
		if (key !== "provider" && key !== "model" && key !== "thinking")
			throw new ModelUnavailableError(where + "包含未知字段");
	const provider = text(value.provider, where + "的 provider");
	const model = text(value.model, where + "的 model");
	const result: ModelSetting = { provider, model };
	if (value.thinking !== undefined) result.thinking = parseThinking(value.thinking, where + "的推理档位");
	return result;
}

function parseRoleMap(value: unknown, where: string): Partial<Record<Role, ModelSetting>> {
	if (!isRecord(value)) throw new ModelUnavailableError(where + "配置格式不正确");
	const result: Partial<Record<Role, ModelSetting>> = {};
	for (const [role, setting] of Object.entries(value)) {
		if (!(ROLES as readonly string[]).includes(role)) throw new ModelUnavailableError(where + "包含未知角色");
		result[role as Role] = parseModelSetting(setting, where + "的" + role);
	}
	return result;
}

export function parseModelsConfig(raw: unknown): ModelsConfig {
	if (raw === undefined || raw === null) return {};
	if (!isRecord(raw)) throw new ModelUnavailableError("模型配置格式不正确");
	for (const key of Object.keys(raw))
		if (!MODELS_KEYS.includes(key)) throw new ModelUnavailableError("模型配置包含未知字段");
	const models: ModelsConfig = {};
	if (raw.roles !== undefined) {
		const roles = parseRoleMap(raw.roles, "全局");
		if (Object.keys(roles).length) models.roles = roles;
	}
	if (raw.projects !== undefined) {
		if (!isRecord(raw.projects)) throw new ModelUnavailableError("项目模型配置格式不正确");
		const projects: Record<string, Partial<Record<Role, ModelSetting>>> = {};
		for (const [project, value] of Object.entries(raw.projects)) {
			const key = text(project, "项目编号");
			const roles = parseRoleMap(value, "项目 " + key);
			if (Object.keys(roles).length) projects[key] = roles;
		}
		if (Object.keys(projects).length) models.projects = projects;
	}
	if (raw.sessions !== undefined) {
		if (!isRecord(raw.sessions)) throw new ModelUnavailableError("会话模型配置格式不正确");
		const sessions: Record<string, Partial<Record<Role, ModelSetting>>> = {};
		for (const [session, value] of Object.entries(raw.sessions)) {
			const key = text(session, "会话编号");
			const roles = parseRoleMap(value, "会话 " + key);
			if (Object.keys(roles).length) sessions[key] = roles;
		}
		if (Object.keys(sessions).length) models.sessions = sessions;
	}
	if (raw.allowed !== undefined) {
		if (!Array.isArray(raw.allowed) || raw.allowed.length > 100)
			throw new ModelUnavailableError("允许使用的模型配置格式不正确");
		const allowed: { provider: string; model: string }[] = [];
		const seen = new Set<string>();
		for (const item of raw.allowed) {
			let provider: string;
			let model: string;
			if (typeof item === "string") {
				const slash = item.indexOf("/");
				if (slash <= 0 || slash === item.length - 1)
					throw new ModelUnavailableError("允许使用的模型需写 provider/model");
				provider = text(item.slice(0, slash), "允许使用的模型的 provider");
				model = text(item.slice(slash + 1), "允许使用的模型的 model");
			} else {
				const setting = parseModelSetting(item, "允许使用的模型");
				if (setting.thinking !== undefined) throw new ModelUnavailableError("允许使用的模型不填写推理档位");
				provider = setting.provider;
				model = setting.model;
			}
			const key = provider + "\0" + model;
			if (seen.has(key)) continue;
			seen.add(key);
			allowed.push({ provider, model });
		}
		models.allowed = allowed;
	}
	if (raw.autoSelect !== undefined) {
		if (typeof raw.autoSelect === "boolean") models.autoSelect = { enabled: raw.autoSelect };
		else if (isRecord(raw.autoSelect)) {
			for (const key of Object.keys(raw.autoSelect))
				if (key !== "enabled" && key !== "projects") throw new ModelUnavailableError("自动选型配置包含未知字段");
			const auto: NonNullable<ModelsConfig["autoSelect"]> = {};
			if (raw.autoSelect.enabled !== undefined) {
				if (typeof raw.autoSelect.enabled !== "boolean") throw new ModelUnavailableError("自动选型授权格式不正确");
				auto.enabled = raw.autoSelect.enabled;
			}
			if (raw.autoSelect.projects !== undefined) {
				if (!isRecord(raw.autoSelect.projects)) throw new ModelUnavailableError("项目自动选型授权格式不正确");
				const projects: Record<string, boolean> = {};
				for (const [project, value] of Object.entries(raw.autoSelect.projects)) {
					const key = text(project, "项目编号");
					if (typeof value !== "boolean") throw new ModelUnavailableError("项目自动选型授权格式不正确");
					projects[key] = value;
				}
				if (Object.keys(projects).length) auto.projects = projects;
			}
			if (Object.keys(auto).length) models.autoSelect = auto;
		} else throw new ModelUnavailableError("自动选型配置格式不正确");
	}
	return models;
}

export function legacyModel(raw: Record<string, unknown>): ModelSetting | undefined {
	if (raw.provider === undefined && raw.model === undefined) return undefined;
	if (typeof raw.provider !== "string" || typeof raw.model !== "string")
		throw new ModelUnavailableError("本机模型配置不完整");
	const value: Record<string, unknown> = { provider: raw.provider, model: raw.model };
	if (raw.thinking !== undefined) value.thinking = raw.thinking;
	return parseModelSetting(value, "本机模型配置");
}

export function readRawConfig(configDir: string): Record<string, unknown> {
	const dir = resolve(configDir);
	const dirInfo = lstatSync(dir, { throwIfNoEntry: false });
	if (dirInfo && (dirInfo.isSymbolicLink() || !dirInfo.isDirectory()))
		throw new ModelUnavailableError("本机配置目录不可用");
	const file = join(dir, "config.json");
	const info = lstatSync(file, { throwIfNoEntry: false });
	if (!info) return {};
	if (info.isSymbolicLink() || !info.isFile() || info.size > 1024 * 1024)
		throw new ModelUnavailableError("本机配置不可用");
	let value: unknown;
	try {
		value = JSON.parse(readFileSync(file, "utf8"));
	} catch {
		throw new ModelUnavailableError("本机配置格式无法读取");
	}
	if (!isRecord(value)) throw new ModelUnavailableError("本机配置格式不正确");
	return value;
}

export function readModelsConfig(configDir: string): ModelsConfig {
	return parseModelsConfig(readRawConfig(configDir).models);
}

export function configuredModel(raw: Record<string, unknown>, request: SettingRequest): SelectedSetting {
	const models = parseModelsConfig(raw.models);
	return selectSetting(models, legacyModel(raw), request);
}

export function selectSetting(
	models: ModelsConfig,
	legacy: ModelSetting | undefined,
	request: SettingRequest,
): SelectedSetting {
	if (request.explicit !== undefined)
		return { setting: parseModelSetting(request.explicit, "指定模型"), source: "explicit" };
	const { role, projectId, sessionId } = request;
	const session = sessionId ? models.sessions?.[sessionId]?.[role] : undefined;
	if (session) return { setting: { ...session }, source: "session" };
	const project = projectId ? models.projects?.[projectId]?.[role] : undefined;
	if (project) return { setting: { ...project }, source: "project" };
	const global = models.roles?.[role];
	if (global) return { setting: { ...global }, source: "global" };
	if (legacy) return { setting: { ...legacy }, source: "legacy" };
	return {};
}

export function autoSelectAllowed(models: ModelsConfig, projectId?: string): boolean {
	if (!models.autoSelect) return false;
	const specific = projectId ? models.autoSelect.projects?.[projectId] : undefined;
	return specific ?? models.autoSelect.enabled === true;
}

export function isLocalModelEndpoint(url: unknown): boolean {
	if (typeof url !== "string") return false;
	const match = LOCAL_ENDPOINT.exec(url);
	return !!match && Number(match[1]) <= 65535;
}

export function supportedThinkingLevels(reasoning: boolean, map?: unknown): ThinkingLevel[] {
	if (!reasoning) return ["off"];
	const blocked = isRecord(map) ? map : {};
	return MODEL_THINKING_LEVELS.filter((level) => level === "off" || blocked[level] !== null);
}

function readJsonFile(file: string, label: string): unknown {
	const info = lstatSync(file, { throwIfNoEntry: false });
	if (!info) return undefined;
	if (info.isSymbolicLink() || !info.isFile() || info.size > 1024 * 1024)
		throw new ModelUnavailableError(label + "不可用");
	try {
		return JSON.parse(readFileSync(file, "utf8"));
	} catch {
		throw new ModelUnavailableError(label + "格式无法读取");
	}
}

export function catalogFromModelsJson(configDir: string): AvailableModel[] {
	const dataDir = dirname(resolve(configDir));
	const value = readJsonFile(join(dataDir, "models.json"), "本机模型清单");
	if (value === undefined) throw new ModelUnavailableError("尚未配置本机模型清单");
	if (!isRecord(value) || !isRecord(value.providers)) throw new ModelUnavailableError("本机模型清单不可用");
	const catalog: AvailableModel[] = [];
	for (const [provider, config] of Object.entries(value.providers)) {
		if (!provider || !isRecord(config) || !Array.isArray(config.models)) continue;
		if (typeof config.apiKey !== "string" || !config.apiKey || config.apiKey.startsWith("!")) continue;
		if (!isLocalModelEndpoint(config.baseUrl)) continue;
		for (const entry of config.models) {
			if (!isRecord(entry) || typeof entry.id !== "string" || !entry.id) continue;
			const base = typeof entry.baseUrl === "string" ? entry.baseUrl : config.baseUrl;
			const api = typeof entry.api === "string" ? entry.api : config.api;
			if (!isLocalModelEndpoint(base)) continue;
			if (api !== "openai-responses" && api !== "openai-completions") continue;
			const reasoning = entry.reasoning === true;
			catalog.push({
				provider,
				name: provider,
				model: entry.id,
				reasoning,
				thinkingLevels: supportedThinkingLevels(reasoning, entry.thinkingLevelMap),
			});
		}
	}
	return catalog;
}

export function catalogFromOffers(rows: unknown): AvailableModel[] {
	if (!Array.isArray(rows)) throw new ModelUnavailableError("无法核对本机模型");
	const catalog: AvailableModel[] = [];
	for (const row of rows) {
		if (!isRecord(row) || typeof row.provider !== "string" || !Array.isArray(row.models)) continue;
		const provider = row.provider;
		const name = typeof row.name === "string" && row.name ? row.name : undefined;
		for (const item of row.models) {
			if (!isRecord(item) || typeof item.model !== "string" || !item.model) continue;
			const reasoning = item.reasoning === true;
			let levels = supportedThinkingLevels(reasoning, item.thinkingLevelMap);
			if (Array.isArray(item.thinkingLevels))
				levels = levels.filter((level) => (item.thinkingLevels as unknown[]).includes(level));
			catalog.push({ provider, name, model: item.model, reasoning, thinkingLevels: levels });
		}
	}
	return catalog;
}

function defaultThinking(entry: AvailableModel): ThinkingLevel {
	if (!entry.reasoning) return "off";
	const levels = entry.thinkingLevels.filter((level) => level !== "off");
	if (levels.includes("max")) return "max";
	return levels.at(-1) ?? "off";
}

function allowedByConfig(models: ModelsConfig, entry: AvailableModel, setting: ModelSetting): boolean {
	if (models.allowed === undefined) return true;
	return models.allowed.some(
		(item) =>
			item.model === entry.model &&
			(item.provider === entry.provider || item.provider === entry.name || item.provider === setting.provider),
	);
}

export function validateModelSelection(
	models: ModelsConfig,
	settingInput: unknown,
	catalog: readonly AvailableModel[],
	context: { role: Role; source: ModelSource },
): ResolvedModel {
	const setting = parseModelSetting(settingInput, roleNames[context.role] + "模型");
	const matches = catalog.filter(
		(entry) =>
			entry.model === setting.model && (entry.provider === setting.provider || entry.name === setting.provider),
	);
	if (!matches.length)
		throw new ModelUnavailableError(
			roleNames[context.role] + "模型 " + setting.provider + "/" + setting.model + " 在本机不可用",
		);
	if (matches.length > 1)
		throw new ModelUnavailableError(
			roleNames[context.role] + "模型 " + setting.provider + "/" + setting.model + " 匹配不唯一",
		);
	const entry = matches[0]!;
	if (!allowedByConfig(models, entry, setting))
		throw new ModelUnavailableError(
			roleNames[context.role] + "模型 " + setting.provider + "/" + setting.model + " 不在允许清单内",
		);
	let thinking: ThinkingLevel;
	if (setting.thinking !== undefined) {
		if (!entry.thinkingLevels.includes(setting.thinking))
			throw new ModelUnavailableError(
				"模型 " + setting.provider + "/" + setting.model + " 不支持推理档位 " + setting.thinking,
			);
		thinking = setting.thinking;
	} else thinking = defaultThinking(entry);
	return {
		provider: entry.provider,
		model: entry.model,
		thinking,
		role: context.role,
		source: context.source,
	};
}

function budgetReason(reason: unknown): string {
	if (typeof reason !== "string") return "预算不允许";
	return (
		reason
			.replace(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu, " ")
			.trim()
			.slice(0, 160) || "预算不允许"
	);
}

async function autoSelectModel(input: ModelRequest, models: ModelsConfig): Promise<ResolvedModel> {
	if (!models.allowed || !models.allowed.length) throw new ModelUnavailableError("未设置允许使用的模型，不能自动选型");
	if (!input.budget) throw new ModelUnavailableError("缺少预算判定，不能自动选型");
	const reasons: string[] = [];
	for (const item of models.allowed) {
		let resolved: ResolvedModel;
		try {
			resolved = validateModelSelection(models, item, input.catalog, { role: "executor", source: "auto" });
		} catch (error) {
			if (error instanceof ModelUnavailableError) {
				reasons.push(error.message);
				continue;
			}
			throw error;
		}
		let decision: BudgetDecision;
		try {
			decision = await input.budget({
				role: "executor",
				projectId: input.projectId,
				sessionId: input.sessionId,
				taskId: input.taskId,
				model: resolved,
				automatic: true,
			});
		} catch {
			throw new ModelUnavailableError("预算判定不可用，不能自动选型");
		}
		if (decision?.ok === true || decision?.allowed === true) return resolved;
		reasons.push(resolved.provider + "/" + resolved.model + "：" + budgetReason(decision?.reason));
	}
	throw new ModelUnavailableError(
		"没有预算内的可用执行模型" + (reasons.length ? "（" + reasons.join("；").slice(0, 320) + "）" : ""),
	);
}

export async function resolveModel(input: ModelRequest): Promise<ResolvedModel> {
	let raw: Record<string, unknown> | undefined = input.config;
	if (raw === undefined) {
		if (!input.configDir) throw new ModelUnavailableError("缺少模型配置入口");
		raw = readRawConfig(input.configDir);
	}
	if (!isRecord(raw)) throw new ModelUnavailableError("本机配置需核对");
	const models = parseModelsConfig(raw.models);
	const legacy = legacyModel(raw);
	const selected = selectSetting(models, legacy, {
		role: input.role,
		projectId: input.projectId,
		sessionId: input.sessionId,
		explicit: input.explicit,
	});
	if (selected.setting) {
		const locked = selected.source === "explicit" || selected.source === "session" || selected.source === "project";
		// 自动选型只服务执行会话，且不能更换站长明确指定或项目/会话覆盖的模型。
		if (input.role === "executor" && input.auto === true && !locked) {
			if (autoSelectAllowed(models, input.projectId)) return autoSelectModel(input, models);
		}
		return validateModelSelection(models, selected.setting, input.catalog, {
			role: input.role,
			source: selected.source ?? "global",
		});
	}
	if (input.role === "executor" && input.auto === true) {
		if (autoSelectAllowed(models, input.projectId)) return autoSelectModel(input, models);
		throw new ModelUnavailableError("未授权自动选型，且未配置执行模型");
	}
	throw new ModelUnavailableError(roleNames[input.role] + "尚未配置可用模型");
}

export async function resolveFromOffers(
	input: Omit<ModelRequest, "catalog"> & { offers: unknown },
): Promise<ResolvedModel> {
	const { offers, ...rest } = input;
	return resolveModel({ ...rest, catalog: catalogFromOffers(offers) });
}

export function resolveExecutorModel(input: Omit<ModelRequest, "role">): Promise<ResolvedModel> {
	return resolveModel({ ...input, role: "executor" });
}

export function resolveReviewerModel(input: Omit<ModelRequest, "role">): Promise<ResolvedModel> {
	return resolveModel({ ...input, role: "reviewer" });
}

// task-rooms 建执行会话时消费：offers 是 SessionModels.list() 的行；自动选型需统筹传入 auto:true 与预算判定。
export function resolveExecutorFromOffers(
	input: Omit<ModelRequest, "role" | "catalog" | "configDir"> & { configDir?: string; offers: unknown },
): Promise<ResolvedModel> {
	const { offers, ...rest } = input;
	return resolveModel({ ...rest, role: "executor", catalog: catalogFromOffers(offers) });
}

// operations 审查入口消费：offers 可换成 catalogFromModelsJson(configDir)；独立审查模型不跟随执行者切换。
export function resolveReviewerFromOffers(
	input: Omit<ModelRequest, "role" | "catalog" | "configDir"> & { configDir?: string; offers: unknown },
): Promise<ResolvedModel> {
	const { offers, ...rest } = input;
	return resolveModel({ ...rest, role: "reviewer", catalog: catalogFromOffers(offers) });
}

function modelsToRaw(models: ModelsConfig): Record<string, unknown> {
	const raw: Record<string, unknown> = {};
	if (models.roles && Object.keys(models.roles).length) raw.roles = models.roles;
	if (models.projects && Object.keys(models.projects).length) raw.projects = models.projects;
	if (models.sessions && Object.keys(models.sessions).length) raw.sessions = models.sessions;
	if (models.allowed !== undefined) raw.allowed = models.allowed;
	if (models.autoSelect && Object.keys(models.autoSelect).length) raw.autoSelect = models.autoSelect;
	return raw;
}

// 仅原子替换 config.json 的 models 字段，保留其他字段；拒绝符号链接和非普通文件。
export function updateModelsConfig(configDir: string, edit: (current: ModelsConfig) => ModelsConfig): ModelsConfig {
	const dir = resolve(configDir);
	let dirInfo = lstatSync(dir, { throwIfNoEntry: false });
	if (dirInfo) {
		if (dirInfo.isSymbolicLink() || !dirInfo.isDirectory()) throw new ModelUnavailableError("本机配置目录不可用");
	} else {
		mkdirSync(dir, { recursive: true, mode: 0o700 });
		dirInfo = lstatSync(dir, { throwIfNoEntry: false });
		if (!dirInfo || dirInfo.isSymbolicLink() || !dirInfo.isDirectory())
			throw new ModelUnavailableError("本机配置目录不可用");
	}
	const file = join(dir, "config.json");
	const info = lstatSync(file, { throwIfNoEntry: false });
	if (info && (info.isSymbolicLink() || !info.isFile() || info.size > 1024 * 1024))
		throw new ModelUnavailableError("本机配置不可用");
	let text: string | undefined;
	let raw: Record<string, unknown> = {};
	if (info) {
		try {
			text = readFileSync(file, "utf8");
			const parsed: unknown = JSON.parse(text);
			if (!isRecord(parsed)) throw new ModelUnavailableError("本机配置格式不正确");
			raw = parsed;
		} catch (error) {
			if (error instanceof ModelUnavailableError) throw error;
			throw new ModelUnavailableError("本机配置格式无法读取");
		}
	}
	const current = parseModelsConfig(raw.models);
	const next = parseModelsConfig(edit(current));
	const output: Record<string, unknown> = { ...raw };
	const models = modelsToRaw(next);
	if (Object.keys(models).length) output.models = models;
	else delete output.models;
	const tmp = join(dir, ".config." + randomUUID() + ".tmp");
	try {
		writeFileSync(tmp, JSON.stringify(output, null, 2) + "\n", { flag: "wx", mode: 0o600, flush: true });
		const currentText = existsSync(file) ? readFileSync(file, "utf8") : undefined;
		if (currentText !== text) throw new ModelUnavailableError("配置已变化，请重试");
		renameSync(tmp, file);
		try {
			chmodSync(file, 0o600);
		} catch {
			/* Windows 不保留 POSIX 权限位 */
		}
	} catch (error) {
		try {
			rmSync(tmp, { force: true });
		} catch {
			/* 临时文件清理失败不覆盖原错误 */
		}
		throw error;
	}
	return parseModelsConfig(readRawConfig(dir).models);
}
