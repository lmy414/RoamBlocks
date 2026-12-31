import { fork, type ForkOptions, type SpawnOptions } from "node:child_process";
import { realpathSync, lstatSync, readFileSync } from "node:fs";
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

export async function launch() {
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
	const port = JSON.parse(readFileSync(trusted(config), "utf8")).port;
	if (!Number.isInteger(port) || port < 1 || port > 65535) throw Error("需要固定端口");
	const child = fork(trusted(entry), [trusted(directory, true), trusted(config)], options);
	const done = new Promise<void>((resolve) => {
		child.once("exit", () => resolve());
		child.on("error", () => {
			if (!child.pid) resolve();
		});
	});
	const stop = async () => {
		const timer = setTimeout(() => child.kill(), 14000);
		try {
			if (child.connected) child.send("close", () => {});
			await done;
		} finally {
			clearTimeout(timer);
		}
	};
	const ready = await new Promise<boolean>((resolve) => {
		const timer = setTimeout(() => resolve(false), 18000);
		const finish = (ok: boolean) => {
			clearTimeout(timer);
			resolve(ok);
		};
		child.once("message", (value) =>
			finish(
				!!value &&
					typeof value === "object" &&
					"ready" in value &&
					value.ready === true &&
					"port" in value &&
					value.port === port,
			),
		);
		child.once("error", () => finish(false));
		child.once("exit", () => finish(false));
	});
	if (!ready) {
		await stop();
		throw Error("Mio 托管服务未就绪");
	}
	return stop;
}
