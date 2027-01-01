// Current Pi Roam models.json shape, limited to local OpenAI-compatible model providers.
import { createHash } from "node:crypto";
import { closeSync, fstatSync, lstatSync, openSync, readSync, realpathSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const bytesLimit = 2 * 1024 * 1024;
const loopback = /^http:\/\/127\.0\.0\.1:([1-9]\d{0,4})(?:\/(?:v1\/?)?)?$/;
const id = /^[\p{L}\p{N} ._/@:+()-]{1,160}$/u;
const headerName = /^[a-zA-Z0-9_-]{1,80}$/;
const record = (x) => x !== null && typeof x === "object" && !Array.isArray(x);
function modelOrigin(url, api) {
	const port = typeof url === "string" && loopback.exec(url)?.[1];
	if (!port || Number(port) > 65535) return;
	const origin = `http://127.0.0.1:${port}`;
	const suffix = url.slice(origin.length);
	if (
		(api === "openai-completions" && (suffix === "/v1" || suffix === "/v1/")) ||
		(api === "anthropic-messages" && (suffix === "" || suffix === "/" || suffix === "/v1" || suffix === "/v1/"))
	)
		return origin;
}
const modelName = (x) => typeof x === "string" && id.test(x);
const count = (x) => Number.isSafeInteger(x) && x > 0;
const samePath = (a, b) => (process.platform === "win32" ? a.toLowerCase() === b.toLowerCase() : a === b);

export function localPath(raw) {
	if (
		typeof raw !== "string" ||
		!path.isAbsolute(raw) ||
		raw.startsWith("//") ||
		raw.startsWith("\\\\") ||
		raw.split(/[\\/]/).some((part) => part === "." || part === "..") ||
		/[\u0000-\u001f]/.test(raw) ||
		(process.platform === "win32" && (!/^[A-Za-z]:[\\/]/.test(raw) || raw.slice(2).includes(":")))
	)
		throw Error("需要本机规范绝对路径");
	return path.resolve(raw);
}

export function canonicalPath(raw, type) {
	const target = localPath(raw);
	const real = localPath(realpathSync.native(target));
	const stat = lstatSync(target);
	if (
		!samePath(target, real) ||
		stat.isSymbolicLink() ||
		(type === "dir" ? !stat.isDirectory() : !stat.isFile() || (type === "file" && stat.nlink !== 1))
	)
		throw Error("拒绝联接或非预期本机路径");
	return real;
}

function readSource(raw) {
	const file = canonicalPath(raw, "file");
	if (path.basename(file).toLowerCase() !== "models.json") throw Error("需要 Pi 的 models.json 文件");
	const before = lstatSync(file, { bigint: true });
	const fd = openSync(file, "r");
	const bytes = Buffer.alloc(bytesLimit + 1);
	let n = 0;
	try {
		const opened = fstatSync(fd, { bigint: true });
		if (
			!opened.isFile() ||
			opened.nlink !== 1n ||
			opened.dev !== before.dev ||
			opened.ino !== before.ino ||
			opened.size > BigInt(bytesLimit)
		)
			throw Error("模型文件已变化或超过读取限制");
		while (n < bytes.length) {
			const received = readSync(fd, bytes, n, bytes.length - n, n);
			if (!received) break;
			n += received;
		}
		const after = lstatSync(canonicalPath(file, "file"), { bigint: true });
		if (
			n > bytesLimit ||
			after.dev !== opened.dev ||
			after.ino !== opened.ino ||
			after.mtimeNs !== opened.mtimeNs ||
			after.size !== BigInt(n)
		)
			throw Error("模型文件已变化或超过读取限制");
		// Pi 1.11.0 config/formats: JSONC line comments, trailing commas and UTF-8 BOM.
		const text = new TextDecoder().decode(bytes.subarray(0, n));
		const value = JSON.parse(
			text
				.replace(/"(?:\\.|[^"\\])*"|\/\/[^\n]*/g, (part) => (part.startsWith('"') ? part : ""))
				.replace(/"(?:\\.|[^"\\])*"|,(?=\s*[}\]])/g, (part) => (part.startsWith('"') ? part : "")),
		);
		if (!record(value?.providers)) throw Error("Pi 模型清单无效");
		return value.providers;
	} catch {
		throw Error("无法安全读取 Pi 模型清单");
	} finally {
		bytes.fill(0);
		closeSync(fd);
	}
}

const knownThinking = ["off", "minimal", "low", "medium", "high", "xhigh", "max"];
const costFields = ["input", "output", "cacheRead", "cacheWrite"];
const compatFlags = [
	"supportsStore",
	"supportsDeveloperRole",
	"supportsReasoningEffort",
	"supportsUsageInStreaming",
	"supportsStrictMode",
	"requiresToolResultName",
	"requiresAssistantAfterToolResult",
	"requiresThinkingAsText",
	"sendSessionAffinityHeaders",
	"forceAdaptiveThinking",
];

function connectionOptions(input) {
	return {
		...(typeof input.authHeader === "boolean" ? { authHeader: input.authHeader } : {}),
		...(record(input.compat)
			? {
					compat: Object.fromEntries(
						compatFlags
							.filter((field) => typeof input.compat[field] === "boolean")
							.map((field) => [field, input.compat[field]]),
					),
				}
			: {}),
	};
}

