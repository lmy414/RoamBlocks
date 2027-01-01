import { spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { isAbsolute } from "node:path";
import { createInterface } from "node:readline";
import { once } from "node:events";
import { fail, select } from "./access.mjs";

const retention = 120000;
const maxReplay = 256 * 1024;

function launch(executable, cwd) {
	const child = spawn(executable, [], {
		cwd,
		env: { SystemRoot: process.env.SystemRoot },
		windowsHide: true,
		stdio: ["pipe", "pipe", "pipe"],
		shell: false,
	});
	const replies = createInterface({ input: child.stderr });
	const closed = new Promise((resolve) => child.once("close", (code) => resolve(code ?? -1)));
	const cancel = () => child.stdin.destroy();
	child.on("error", cancel);
	child.stdin.on("error", cancel);
	child.stdout.on("error", cancel);
	async function command(message) {
		if (child.stdin.destroyed) fail("UNAVAILABLE");
		const signal = AbortSignal.timeout(4000);
		try {
			const ack = once(replies, "line", { signal });
			child.stdin.write(JSON.stringify(message) + "\n");
			if ((await ack)[0] !== "ok") fail("UNAVAILABLE");
		} catch {
			cancel();
			fail("UNAVAILABLE");
		}
	}
	return {
		child,
		closed,
		command,
		async stop() {
			cancel();
			const timeout = setTimeout(() => child.kill(), 4000);
			try {
				await closed;
			} finally {
				clearTimeout(timeout);
			}
		},
	};
}

export function createTerminals(config, roots) {
	const sessions = new Map();
	function info(session) {
		const { id, rootId, cols, rows, status, seq } = session;
		return { id, rootId, cols, rows, status, seq };
	}
	function get(id, context) {
		const session = sessions.get(id);
		if (!session || session.projectId !== context.projectId) fail("NOT_FOUND");
		select(roots, context, session.rootId);
		return session;
	}
	function expire(session) {
		clearTimeout(session.timer);
		session.timer = setTimeout(() => void dispose(session), retention);
		session.timer.unref();
	}
	async function dispose(session) {
		sessions.delete(session.id);
		clearTimeout(session.timer);
		session.detach?.();
		session.events.length = 0;
		await session.process.stop();
	}
	function push(session, event) {
		if (!sessions.has(session.id)) return;
		const next = { ...event, id: session.id, seq: ++session.seq };
		session.events.push(next);
		session.bytes += Buffer.byteLength(event.data ?? "");
		while (session.bytes > maxReplay || session.events.length > 512) {
			session.bytes -= Buffer.byteLength(session.events.shift().data ?? "");
		}
		session.pump?.();
	}
	async function open(params, context) {
		const { projectId } = context;
		const { root, rootId } = select(roots, context, params.rootId);
		if (
			!config ||
			process.platform !== "win32" ||
			!isAbsolute(config.executable) ||
			(!(context.desktopProject && config.desktopEnabled === true) &&
				!(Array.isArray(config.projects) && config.projects.includes(projectId)))
		)
			fail("UNAVAILABLE");
		if (sessions.size >= 8) fail("LIMIT");
		const id = randomUUID();
		const { cols, rows } = params;
		const proc = launch(config.executable, root);
		const session = {
			id,
			rootId,
			projectId,
			cols,
			rows,
			status: "running",
			seq: 0,
			process: proc,
			events: [],
			bytes: 0,
		};
		sessions.set(id, session);
		expire(session);
		// ConPTY emits an OSC title containing the executable path. Drop it across chunk boundaries.
		let tail = "";
		proc.child.stdout.setEncoding("utf8").on("data", (chunk) => {
			const data = (tail + chunk).replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, "");
			const pending = data.match(/\x1b(?:\][^\x07]*|\]?)$/)?.[0] ?? "";
			tail = pending;
			if (tail.length > 4096) return void dispose(session);
			const clean = data.slice(0, data.length - tail.length);
			if (clean) push(session, { type: "output", data: clean });
		});
		proc.closed.then((code) => {
			session.status = "exited";
			if (!sessions.has(id)) return;
			push(session, { type: "exit", code: code > 2147483647 ? -1 : code });
			expire(session);
		});
		try {
			await proc.command({ type: "open", cols, rows });
			if (context.signal.aborted || !sessions.has(id)) fail("CANCELLED");
			select(roots, context, rootId);
			return info(session);
		} catch (error) {
			await dispose(session);
			throw error;
		}
	}
	async function call(action, params, context) {
		if (action === "open") return open(params, context);
		if (action === "list")
			return [...sessions.values()]
				.filter((s) => s.projectId === context.projectId)
				.map((s) => info(get(s.id, context)));
		const session = get(params.id, context);
		if (action === "stop") {
			await dispose(session);
			return { ok: true };
		}
		if (session.status !== "running" || session.busy) fail("CONFLICT");
		if (action === "input" && (!params.text.isWellFormed() || params.text.includes("\0")))
			fail("INVALID_ARGUMENT");
		session.busy = true;
		try {
			const { id, ...command } = params;
			await session.process.command({ type: action, ...command });
			if (!sessions.has(id) || context.signal.aborted) fail("CANCELLED");
			if (action === "resize") {
				Object.assign(session, command);
				return info(session);
			}
			return { ok: true };
		} finally {
			session.busy = false;
		}
	}
	function subscribe({ id, after }, context, send) {
		const session = get(id, context);
		if (session.detach || after > session.seq) fail("CONFLICT");
		let busy = false;
		let active = true;
		function detach() {
			if (!active) return;
			active = false;
			session.detach = session.pump = undefined;
			context.signal.removeEventListener("abort", detach);
			if (sessions.has(id)) expire(session);
		}
		async function pump() {
			if (busy || !active) return;
			busy = true;
			try {
				while (active && after < session.seq) {
					get(id, context);
					const first = session.events[0].seq;
					const event =
						after + 1 < first ? { type: "gap", id, seq: first - 1 } : session.events[after + 1 - first];
					await send(event);
					after = event.seq;
					if (event.type === "exit") detach();
				}
			} catch {
				detach();
			} finally {
				busy = false;
			}
		}
		clearTimeout(session.timer);
		session.detach = detach;
		session.pump = pump;
		context.signal.addEventListener("abort", detach, { once: true });
		void pump();
		return detach;
	}
	return {
		call,
		subscribe,
		revoke: (projectId) =>
			Promise.all(
				[...sessions.values()]
					.filter((s) => projectId === undefined || s.projectId === projectId)
					.map(dispose),
			),
	};
}
