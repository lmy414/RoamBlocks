// Pi Roam 1.11.0 dist/src/local-socket.js:121-129, plugins/sign-in/owner.ts:40-85,
// link-page.ts:173-193, sign-ins.ts:497-506, src/api/v1/testing/test-server.ts:825-838.
// Only the local service uses the official command channel and a signed-in person client.
// Never start a stopped Pi, forward the desk's sign-in, or return a credential to the page.
import { execFile } from "node:child_process";
import { once } from "node:events";
import { readFileSync, realpathSync } from "node:fs";
import { request } from "node:http";
import { createRequire } from "node:module";
import { connect, type Socket } from "node:net";
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from "node:path";
import { promisify } from "node:util";
import {
	BACKGROUND_CONTEXT,
	createHost,
	type Host,
	type PiRoamPrincipal,
	SIGN_OUT_PATH,
	webSocketLink,
	withAbortSignal,
} from "@earendil-works/pi-roam/v1";
import { WebSocket } from "@earendil-works/pi-roam/v1/server";
import { SIGN_IN_PREFIX } from "@earendil-works/pi-roam/v1/server/sign-in";

type Instance = { source: string; port: number; pid: number; startedAt: number };
type Ask = (
	source: string,
	query: { kind: "status" | "command"; name?: string },
	ms: number,
) => Promise<{
	kind: string;
	answer?: { kind: string; pid: number; startedAt: number; port: number; version: string; value?: unknown };
}>;
const local = "127.0.0.1";
const loginPath = SIGN_IN_PREFIX + "owner/";

// Pi's CLI implements "start unless running". Use its read-only channel client directly,
// pinned to the current host build. No module location comes from a request or a checkout.
function channel(): Ask {
	const entry = realpathSync(process.argv[1]);
	const pkg = JSON.parse(readFileSync(join(dirname(entry), "..", "package.json"), "utf8"));
	if (basename(entry) !== "pi-roam.js" || pkg.name !== "@earendil-works/pi-roam" || pkg.version !== "1.11.0")
		throw Error();
	return createRequire(entry)("./src/local-socket.js").askServer;
}

const system = join(process.env.SystemRoot ?? "C:\\Windows", "System32");
const execute = promisify(execFile);

// Check both the listening process and the server side of each already-connected
// socket. Only the exact numeric loopback tuple may carry an instance credential.
async function socketOwner(port: number, remotePort?: number) {
	if (process.platform !== "win32" || !Number.isSafeInteger(port) || port < 1 || port > 65535) throw Error();
	const { stdout } = await execute(join(system, "netstat.exe"), ["-ano", "-p", "tcp"], {
		windowsHide: true,
		timeout: 3000,
		maxBuffer: 4194304,
		encoding: "utf8",
	});
	const address = `${local}:${port}`;
	const remote = remotePort ? `${local}:${remotePort}` : "0.0.0.0:0";
	const state = remotePort ? "ESTABLISHED" : "LISTENING";
	const rows = stdout
		.split(/\r?\n/)
		.map((line) => line.trim().split(/\s+/))
		.filter(
			([proto, endpoint, peer, status]) =>
				proto === "TCP" && endpoint === address && peer === remote && status === state,
		);
	const pid = Number(rows[0]?.[4]);
	if (rows.length !== 1 || !Number.isSafeInteger(pid) || pid <= 0 || pid === process.pid) throw Error();
	return pid;
}

