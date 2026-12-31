import { readFileSync } from "node:fs";
import { startConfigured } from "../configured.mjs";

if (!process.send) throw Error("需要本机桥接进程");
let stopping = false;
let service;
async function close() {
	if (stopping) return;
	stopping = true;
	await service?.close();
	if (process.connected) process.disconnect();
}
process.on("message", (message) => {
	if (message === "close") void close();
});
process.once("disconnect", () => void close());

async function start() {
	const [, , directory, configFile] = process.argv;
	const { port } = JSON.parse(readFileSync(configFile, "utf8"));
	if (!directory || !Number.isInteger(port) || port < 1 || port > 65535) throw Error("需要固定服务端口");
	service = await startConfigured(directory, configFile);
	if (stopping) return service.close();
	if (service.port !== port) throw Error("实际服务端口不符");
	const response = await fetch("http://127.0.0.1:" + port + "/v1/rpc", {
		method: "POST",
		headers: { authorization: "Bearer " + process.env.MIO_TOKEN, "content-type": "application/json" },
		body: JSON.stringify({ method: "service.status", params: {} }),
		signal: AbortSignal.timeout(3000),
		redirect: "error",
	});
	if (!response.ok || typeof (await response.json()).result?.available !== "boolean")
		throw Error("服务未就绪");
	if (!stopping) process.send({ ready: true, port });
}

start().catch(async () => {
	if (process.connected) process.send({ ready: false, code: "UNAVAILABLE" });
	process.exitCode = 1;
	await close();
});
