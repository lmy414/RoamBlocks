import { spawnSync } from "node:child_process";
import {
	copyFileSync,
	mkdirSync,
	mkdtempSync,
	readdirSync,
	readFileSync,
	realpathSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

const root = join(import.meta.dirname, "..");
const starter = join(root, "plugins", "roamblocks-starter");
const source = join(root, "plugins", "roamblocks-bunny");
const modules = join(starter, "node_modules");
const pi = join(modules, "@earendil-works", "pi-roam");
const flags = process.argv.slice(2);
const extraCheck = flags.includes("--plugin-check");
const browser = flags.includes("--browser");
if (flags.length !== Number(extraCheck) + Number(browser)) {
	throw new Error("用法：node scripts/check-bunny.mjs [--plugin-check] [--browser]");
}
const chrome =
	process.env.CHROMIUM_BIN ||
	(process.platform === "win32" ? "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe" : undefined);
if (browser && !chrome) throw new Error("请在 CHROMIUM_BIN 指定本地 Chromium 可执行文件");

// 依赖目录避开 starter 的配置扫描。Pi 注册器负责加载其中的 TypeScript。
const stage = mkdtempSync(join(realpathSync(modules), ".bunny-check-"));
const plugin = join(stage, "roamblocks-bunny");
const temp = join(stage, "tmp");
const env = { ...process.env, TMPDIR: temp, TMP: temp, TEMP: temp, npm_config_offline: "true" };
const junction =
	process.platform === "win32"
		? ["--import", pathToFileURL(join(import.meta.dirname, "bunny-junction.cjs")).href]
		: [];

function run(label, args, options = {}) {
	console.log(`\n${label}`);
	const result = spawnSync(process.execPath, args, { cwd: plugin, env, stdio: "inherit", ...options });
	if (result.error?.code === "ETIMEDOUT") throw new Error(`${label} 超时（${options.timeout} ms）`);
	if (result.error) throw result.error;
	if (result.status !== 0) {
		console.error(`${label} 失败（${result.signal ?? result.status}）`);
		process.exitCode = 1;
	}
}

try {
	mkdirSync(plugin);
	mkdirSync(temp);

	const files = readdirSync(source, { withFileTypes: true })
		.filter((entry) => entry.isFile())
		.map((entry) => entry.name);
	const tests = files.filter((name) => name.endsWith(".test.mjs")).sort();
	const pages = files.filter((name) => name.endsWith(".test.tsx")).sort();
	const browsers = files.filter((name) => name.endsWith(".browser.test.ts")).sort();
	const integration = files
		.filter((name) => name === "integration.test.ts" || name.endsWith(".integration.test.ts"))
		.sort();
	const required = ["package.json", "plugin.json", "plugin.ts", "README.md", "integration.test.ts"];
	const missing = required.filter((name) => !files.includes(name));
	if (missing.length) throw new Error(`Bunny 缺少必需文件 ${missing.join(", ")}`);
	if (!tests.length) throw new Error("缺少 Bunny 单测");
	for (const name of files) copyFileSync(join(source, name), join(plugin, name));
	for (const name of ["tsconfig.json", "biome.json"]) {
		if (!files.includes(name)) copyFileSync(join(starter, name), join(plugin, name));
	}

	// 兼容只列出 *.ts 的旧配置，页面源码和测试都参与类型检查。
	const configPath = join(plugin, "tsconfig.json");
	const config = JSON.parse(readFileSync(configPath, "utf8"));
	if (config.include?.includes("*.ts") && !config.include.includes("*.tsx")) {
		config.include.push("*.tsx");
		writeFileSync(configPath, `${JSON.stringify(config, null, "\t")}\n`);
	}

	const register = ["--import", "@earendil-works/pi-roam/v1/testing/register"];
	const testOptions = ["--test", "--test-timeout=120000", "--test-concurrency=1"];
	run("Bunny 单测", [...register, ...testOptions, ...tests]);
	if (pages.length) {
		run(
			"Bunny 页面测试",
			[
				"--disable-warning=ExperimentalWarning",
				"--max-old-space-size=1536",
				"--import",
				"@earendil-works/pi-roam/v1/testing/page",
				...testOptions,
				"--test-force-exit",
				...pages,
			],
			{ timeout: 180_000, killSignal: "SIGKILL" },
		);
	}
	run("TypeScript", [join(modules, "typescript", "bin", "tsc"), "-p", ".", "--noEmit"]);
	run("Biome", [join(modules, "@biomejs", "biome", "bin", "biome"), "check", "--error-on-warnings", "."]);
	run("Pi Roam 集成测试", [...junction, ...register, ...testOptions, ...integration]);
	if (browser) {
		if (!browsers.length) throw new Error("缺少 Bunny 浏览器测试");
		// 项目 BOT 标记由 Lead 提供。只在隔离浏览器中装载它的运行文件。
		const lead = join(root, "plugins", "roamblocks-lead");
		const stagedLead = join(stage, "roamblocks-lead");
		mkdirSync(stagedLead);
		for (const entry of readdirSync(lead, { withFileTypes: true })) {
			if (entry.isFile() && /^(plugin\.json|.+\.(ts|tsx|css))$/.test(entry.name) && !entry.name.includes(".test.")) {
				copyFileSync(join(lead, entry.name), join(stagedLead, entry.name));
			}
		}
		const shots = process.env.PI_ROAM_SHOTS ? resolve(process.env.PI_ROAM_SHOTS) : temp;
		mkdirSync(shots, { recursive: true });
		run("Pi Roam 无头浏览器测试", [...junction, ...register, ...testOptions, "--test-force-exit", ...browsers], {
			env: { ...env, PI_ROAM_BROWSER_TESTS: "1", CHROMIUM_BIN: chrome, PI_ROAM_SHOTS: shots },
		});
	}
	if (extraCheck) run("Pi Roam 插件检查", [...junction, join(pi, "dist", "pi-roam.js"), "plugin", "check", "."]);
} finally {
	rmSync(stage, { recursive: true, force: true, maxRetries: 5 });
}