// A 0.3.13 registration has no directory. Identify the actual listener and its Pi
// supervisor (dist/main.js start, dist/supervisor.js argv[2]). Never guess by label,
// scan user profiles, or accept a directory supplied by the page.
async function listener(port: number) {
	const owner = await socketOwner(port);
	const command = [
		"$ErrorActionPreference='Stop'",
		"[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false)",
		`$proc=Get-CimInstance Win32_Process -Filter 'ProcessId=${owner}'`,
		'$parent=Get-CimInstance Win32_Process -Filter ("ProcessId="+$proc.ParentProcessId)',
		"@{pid=$proc.ProcessId;server=$proc.CommandLine;exe=$proc.ExecutablePath;parent=$parent.CommandLine}|ConvertTo-Json -Compress",
	].join(";");
	const { stdout } = await execute(
		join(system, "WindowsPowerShell", "v1.0", "powershell.exe"),
		["-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", command],
		{ windowsHide: true, timeout: 10000, maxBuffer: 32768, encoding: "utf8" },
	);
	const { pid, server, parent, exe } = JSON.parse(stdout);
	const args = (line: string) => (line.match(/"[^"]*"|[^\s"]+/g) ?? []).map((x) => x.replace(/^"|"$/g, ""));
	const child = args(server);
	const entry = realpathSync(process.argv[1]);
	if (
		pid !== owner ||
		realpathSync(exe) !== realpathSync(process.execPath) ||
		!isAbsolute(child[1]) ||
		/^[/\\]{2}/.test(child[1]) ||
		realpathSync(child[1]) !== entry ||
		!child.includes("server")
	)
		throw Error();
	const dir = child.indexOf("--dir");
	if (dir !== -1) return { source: child[dir + 1], pid };
	const supervisor = args(parent);
	if (
		!isAbsolute(supervisor[1]) ||
		/^[/\\]{2}/.test(supervisor[1]) ||
		realpathSync(supervisor[1]) !== join(dirname(entry), "supervisor.js") ||
		!supervisor.includes(child[1])
	)
		throw Error();
	return { source: supervisor[2], pid };
}

async function verify(instance: Instance) {
	const { source, port, pid, startedAt } = instance;
	const response = await channel()(source, { kind: "status" }, 2000);
	const status = response.answer;
	if (
		response.kind !== "answered" ||
		status?.kind !== "running" ||
		status.pid !== pid ||
		status.port !== port ||
		status.version !== "1.11.0" ||
		!Number.isSafeInteger(status.startedAt) ||
		(startedAt && status.startedAt !== startedAt)
	)
		throw Error();
	return status.startedAt;
}

export async function locate(data: string, port: number): Promise<Instance> {
	const { source, pid } = await listener(port);
	if (!isAbsolute(source) || /^[/\\]{2}/.test(source) || realpathSync(source) !== resolve(source)) throw Error();
	const path = relative(dirname(data), source);
	if (!path || path.startsWith("..") || isAbsolute(path) || source === data || path.split(sep)[0] === basename(data))
		throw Error();
	const instance = { source, port, pid, startedAt: 0 };
	instance.startedAt = await verify(instance);
	return instance;
}

// Pin the TCP peer *before* proving the same Pi process still owns the registered
// listener. No redirect, DNS, proxy, reconnect or credential-bearing query string.
async function pinned(instance: Instance) {
	const socket = connect({ host: local, port: instance.port, family: 4 });
	socket.on("error", () => {});
	try {
		await once(socket, "connect", { signal: AbortSignal.timeout(2500) });
		if (!socket.localPort || (await socketOwner(instance.port, socket.localPort)) !== instance.pid) throw Error();
		await verify(instance);
		if (socket.destroyed || socket.remoteAddress !== local || socket.remotePort !== instance.port) throw Error();
		return socket;
	} catch {
		socket.destroy();
		throw Error();
	}
}

function post(socket: Socket, port: number, path: string, body: string, auth?: string) {
	return new Promise<string>((ok, fail) => {
		const req = request(
			{
				hostname: local,
				port,
				path,
				method: "POST",
				createConnection: () => socket,
				signal: AbortSignal.timeout(3000),
				headers: {
					"content-type": "application/json",
					"content-length": Buffer.byteLength(body),
					origin: "http://" + local + ":" + port,
					...(auth ? { authorization: "Bearer " + auth } : {}),
				},
			},
			(res) => {
				if (res.statusCode !== (auth ? 204 : 200)) {
					res.destroy();
					fail(Error());
					return;
				}
				let output = "";
				res.setEncoding("utf8");
				res.on("data", (chunk) => {
					output += chunk;
					if (output.length > 2048) res.destroy(Error());
				});
				res.on("error", () => fail(Error()));
				res.on("end", () => ok(output));
			},
		);
		req.on("error", () => fail(Error()));
		req.end(body);
	});
}

