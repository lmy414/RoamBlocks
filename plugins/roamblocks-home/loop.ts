import { type ChildProcess, fork } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import type { ServerRuntime } from "@earendil-works/pi-roam/v1/server";
import { release } from "./release.ts";
import { verifyProjectBot, wakeProjectBot } from "./wake.ts";

// Optional sidecar. Disabling the loop never tears down the owner-facing bridge.
export function supervise(runtime: ServerRuntime, resume: () => void) {
	const data = runtime.dataDir;
	const file = resolve(data, "roamblocks", "github-loop", "config.json");
	const entry = resolve(data, "..", "rb-releases", release.version, "github-loop", "monitor.mjs");
	let child: ChildProcess | undefined;
	const controller = new AbortController();
	const target = () => JSON.parse(readFileSync(file, "utf8"));
	function start() {
		try {
			if (child || !existsSync(file) || target().enabled !== true || !existsSync(entry)) return;
			const current = fork(entry, [data], { execArgv: [], stdio: ["ignore", "ignore", "ignore", "ipc"] });
			child = current;
			const end = () => {
				if (child === current) child = undefined;
			};
			current.once("exit", end);
			current.once("error", end);
			current.on("message", async ({ type, batch }: { type: string; batch: string }) => {
				if (current !== child || controller.signal.aborted) return;
				if (type === "tasks") {
					resume();
					return;
				}
				if (type !== "batch" && type !== "verify") return;
				let ok = false;
				try {
					if (type === "verify") await verifyProjectBot(runtime, target(), controller.signal);
					else await wakeProjectBot(runtime, target(), batch, controller.signal);
					ok = true;
				} catch {
					/* Keep the outbox pending until Pi acknowledges the same request. */
				}
				if (current.connected) current.send({ batch, ok }, () => {});
			});
		} catch {
			/* Missing or invalid local config leaves automation off. */
		}
	}
	start();
	const timer = setInterval(start, 10000);
	return () => {
		clearInterval(timer);
		controller.abort();
		if (child?.connected) child.disconnect();
		child = undefined;
	};
}
