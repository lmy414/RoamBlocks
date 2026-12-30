import { type ChildProcess, type ForkOptions, fork, type SpawnOptions } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { ServerRuntime } from "@earendil-works/pi-roam/v1/server";
import { grantFor, installedLoop } from "./listener.ts";
import { prepareListenerForWork, verifyProjectBot, wakeListener } from "./wake.ts";

// Node forwards fork options to spawn. ForkOptions omits windowsHide (see Pi Roam 1.11.0 worker-process.ts).
export const workerOptions: ForkOptions & Pick<SpawnOptions, "windowsHide"> = {
	execArgv: [],
	stdio: ["ignore", "ignore", "ignore", "ipc"],
	windowsHide: true,
};

// Optional sidecar. Disabling the loop never tears down the owner-facing bridge.
export function supervise(runtime: ServerRuntime, resume: () => void) {
	const data = runtime.dataDir;
	const file = join(data, "roamblocks", "github-loop", "config.json");
	let child: ChildProcess | undefined;
	// IPC can disconnect before the OS releases the monitor's SQLite handles.
	const pendingExit = new Set<Promise<void>>();
	const controller = new AbortController();
	function start() {
		try {
			if (child || !existsSync(file)) return;
			const target = grantFor(data, JSON.parse(readFileSync(file, "utf8")));
			const entry = join(installedLoop(data).dir, "monitor.mjs");
			const current = fork(entry, [data], workerOptions);
			child = current;
			const lifetime = new AbortController();
			const signal = AbortSignal.any([controller.signal, lifetime.signal]);
			const end = () => {
				lifetime.abort();
				if (child === current) child = undefined;
			};
			const exited = Promise.withResolvers<void>();
			pendingExit.add(exited.promise);
			const finish = () => {
				end();
				pendingExit.delete(exited.promise);
				exited.resolve();
			};
			// On Windows an explicit IPC disconnect can yield exit without close.
			current.once("exit", finish);
			current.once("disconnect", end);
			current.once("error", () => {
				// A failed spawn has no process to wait for.
				if (current.pid === undefined) finish();
				else end();
			});
			current.on("message", async ({ type, batch, request }: { type: string; batch: string; request: number }) => {
				if (current !== child || signal.aborted) return;
				if (type === "tasks") {
					resume();
					return;
				}
				if ((type !== "batch" && type !== "verify" && type !== "work") || !Number.isSafeInteger(request)) return;
				let ok = false;
				try {
					if (type === "verify") await verifyProjectBot(runtime, target, signal);
					else if (type === "work") await prepareListenerForWork(runtime, target, signal);
					else await wakeListener(runtime, target, batch, signal);
					ok = true;
				} catch {
					/* Keep the outbox pending until Pi acknowledges the same request. */
				}
				if (current.connected && !signal.aborted) current.send({ request, ok }, () => {});
			});
		} catch {
			/* Missing or invalid local config leaves automation off. */
		}
	}
	start();
	const timer = setInterval(start, 10000);
	return async () => {
		clearInterval(timer);
		controller.abort();
		if (child?.connected) child.disconnect();
		child = undefined;
		await Promise.all(pendingExit);
	};
}
