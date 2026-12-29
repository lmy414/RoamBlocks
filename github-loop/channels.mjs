import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { poll } from "./events.mjs";
import { repoName } from "./journal.mjs";

// 配置只标识来源。访问能力由调用方注入，适配器自行管理游标和原始记录的格式。
// normalize(record) 返回 { id, kind, ... }，id 必须能在同一来源内标识同一次变化。
export function defineChannel({ id, source }, { poll, normalize }) {
	assert(typeof id === "string" && /^[a-z][a-z0-9-]{0,39}$/.test(id));
	assert(typeof source === "string" && source.trim() && source.length <= 256);
	assert(typeof poll === "function" && typeof normalize === "function");
	const config = Object.freeze({ id, source });
	return Object.freeze({
		config,
		async poll(cursor, api) {
			const result = await poll(cursor, api, config);
			assert(
				result?.cursor !== undefined && Array.isArray(result.events),
				"渠道响应无效",
			);
			const events = new Map();
			for (const record of result.events) {
				const event = normalize(record, config);
				assert(
					typeof event?.id === "string" && event.id.trim(),
					"缺少来源事件标识",
				);
				assert(
					typeof event.kind === "string" && event.kind.trim(),
					"缺少事件类型",
				);
				const processingId = createHash("sha256")
					.update(JSON.stringify([id, source, event.id]))
					.digest("hex");
				events.set(processingId, {
					...event,
					channel: id,
					source,
					processingId,
				});
			}
			return { cursor: result.cursor, events: [...events.values()] };
		},
	});
}

// 保留 GitHub 的原始 id 和游标。旧账本、重试和 replay 都使用原来的标识。
export const github = defineChannel(
	{ id: "github", source: repoName },
	{ poll, normalize: (event) => event },
);
export const pollGitHub = github.poll;
