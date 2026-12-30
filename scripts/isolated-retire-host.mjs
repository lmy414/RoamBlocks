#!/usr/bin/env node
// 隔离 Pi 实例的宿主适配（#33）：经官方数据目录通道调用归档配套命令 `isolated-archive`。
//
// 依据（固定 Pi Roam 1.11.0，基线 12f0e1a）：
// - `dist/src/local-socket.js` 的 `askServer(dataDir, { kind: "command", name, args }, ms)`：`pi-roam` 自己用它
//   执行插件命令（`stop`、`apply`、`owner-link`），通道由数据目录的 `server.sock`（Windows 为命名管道加密钥证明）
//   承载，只有本机同一系统账户可达。本模块只调用官方实现，不读 `server.key` 等任何密钥文件。
// - 命令由 `scripts/isolated-archive` 贡献到 `ServerCommands`；`dist/src/server.js` 的 `answer()` 按名字取第一条
//   贡献执行，返回 `{ kind: "answer", value }`、`{ kind: "unknown", name }`、`{ kind: "failed" | "invalid" }`，
//   启动中则回状态。
// - 实例是否在运行仍用官方 `pi-roam --dir <source> status`（`verifyInstance`），离线、端口冲突一律不调用。
//
// 边界：只发一条只读或归档命令，不写隔离实例的任何文件，不启动或停止服务，不回显路径。
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { resolvePiCli, verifyInstance } from "./isolated-runs.mjs";

/** 与 `scripts/isolated-archive/plugin.ts` 的 `ARCHIVE_COMMAND` 相同。 */
export const ARCHIVE_COMMAND = "isolated-archive";
const ASK_MS = 30_000;
const SAFE_REASON = /^[\p{L}\p{N} ，。、·_-]{1,60}$/u;

const isRecord = (value) => typeof value === "object" && value !== null && !Array.isArray(value);

/** 只保留配套插件给出的固定原因；含路径、链接或控制字符的一律折叠。 */
export function blocked(reason) {
	return { kind: "blocked", reason: typeof reason === "string" && SAFE_REASON.test(reason) ? reason : "归档配套未给出原因" };
}

function answerOf(raw) {
	if (!isRecord(raw)) return blocked("归档配套返回不明");
	if (raw.kind === "blocked") return blocked(raw.reason);
	if (raw.kind !== "ok" || typeof raw.archived !== "boolean") return blocked("归档配套返回不明");
	return {
		kind: "ok",
		archived: raw.archived === true,
		already: raw.already === true,
		viewing: Number.isSafeInteger(raw.viewing) && raw.viewing >= 0 ? raw.viewing : 0,
		busy: raw.busy === true,
		worker: raw.worker === true,
	};
}

/** 官方安装里的本地通道实现；找不到或结构不符即不可用，绝不自行实现通道协议。 */
async function loadChannel(piCli) {
	let cli;
	try {
		cli = resolvePiCli(piCli);
	} catch {
		return null;
	}
	if (cli === null) return null;
	try {
		const module = await import(pathToFileURL(join(dirname(cli), "src", "local-socket.js")).href);
		return typeof module.askServer === "function" ? module : null;
	} catch {
		return null;
	}
}

/**
 * 打开一个只调用归档配套命令的宿主适配。返回 `{ running, ask }`：
 * `ask(op, session, folder)` 的 `op` 是 `inspect`（只读核验）或 `archive`（核验后归档），
 * 成功返回 `{ kind: "ok", archived, already, viewing, busy, worker }`，阻塞返回 `{ kind: "blocked", reason }`。
 */
export async function createHost({ source, port, piCli, ask = ASK_MS } = {}) {
	const instance = await verifyInstance(source, port, { piCli });
	if (instance.status !== "running") return { running: false, ask: async () => blocked("隔离实例未在运行") };
	const channel = await loadChannel(piCli);
	if (channel === null) return { running: true, ask: async () => blocked("找不到官方本地通道") };
	return {
		running: true,
		ask: async (op, session, folder) => {
			let reply;
			try {
				reply = await channel.askServer(source, { kind: "command", name: ARCHIVE_COMMAND, args: { op, session, folder } }, ask);
			} catch {
				return blocked("官方本地通道调用失败");
			}
			if (!isRecord(reply) || reply.kind !== "answered") return blocked("无法通过官方本地通道联系隔离实例");
			const answer = reply.answer;
			if (!isRecord(answer)) return blocked("隔离实例返回不明");
			if (answer.kind === "answer") return answerOf(answer.value);
			if (answer.kind === "unknown") return blocked("隔离实例未安装归档配套插件");
			if (answer.kind === "failed" || answer.kind === "invalid") return blocked("隔离实例拒绝了归档命令");
			return blocked("隔离实例尚未就绪");
		},
	};
}
