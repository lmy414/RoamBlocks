import { execFileSync } from "node:child_process";
import { mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const root = realpathSync.native(process.env.MIO_TEST_PI);
const tsc = realpathSync.native(process.env.MIO_TEST_TSC);
const modules = resolve(root, "../..");
const config = {
	extends: join(root, "config/tsconfig.plugin.json"),
	compilerOptions: {
		typeRoots: [join(modules, "@types")],
		paths: {
			"@earendil-works/pi-roam/v1": [join(root, "dist/src/api/v1/index.d.ts")],
			"@earendil-works/pi-roam/v1/server": [join(root, "dist/src/api/v1/server.d.ts")],
			"@earendil-works/pi-roam/v1/worker": [join(root, "dist/src/api/v1/worker.d.ts")],
			"@earendil-works/pi-roam/v1/worker/*": [join(root, "dist/plugins/*/contract.worker.d.ts")],
			"@earendil-works/pi-roam/v1/*": [join(root, "dist/plugins/*/contract.d.ts")],
		},
	},
	include: [resolve(import.meta.dirname, "../../../plugins/roamblocks-bridge/*.ts")],
};
const dir = mkdtempSync(join(tmpdir(), "mio-bridge-check-"));
try {
	const file = join(dir, "tsconfig.json");
	writeFileSync(file, JSON.stringify(config));
	execFileSync(process.execPath, [tsc, "-p", file], { stdio: "pipe", windowsHide: true, timeout: 30000 });
	console.log("Mio 桥接插件类型检查通过");
} catch (error) {
	process.stderr.write(error.stdout ?? "检查失败");
	process.exitCode = 1;
} finally {
	rmSync(dir, { recursive: true, force: true });
}
