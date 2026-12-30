import { spawnSync } from "node:child_process";
import {
	cpSync,
	existsSync,
	globSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { join, resolve, sep } from "node:path";
import { pathToFileURL } from "node:url";
import { parseArgs } from "node:util";
import { checkPageAssertions } from "./check-page-assertions.mjs";

const root = join(import.meta.dirname, "..");
const source = join(root, "plugins", "roamblocks-ui");
const modules = realpathSync(
	join(root, "plugins", "roamblocks-starter", "node_modules"),
);
const pi = join(modules, "@earendil-works", "pi-roam");
const manifest = JSON.parse(readFileSync(join(source, "package.json"), "utf8"));
const plugins = manifest.chord.plugins;
const { values } = parseArgs({
	options: { only: { type: "string" }, browser: { type: "boolean" } },
});
const browser = values.browser;
const requested =
	values.only === "all"
		? plugins
		: (values.only ?? "preview").split(",").map((name) => name.trim());
if (
	requested.some((name) => !plugins.includes(name) || !/^[\w-]+$/.test(name))
) {
	throw new Error(
		`--only 请指定 all 或逗号分隔的插件目录（${plugins.join(", ")}）`,
	);
}
const selected = plugins.filter((name) => requested.includes(name));
if (browser && !selected.includes("preview"))
	throw new Error("--browser 需要包含 preview");
// 跨插件页面测试直接导入工作台的九个入口，单插件检查不加载其他模块。
const workbench = plugins
	.filter((name) => name !== "preview")
	.every((name) => selected.includes(name));
for (const name of selected) {
	if (!existsSync(join(source, name, "plugin.json")))
		throw new Error(`缺少 ${name}/plugin.json`);
}
console.log(`检查插件：${selected.join(", ")}`);
const chrome =
	process.env.CHROMIUM_BIN ||
	(process.platform === "win32"
		? "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe"
		: undefined);
if (browser && (!chrome || !existsSync(chrome)))
	throw new Error("请用 CHROMIUM_BIN 指定本地 Chromium 可执行文件");

const local = join(root, ".local");
mkdirSync(local, { recursive: true });
const stage = mkdtempSync(join(realpathSync(local), ".tone-check-"));
const repository = join(stage, "roamblocks-ui");
const temp = join(stage, "tmp");
const dependencies = join(stage, "node_modules");
const env = {
	...process.env,
	TMPDIR: temp,
	TMP: temp,
	TEMP: temp,
	npm_config_offline: "true",
	PI_ROAM_BROWSER_TESTS: "0",
	PI_ROAM_SHOTS: temp,
};
const hook = [
	"--import",
	pathToFileURL(join(import.meta.dirname, "tone-junction.cjs")).href,
];
const tests = [
	"--max-old-space-size=1024",
	"--disable-warning=ExperimentalWarning",
	"--test",
	"--test-isolation=none",
	"--test-concurrency=1",
	"--test-timeout=120000",
	"--test-force-exit",
];

function run(label, args, timeout = 60_000) {
	console.log(`\n${label}`);
	const result = spawnSync(process.execPath, args, {
		cwd: repository,
		env,
		stdio: "inherit",
		timeout,
		killSignal: "SIGKILL",
	});
	if (result.error?.code === "ETIMEDOUT")
		throw new Error(`${label} 超时（${timeout} ms）`);
	if (result.error) throw result.error;
	if (result.status !== 0) {
		console.error(`${label} 失败（${result.signal ?? result.status}）`);
		process.exitCode = 1;
	}
}

function copyPackage() {
	mkdirSync(repository);
	const directories = ["shared", ...selected];
	if (values.only === undefined || browser || workbench)
		directories.push("test");
	for (const name of ["biome.json", "tsconfig.json", ...directories]) {
		cpSync(join(source, name), join(repository, name), {
			recursive: true,
			filter(path) {
				if (lstatSync(path).isSymbolicLink())
					throw new Error(`测试副本拒绝链接 ${path}`);
				if (name === "test" && path.endsWith("workbench.test.tsx"))
					return workbench;
				if (name === "test" && path.endsWith(".browser.test.ts"))
					return values.only === undefined || Boolean(browser);
				return !path.split(sep).includes("node_modules");
			},
		});
	}
	manifest.chord.plugins = selected;
	writeFileSync(
		join(repository, "package.json"),
		`${JSON.stringify(manifest, null, "\t")}\n`,
	);
	const config = {
		extends: "../roamblocks-ui/tsconfig.json",
		include: directories.map((name) => `../roamblocks-ui/${name}/**/*`),
	};
	writeFileSync(join(temp, "tsconfig.json"), JSON.stringify(config));
}

function runTests() {
	const files = globSync(
		["shared", ...selected, "test"].map(
			(name) => `${name}/**/*.test.{mjs,ts,tsx}`,
		),
		{
			cwd: repository,
		},
	)
		.filter((file) => !/(^|[./\\])(integration|browser)\.test\./.test(file))
		.sort();
	const pages = files.filter((file) => file.endsWith(".tsx"));
	const units = files.filter((file) => !file.endsWith(".tsx"));
	if (units.length) {
		run(
			"单元测试",
			[
				...tests,
				"--import",
				"@earendil-works/pi-roam/v1/testing/register",
				...units,
			],
			180_000,
		);
	}
	if (pages.length) {
		checkPageAssertions(pages, (file) =>
			readFileSync(join(repository, file), "utf8"),
		);
		run(
			"页面测试",
			[
				...tests,
				"--import",
				"@earendil-works/pi-roam/v1/testing/page",
				...pages,
			],
			180_000,
		);
	}
}

function screenshots() {
	if (!process.env.PI_ROAM_SHOTS) return "";
	const path = resolve(process.env.PI_ROAM_SHOTS);
	const prefix = `${realpathSync(local)}${sep}`;
	if (!path.startsWith(prefix))
		throw new Error("PI_ROAM_SHOTS 请指定仓库 .local/ 下的目录");
	mkdirSync(path, { recursive: true });
	if (!realpathSync(path).startsWith(prefix))
		throw new Error("截图目录链接超出 .local/");
	return path;
}

try {
	mkdirSync(temp);
	copyPackage();
	// 仅在当前副本的父目录解析 Starter 已有依赖。先解除链接再删除副本。
	symlinkSync(
		modules,
		dependencies,
		process.platform === "win32" ? "junction" : "dir",
	);
	run("TypeScript", [
		join(modules, "typescript", "bin", "tsc"),
		"-p",
		temp,
		"--noEmit",
	]);
	run("Biome", [
		join(modules, "@biomejs", "biome", "bin", "biome"),
		"check",
		"--error-on-warnings",
		".",
	]);
	runTests();
	run("Pi Roam 插件检查", [
		...hook,
		join(pi, "dist", "pi-roam.js"),
		"plugin",
		"check",
		".",
	]);
	if (browser) {
		env.CHROMIUM_BIN = realpathSync(chrome);
		env.PI_ROAM_BROWSER_TESTS = "1";
		env.TONE_UI_SHOTS = screenshots();
		run(
			"Pi Roam 无头浏览器测试",
			[
				...hook,
				...tests,
				"--import",
				"@earendil-works/pi-roam/v1/testing/register",
				"test/preview.browser.test.ts",
			],
			180_000,
		);
	}
} finally {
	if (existsSync(dependencies)) unlinkSync(dependencies);
	rmSync(stage, { recursive: true, force: true, maxRetries: 5 });
}
