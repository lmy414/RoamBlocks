import { once } from "node:events";
import { readFileSync, realpathSync } from "node:fs";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

export async function loadPi(root) {
	if (!root || resolve(root) !== root || realpathSync.native(root) !== root)
		throw Error("需要规范的 Pi 包根绝对路径");
	const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
	if (pkg.name !== "@earendil-works/pi-roam" || pkg.version !== "1.11.0") throw Error("Pi 版本不符");
	const load = (name) => import(pathToFileURL(join(root, "dist", name)).href);
	const [api, server, sessions, files] = await Promise.all([
		load("src/api/v1/index.js"),
		load("src/api/v1/server.js"),
		load("plugins/sessions/contract.js"),
		load("plugins/files/contract.js"),
	]);
	return { api, server, sessions, files };
}

export const attachmentLimits = Object.freeze({
	mimeTypes: Object.freeze(["text/plain", "text/markdown", "text/csv", "application/json"]),
	maxItems: 20,
	maxBytesPerItem: 51200,
	maxBytesTotal: 204800,
	maxLinesPerItem: 2000,
	maxNameLength: 128,
});
export function validateAttachments(items) {
	const limits = attachmentLimits;
	if (!Array.isArray(items) || items.length > limits.maxItems)
		throw Object.assign(Error("附件数量超限"), { code: "LIMIT", beforeSubmit: true });
	for (const file of items) {
		if (
			!file ||
			typeof file.name !== "string" ||
			file.name.length > limits.maxNameLength ||
			!/^[\p{L}\p{N}_-][\p{L}\p{N}_ .-]*$/u.test(file.name) ||
			/[ .]$/.test(file.name) ||
			!limits.mimeTypes.includes(file.mime) ||
			typeof file.data !== "string"
		)
			throw Object.assign(Error("仅支持 UTF-8 文本附件"), { code: "INVALID_ARGUMENT", beforeSubmit: true });
		const bytes = Buffer.from(file.data, "base64");
		if (
			bytes.length > Math.min(limits.maxBytesPerItem, Math.floor(limits.maxBytesTotal / items.length)) ||
			bytes.toString().split("\n").length > limits.maxLinesPerItem
		)
			throw Object.assign(Error("附件超出原生提及预算"), { code: "LIMIT", beforeSubmit: true });
		if (
			!bytes.length ||
			bytes.includes(0) ||
			bytes.toString("base64") !== file.data ||
			!Buffer.from(bytes.toString()).equals(bytes)
		)
			throw Object.assign(Error("附件编码无效"), { code: "INVALID_ARGUMENT", beforeSubmit: true });
	}
}

export function connect(options) {
	return openConnection(options);
}

// Only the desktop launcher uses a freshly redeemed owner sign-in on its own isolated Pi.
export function connectOwnedPi(options) {
	return openConnection(options, true);
}

