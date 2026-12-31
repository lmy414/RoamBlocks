import { fork, type ForkOptions, type SpawnOptions } from "node:child_process";
import { realpathSync, lstatSync } from "node:fs";
import { basename, isAbsolute } from "node:path";

function trusted(path: string, directory = false) {
	if (
		!isAbsolute(path) ||
		realpathSync.native(path) !== path ||
		lstatSync(path).isDirectory() !== directory
	) {
		throw Error("托管路径无效");
	}
	return path;
}

export function launch() {
	const plan = process.env.MIO_BRIDGE_START;
	if (!plan) return async () => {};
	const { entry, directory, config } = JSON.parse(plan);
	if (basename(entry) !== "managed.mjs") throw Error("托管入口无效");
	const options: ForkOptions & Pick<SpawnOptions, "windowsHide"> = {
		windowsHide: true,
		execArgv: [],
		stdio: ["ignore", "ignore", "ignore", "ipc"],
		env: {
			SystemRoot: process.env.SystemRoot,
			PATH: process.env.PATH,
			NODE_PATH: process.env.NODE_PATH,
			MIO_TOKEN: process.env.MIO_TOKEN,
			MIO_PI_TOKEN: process.env.MIO_PI_TOKEN,
			MIO_BRIDGE_KEY: process.env.MIO_BRIDGE_KEY,
		},
	};
	const child = fork(trusted(entry), [trusted(directory, true), trusted(config)], options);
	const done = new Promise<void>((resolve) => {
		child.once("exit", () => resolve());
		child.on("error", () => {
			if (!child.pid) resolve();
		});
	});
	return async () => {
		const timer = setTimeout(() => child.kill(), 14000);
		try {
			if (child.connected) child.send("close", () => {});
			await done;
		} finally {
			clearTimeout(timer);
		}
	};
}
