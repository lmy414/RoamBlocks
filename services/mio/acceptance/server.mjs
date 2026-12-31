import { join } from "node:path";
import { createRelease } from "../release.mjs";
import { start } from "../server.mjs";
import * as workspace from "../workspace/index.mjs";

const dir = process.argv[2];
const runtime = {
	status: () => ({ available: true }),
	models: () =>
		["model-a", "model-b", "model-c"].map((model) => ({
			provider: "local",
			model,
			thinking: ["off"],
			estimateMicros: 1000,
		})),
	async run(job, ctx) {
		ctx.emit({
			type: "bound",
			nativeSessionId: `native-${job.sessionId}`,
			...(job.kind === "execute" ? { tree: "worktree", branch: "work" } : {}),
		});
		ctx.emit({
			type: "usage",
			id: "1",
			provider: "local",
			model: job.model?.model ?? "model-a",
			input: 8,
			output: 4,
			durationMs: 1,
			basis: "provider",
			costMicros: 900,
		});
		if (job.kind === "review")
			return { text: "复核", verdict: job.round === 1 ? "revise" : "pass", head: job.head };
		if (job.kind === "execute")
			return { text: "完成", evidence: "检查结果", head: String(job.round).repeat(40) };
		return { text: job.kind === "plan" ? "按时回传" : "本机回复" };
	},
	async close() {},
};
const config = JSON.parse(process.env.MIO_ACCEPTANCE_CONFIG);
const server = await start({
	file: join(dir, "data", "mio.sqlite"),
	token: process.env.MIO_TOKEN,
	workspace,
	trustedRoots: [join(dir, "project")],
	runtime,
	release: createRelease(config.release),
	protectedPaths: [config.release.directory],
	browser: config.browser,
	terminal: config.terminal,
});
process.send({ port: server.port });
process.on("message", async (message) => {
	if (message !== "close") return;
	await server.close();
	process.disconnect();
});