async function openConnection(options, discoverOwner = false) {
	const { api, server, sessions, files } = await loadPi(options.piRoot);
	const { origin } = options;
	const within = (ms) => options.signal
		? AbortSignal.any([options.signal, AbortSignal.timeout(ms)])
		: AbortSignal.timeout(ms);
	const token = options.token ?? process.env.MIO_PI_TOKEN;
	const key = options.key ?? process.env.MIO_BRIDGE_KEY;
	if (!/^http:\/\/127\.0\.0\.1:[1-9]\d{0,4}$/.test(origin) || !token || !key || key.length < 32)
		throw Error("桥接配置无效");
	const headers = { authorization: "Bearer " + token };
	const socket = new server.WebSocket("ws" + origin.slice(4) + "/chord", {
		headers,
		handshakeTimeout: 10000,
		followRedirects: false,
	});
	socket.on("error", () => socket.terminate());
	const client = api.createHost({ onError: () => socket.terminate() });
	const close = async () => {
		socket.terminate();
		await client.close(api.BACKGROUND_CONTEXT).catch(() => {});
	};
	try {
		const opened = once(socket, "open", { signal: within(12000) });
		client.connect(api.webSocketLink(socket), { principal: { kind: "server" } }, api.BACKGROUND_CONTEXT);
		await opened;
		await client.load([], api.withAbortSignal(within(10000), api.BACKGROUND_CONTEXT));
		const delegate = api.plugin("dev.roamblocks.bridge").remote("bridge", {
			version: 1,
			params: {},
			hostAddress: () => api.Server(),
			admission: api.obj({}),
			methods: {
				invoke: api.method(
					api.obj({
						key: api.str({ min: 1, max: 200 }),
						body: api.unknown(),
						op: api.oneOf("probe", "create", "verify", "arm", "send", "read", "release"),
					}),
					api.unknown(),
				),
			},
		});
		const root = (signal, fn) => client.root(fn, api.withAbortSignal(signal, api.BACKGROUND_CONTEXT));
		const invoke = (op, body, signal) =>
			root(signal, async (ctx) => {
				const ref = await ctx.get(delegate, {}, { readyTimeout: 4000 });
				return ref.invoke({ key, op, body }, ctx);
			});
		const refresh = async () => {
			const probe = await invoke("probe", {}, within(6000));
			if (typeof probe.owner !== "string" || !probe.owner || (!discoverOwner && probe.owner !== options.owner) ||
			!probe.machine || !Array.isArray(probe.offers))
			throw Error("Pi 身份不符");
			return probe;
		};
		const probe = await refresh();
		async function conversation(session, signal, fn) {
			return root(signal, async (ctx) => {
				const feed = await ctx.get(sessions.AgentConversation, {
					session: api.sessionOf(session),
					conversation: sessions.ROOT_MAIN,
				});
				return fn(feed, ctx);
			});
		}
		async function upload(ctx, session, file) {
			const bytes = Buffer.from(file.data, "base64");
			const target = await ctx.get(files.Files, { workspace: session, machine: probe.machine });
			const { url, path } = await target.attach({ name: file.name }, ctx);
			const address = new URL(url, origin);
			if (
				address.origin !== origin ||
				address.username ||
				address.password ||
				!address.pathname.startsWith("/x/pi.files/upload/" + session + "/" + probe.machine + "/")
			)
				throw Error("附件地址无效");
			const result = await fetch(address, {
				method: "PUT",
				headers,
				body: bytes,
				redirect: "error",
				signal: ctx.abortSignal,
			});
			if (!result.ok) throw Error("附件上传失败");
			return {
				kind: "mention",
				type: "pi.files.file",
				subject: { machine: probe.machine, path },
				label: file.name,
			};
		}
		return {
			probe,
			refresh,
			invoke,
			close,
			available: () => socket.readyState === 1,
			async submit(session, requestId, text, attachments, signal, submitting) {
				await conversation(session, signal, async (feed, ctx) => {
					const send = api.withTicks(feed, "send");
					if (!send) throw Error("会话未授权");
					const parts = [text];
					for (const file of attachments) parts.push("\n", await upload(ctx, session, file));
					signal.throwIfAborted();
					submitting();
					await send.submit({ parts, whenBusy: "followUp", requestId }, ctx);
				});
			},
			async stop(session, signal) {
				await conversation(session, signal, async (feed, ctx) => {
					const stop = api.withTicks(feed, "stop");
					if (!stop) throw Error("会话未授权");
					await stop.abort(ctx);
				});
			},
			async observe(session, signal, onView) {
				return conversation(session, signal, async (feed, ctx) => {
					const read = api.withTicks(feed, "read");
					if (!read) throw Error("会话未授权");
					const watch = await read.view.watch(ctx);
					watch.start((change) => {
						if (change.kind === "value") onView(change.value);
					});
					try {
						onView(watch.value);
						await watch.closed;
					} finally {
						await watch.stop();
					}
				});
			},
		};
	} catch (error) {
		await close();
		throw error;
	}
}
