import { startConfigured } from "./configured.mjs";

async function main() {
	const server = await startConfigured(process.argv[2], process.argv[3]);
	console.log(`Mio 127.0.0.1:${server.port}`);
	for (const name of ["SIGINT", "SIGTERM"]) process.once(name, () => server.close());
}
main().catch(() => {
	console.error("Mio 启动失败，请检查数据目录、配置、凭据和端口");
	process.exitCode = 1;
});