function modelMetadata(model, provider) {
	if (!record(model) || !modelName(model.id) || model.headers || model.apiKey || model.oauth) return;
	const baseUrl = model.baseUrl ?? provider.baseUrl;
	const api = model.api ?? provider.api;
	if (!modelOrigin(baseUrl, api)) return;
	const cost =
		record(model.cost) && costFields.every((field) => Number.isFinite(model.cost[field]) && model.cost[field] >= 0);
	const thinking = record(model.thinkingLevelMap)
		? Object.fromEntries(
				knownThinking
					.filter((k) => model.thinkingLevelMap[k] === null || knownThinking.includes(model.thinkingLevelMap[k]))
					.map((k) => [k, model.thinkingLevelMap[k]]),
			)
		: undefined;
	return {
		id: model.id,
		name: modelName(model.name) ? model.name : model.id,
		baseUrl,
		api,
		...(typeof model.reasoning === "boolean" ? { reasoning: model.reasoning } : {}),
		...(thinking && Object.keys(thinking).length ? { thinkingLevelMap: thinking } : {}),
		...(Array.isArray(model.input) &&
		model.input.length &&
		model.input.every((item) => ["text", "image"].includes(item))
			? { input: model.input }
			: {}),
		...(cost
			? {
					cost: Object.fromEntries(costFields.map((field) => [field, model.cost[field]])),
				}
			: {}),
		...(count(model.contextWindow) ? { contextWindow: model.contextWindow } : {}),
		...(count(model.maxTokens) ? { maxTokens: model.maxTokens } : {}),
		...connectionOptions(model),
	};
}

// Upstream commands and environment templates are not reinterpreted. No terminal, worker, or GUI inherits these values.
function literal(value) {
	return (
		typeof value === "string" &&
		!!value &&
		value === value.trim() &&
		value.length <= 8192 &&
		!value.startsWith("!") &&
		!/[\u0000-\u001f\u007f$]/.test(value)
	);
}
function entries(file) {
	const result = [];
	for (const [name, source] of Object.entries(readSource(file))) {
		if (
			!modelName(name) ||
			!record(source) ||
			source.oauth ||
			!Array.isArray(source.models) ||
			!modelOrigin(source.baseUrl, source.api) ||
			(source.apiKey !== undefined && !literal(source.apiKey)) ||
			(source.headers !== undefined &&
				(!record(source.headers) ||
					Object.entries(source.headers).some(
						([k, v]) =>
							!headerName.test(k) ||
							!literal(v) ||
							["host", "connection", "content-length", "transfer-encoding"].includes(k.toLowerCase()),
					)))
		)
			continue;
		const models = source.models.map((model) => modelMetadata(model, source)).filter(Boolean);
		// Credentials attached to the provider may never travel to a model's different port/path.
		if (
			!models.length ||
			models.some((model) => modelOrigin(model.baseUrl, model.api) !== modelOrigin(source.baseUrl, source.api)) ||
			new Set(models.map((model) => model.id)).size !== models.length
		)
			continue;
		const metadata = {
			baseUrl: source.baseUrl,
			api: source.api,
			models,
			...connectionOptions(source),
		};
		const fields = Object.keys(source.headers ?? {}).sort();
		const binding = createHash("sha256")
			.update(JSON.stringify([name, metadata, fields, source.apiKey !== undefined]))
			.digest("hex");
		result.push({ name, metadata, binding, fields, source });
	}
	return result;
}

function quote(value, platform) {
	if (platform !== "win32") return `'${value.replaceAll("'", "'\\''")}'`;
	// Expand path quotes inside cmd, not through Node’s Windows argv quoting. Reject shell metacharacters.
	if (/["%!?^&|<>\r\n]/.test(value)) throw Error("运行路径包含不支持的命令字符");
	return `"${value}"`;
}

export function credentialCommandPrefix() {
	return `${quote(process.execPath, process.platform)} ${quote(fileURLToPath(import.meta.url), process.platform)}`;
}

export function piModelsFile(file) {
	const prefix = process.platform === "win32" ? "%MIO_MANAGED_CREDENTIAL_PREFIX%" : credentialCommandPrefix();
	const command = (binding, slot) => `!${prefix} ${binding} ${slot}`;
	return {
		providers: Object.fromEntries(
			entries(file).map(({ name, metadata, binding, fields, source }) => [
				name,
				{
					...metadata,
					...(source.apiKey !== undefined ? { apiKey: command(binding, -1) } : {}),
					...(fields.length
						? {
								headers: Object.fromEntries(fields.map((field, slot) => [field, command(binding, slot)])),
							}
						: {}),
				},
			]),
		),
	};
}

export function readBoundField(file, binding, slot) {
	if (!/^[a-f0-9]{64}$/.test(binding) || !/^(?:-1|0|[1-9]\d{0,3})$/.test(slot)) return;
	const entry = entries(file).find((item) => item.binding === binding);
	if (!entry) return;
	return slot === "-1" ? entry.source.apiKey : entry.source.headers?.[entry.fields[Number(slot)]];
}

if (process.argv[1] && samePath(path.resolve(process.argv[1]), fileURLToPath(import.meta.url))) {
	try {
		const value =
			process.argv.length === 4 &&
			readBoundField(process.env.MIO_MANAGED_MODELS_SOURCE, process.argv[2], process.argv[3]);
		if (literal(value)) process.stdout.write(value);
		else process.exitCode = 1;
	} catch {
		process.exitCode = 1;
	}
}
