import { randomUUID, timingSafeEqual } from "node:crypto";
import { once } from "node:events";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import { contract } from "./contract.mjs";
import { Gateway } from "./gateway.mjs";
import { check, errors, Fault, failure, id, int, obj, validate } from "./schema.mjs";
import { encode } from "./store.mjs";

const { WebSocketServer } = createRequire(import.meta.url)("ws");
const maxBody = 8 * 1024 * 1024;
const maxFrame = 4 * 1024 * 1024;
function parse(data) {
	try {
		return JSON.parse(new TextDecoder("utf8", { fatal: true }).decode(data));
	} catch {
		throw new Fault("INVALID_ARGUMENT", "JSON 编码无效");
	}
}
async function body(req) {
	check(req.headers["content-type"]?.split(";")[0].trim() === "application/json", "请求需使用 JSON");
	check(!(Number(req.headers["content-length"]) > maxBody), "请求超过 8 MiB", "LIMIT");
	const parts = [];
	let size = 0;
	for await (const part of req) {
		size += part.length;
		check(size <= maxBody, "请求超过 8 MiB", "LIMIT");
		parts.push(part);
	}
	return parse(Buffer.concat(parts));
}
function authenticate(req, port, token) {
	check(
		req.socket.remoteAddress === "127.0.0.1" &&
			req.headers.host === `127.0.0.1:${port}` &&
			!req.headers.origin &&
			!req.headers["x-forwarded-for"],
		"仅允许本机原生客户端",
		"FORBIDDEN",
	);
	const auth = Buffer.from(req.headers.authorization ?? "");
	check(auth.length === token.length && timingSafeEqual(auth, token), "身份验证失败", "UNAUTHENTICATED");
}
function connection(service, close) {
	const controller = new AbortController();
	const conn = {
		signal: controller.signal,
		cancel() {
			if (!controller.signal.aborted) {
				controller.abort();
				close();
				service.connections.delete(conn);
			}
		},
	};
	service.connections.add(conn);
	return conn;
}
function subscribe(service, ws, stream) {
	let cleanup;
	let wake;
	const conn = connection(service, () => {
		if (wake) service.listeners.delete(wake);
		if (cleanup) service.track(Promise.resolve().then(cleanup));
		ws.terminate();
	});
	const expire = setTimeout(() => conn.cancel(), 10000);
	const send = async (data) => {
		const bytes = encode(data);
		check(!conn.signal.aborted, "订阅已结束", "CANCELLED");
		check(Buffer.byteLength(bytes) <= maxFrame && ws.bufferedAmount <= maxFrame, "订阅过载", "LIMIT");
		await new Promise((resolve, reject) => ws.send(bytes, (e) => (e ? reject(e) : resolve())));
	};
	async function begin(input) {
		if (stream) {
			const spec = Object.hasOwn(service.streams, input.method) ? service.streams[input.method] : null;
			validate(obj({ method: idOrMethod, projectId: id, params: { type: "object" } }), input);
			const project = service.authorize(input, spec && { ...spec, scope: "project" });
			conn.projectId = project.id;
			const ctx = service.context(project, conn.signal, randomUUID());
			cleanup = await service.workspace.subscribe(input.method, input.params, ctx, (data) => {
				validate(spec.event, data);
				return send({ event: data });
			});
			if (conn.signal.aborted && cleanup) await cleanup();
			return;
		}
		validate(obj({ after: int() }), input);
		let cursor = input.after;
		check(cursor <= service.store.cursor(), "游标无效", "CONFLICT");
		let active = false;
		wake = () => {
			if (active || conn.signal.aborted) return;
			active = true;
			service.track(
				(async () => {
					while (!conn.signal.aborted) {
						const events = service.store.events(cursor, 50);
						if (!events.length) break;
						for (const event of events) {
							await send({ event });
							cursor = event.seq;
						}
					}
				})()
					.catch(() => conn.cancel())
					.finally(() => {
						active = false;
					}),
			);
		};
		service.listeners.add(wake);
		await send({ ready: true, cursor });
		wake();
	}
	let started = false;
	ws.on("error", () => conn.cancel());
	ws.on("close", () => {
		clearTimeout(expire);
		conn.cancel();
	});
	ws.on("message", (raw, binary) => {
		if (started || binary) {
			conn.cancel();
			return;
		}
		started = true;
		clearTimeout(expire);
		service.track(
			Promise.resolve()
				.then(() => begin(parse(raw)))
				.catch(async (error) => {
					try {
						await send({ error: failure(error) });
					} finally {
						conn.cancel();
					}
				}),
		);
	});
}
const idOrMethod = { type: "string", maxLength: 128 };
export async function start(options) {
	const { token, port = 0 } = options;
	let service;
	try {
		check(!options.runtimeFactory || !options.runtime, "运行时入口重复");
		check(typeof token === "string" && /^[\w-]{32,128}$/.test(token), "缺少有效的本地身份凭据");
		service = new Gateway(options);
	} catch (e) {
		await options.runtime?.close();
		throw e;
	}
	const bearer = Buffer.from(`Bearer ${token}`);

	const sockets = new Set();
	const wss = new WebSocketServer({ noServer: true, maxPayload: maxFrame, perMessageDeflate: false });
	const server = createServer((req, res) => {
		res.setHeader("Content-Type", "application/json; charset=utf-8");
		res.setHeader("Cache-Control", "no-store");
		const conn = connection(service, () => {
			if (!res.writableEnded) res.destroy();
		});
		res.on("close", () => conn.cancel());
		const dispatch = async () => {
			authenticate(req, server.address().port, bearer);
			if (req.method === "GET" && req.url === "/v1/contract") return contract(service);
			check(req.method === "POST" && req.url === "/v1/rpc", "入口不存在", "NOT_FOUND");
			const input = await body(req);
			if (input?.method?.startsWith?.("workspace.") || input?.method === "search.files")
				conn.projectId = input.projectId;
			return service.call(input, req.headers["idempotency-key"], conn.signal);
		};
		service.track(
			dispatch().then(
				(result) => res.end(encode({ result })),
				(e) => {
					const error = failure(e);
					res.statusCode = errors[error.code];
					res.end(encode({ error }));
				},
			),
		);
	});
	server.on("connection", (socket) => {
		sockets.add(socket);
		socket.once("close", () => sockets.delete(socket));
	});
	server.on("upgrade", (req, socket, head) => {
		try {
			authenticate(req, server.address().port, bearer);
			check(["/v1/events", "/v1/stream"].includes(req.url), "订阅入口不存在");
			wss.handleUpgrade(req, socket, head, (ws) => subscribe(service, ws, req.url === "/v1/stream"));
		} catch {
			socket.end("HTTP/1.1 401 Unauthorized\r\nConnection: close\r\n\r\n");
		}
	});
	try {
		server.listen({ port, host: "127.0.0.1" });
		await once(server, "listening");
		// #191 引用 a3a98cf 的 gateway.mjs:108-125 与 projects.mjs:88-98。
		// 目录校验、数据库初始化和监听成功后才允许工厂创建原生绑定。
		options.desktop?.blockedBrowserOrigins?.add(`http://127.0.0.1:${server.address().port}`);
		if (options.runtimeFactory) service.runtime = options.runtimeFactory(service);
		service.wake();
	} catch (e) {
		server.close();
		await service.close();
		throw e;
	}
	let closing;
	return {
		port: server.address().port,
		close() {
			closing ??= (async () => {
				server.close();
				for (const socket of sockets) socket.destroy();
				wss.close();
				await service.close();
			})();
			return closing;
		},
	};
}