type Peer = {
	instance: Instance;
	client: Host<PiRoamPrincipal>;
	expires: number;
	closed: boolean;
	close: () => Promise<void>;
};
async function open(instance: Instance, authorize: () => void): Promise<Peer> {
	const { port, source } = instance;
	const origin = "http://" + local + ":" + port;
	const client = createHost<PiRoamPrincipal>({ onError: () => {} });
	let login: Socket | undefined;
	let connection: Socket | undefined;
	let token = "";
	let ws: InstanceType<typeof WebSocket> | undefined;
	const peer: Peer = {
		// Reuse one connection across the instance's registered rows. Pi owner.ts:94
		// invalidates a pending owner link on every renewal. Never renew on every read.
		instance,
		client,
		expires: Date.now() + 10 * 60_000,
		closed: false,
		close: async () => {
			if (peer.closed) return;
			peer.closed = true;
			ws?.terminate();
			login?.destroy();
			connection?.destroy();
			const auth = token;
			token = "";
			if (auth)
				await pinned(instance)
					.then((socket) => post(socket, port, SIGN_OUT_PATH, "", auth))
					.catch(() => {});
			await client.close(BACKGROUND_CONTEXT).catch(() => {});
		},
	};
	try {
		login = await pinned(instance);
		authorize();
		const response = await channel()(source, { kind: "command", name: "owner-link" }, 2000);
		const value = response.answer?.value;
		const prefix = origin + loginPath + "#";
		if (
			response.kind !== "answered" ||
			response.answer?.kind !== "answer" ||
			typeof value !== "string" ||
			!value.startsWith(prefix) ||
			!/^[\w-]{43}$/.test(value.slice(prefix.length))
		)
			throw Error();
		authorize();
		const answer = JSON.parse(
			await post(login, port, loginPath, JSON.stringify({ token: value.slice(prefix.length) })),
		);
		if (typeof answer.token !== "string" || !/^[\w-]{16}\.[\w-]{43}$/.test(answer.token)) throw Error();
		token = answer.token;
		const socket = await pinned(instance);
		connection = socket;
		authorize();
		ws = new WebSocket("ws://" + local + ":" + port + "/chord", {
			createConnection: () => socket,
			headers: { authorization: "Bearer " + token },
			followRedirects: false,
			handshakeTimeout: 4000,
		});
		ws.on("error", () => {});
		ws.once("close", () => void peer.close());
		client.connect(webSocketLink(ws), { principal: { kind: "server" } }, BACKGROUND_CONTEXT);
		await client.load([], withAbortSignal(AbortSignal.timeout(5000), BACKGROUND_CONTEXT));
		return peer;
	} catch {
		await peer.close();
		throw Error();
	}
}

// Serialize the one-use exchange per instance, including simultaneous opens of
// different rows. A link has no caller authority of its own. Recheck on every call.
const peers = new Map<string, { promise: Promise<Peer>; timer?: ReturnType<typeof setTimeout> }>();
export async function isolatedClient(data: string, port: number, authorize: (source: string) => void) {
	const key = JSON.stringify([data, port]);
	let slot = peers.get(key);
	if (!slot) {
		const promise = locate(data, port).then((instance) => open(instance, () => authorize(instance.source)));
		slot = { promise };
		peers.set(key, slot);
	}
	const current = slot;
	const drop = () => {
		if (peers.get(key) !== current) return;
		peers.delete(key);
		clearTimeout(current.timer);
		void current.promise.then((peer) => peer.close()).catch(() => {});
	};
	try {
		const peer = await current.promise;
		if (peer.closed || Date.now() >= peer.expires) throw Error();
		await verify(peer.instance);
		clearTimeout(current.timer);
		current.timer = setTimeout(drop, Math.min(90_000, peer.expires - Date.now()));
		current.timer.unref();
		return peer;
	} catch {
		drop();
		throw Error();
	}
}
