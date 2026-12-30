// 静默约束回归（PM-011）：只核对固定入口的子进程选项，不做全仓库关键词扫描。
// - scripts/isolated-retire.test.mjs、scripts/worktree-retirement.test.mjs：从 node:child_process 导入的入口
//   （含 as 别名、命名空间导入和 promisify 别名）每次调用都带 windowsHide: true，没有 stdio: "inherit"，不启动浏览器。
// - scripts/test-home-update.py：每处 subprocess 调用都带 creationflags=NO_WINDOW，浏览器只 headless=True。
// 零依赖：把字符串、注释和正则遮成空格后按括号配对取调用文本。选项名在遮罩文本里查，选项值在原文里查。
// 末尾用内联夹具验证判据本身会拒绝：缺 windowsHide、stdio: "inherit"、headless=False、漏掉导入别名。
// 运行：node --test scripts/test-quiet.test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";

const root = join(import.meta.dirname, "..");
const jsEntries = ["scripts/isolated-retire.test.mjs", "scripts/worktree-retirement.test.mjs"];
const pyEntry = "scripts/test-home-update.py";
const childApi = ["execFile", "execFileSync", "spawn", "spawnSync", "fork"];
const pyCalls = ["subprocess.run", "subprocess.Popen", "subprocess.call", "subprocess.check_call", "subprocess.check_output"];
const blank = (s) => s.replace(/[^\n]/g, " ");

/** 遮掉 JS 的字符串、模板、注释和正则，保留长度与换行。 */
function maskJs(text) {
	let out = "";
	let prev = "";
	for (let i = 0; i < text.length; ) {
		const c = text[i];
		if (c === "/" && text[i + 1] === "/") {
			const end = text.indexOf("\n", i);
			const stop = end < 0 ? text.length : end;
			out += blank(text.slice(i, stop));
			i = stop;
			continue;
		}
		if (c === "/" && text[i + 1] === "*") {
			const end = text.indexOf("*/", i + 2);
			const stop = end < 0 ? text.length : end + 2;
			out += blank(text.slice(i, stop));
			i = stop;
			continue;
		}
		if (c === '"' || c === "'" || c === "`") {
			let j = i + 1;
			while (j < text.length && text[j] !== c) j += text[j] === "\\" ? 2 : 1;
			const stop = Math.min(j + 1, text.length);
			out += blank(text.slice(i, stop));
			i = stop;
			prev = c;
			continue;
		}
		if (c === "/" && (prev === "" || "(,=:[!&|?{};+-*%<>~^".includes(prev))) {
			let j = i + 1;
			let inClass = false;
			while (j < text.length && text[j] !== "\n") {
				if (text[j] === "\\") j += 2;
				else if (text[j] === "[") (inClass = true), j++;
				else if (text[j] === "]") (inClass = false), j++;
				else if (text[j] === "/" && !inClass) break;
				else j++;
			}
			const stop = Math.min(j + 1, text.length);
			out += blank(text.slice(i, stop));
			i = stop;
			prev = "/";
			continue;
		}
		out += c;
		if (!/\s/.test(c)) prev = c;
		i++;
	}
	return out;
}

/** 遮掉 Python 的字符串和注释，保留长度与换行。 */
function maskPy(text) {
	let out = "";
	for (let i = 0; i < text.length; ) {
		const c = text[i];
		if (c === "#") {
			const end = text.indexOf("\n", i);
			const stop = end < 0 ? text.length : end;
			out += blank(text.slice(i, stop));
			i = stop;
			continue;
		}
		if (c === '"' || c === "'") {
			const end = text.startsWith(c.repeat(3), i) ? c.repeat(3) : c;
			let j = i + end.length;
			while (j < text.length) {
				if (text[j] === "\\") j += 2;
				else if (text.startsWith(end, j)) break;
				else j++;
			}
			const stop = Math.min(j + end.length, text.length);
			out += blank(text.slice(i, stop));
			i = stop;
			continue;
		}
		out += c;
		i++;
	}
	return out;
}

/** 取每个 name( 调用的行号、遮罩后的代码和原文；前面是标识符字符或点号的不算入口调用。 */
function callSites(masked, text, name) {
	const sites = [];
	for (let at = masked.indexOf(`${name}(`); at >= 0; at = masked.indexOf(`${name}(`, at + 1)) {
		// 成员调用（blank.exec、obj.spawn）不是本文件导入的入口：只有登记过的命名空间形式（cp.spawn）才按整名匹配。
		// 名字自带点号（cp.spawn、subprocess.run）时整名已是限定形式，不看前面的点号。
		let back = at - 1;
		while (back >= 0 && /\s/.test(masked[back])) back--;
		const before = masked[back] ?? "";
		if ((before === "." && !name.includes(".")) || /[A-Za-z0-9_$]/.test(before)) continue;
		let depth = 0;
		let end = at + name.length;
		for (; end < masked.length; end++) {
			if (masked[end] === "(") depth++;
			else if (masked[end] === ")" && --depth === 0) break;
		}
		sites.push({
			line: masked.slice(0, at).split("\n").length,
			code: masked.slice(at, end + 1),
			source: text.slice(at, end + 1),
		});
	}
	return sites;
}

/** 本地可用的子进程入口名：命名导入（含 as 别名）、命名空间导入、promisify 别名。 */
function childNames(text) {
	const names = new Set();
	for (const m of text.matchAll(/import\s*\{([^}]*)\}\s*from\s*["']node:child_process["']/g)) {
		for (const part of m[1].split(",")) {
			const [imported, local] = part.trim().split(/\s+as\s+/);
			if (childApi.includes(imported)) names.add(local ?? imported);
		}
	}
	for (const m of text.matchAll(/import\s*\*\s*as\s+(\w+)\s+from\s*["']node:child_process["']/g)) {
		for (const api of childApi) names.add(`${m[1]}.${api}`);
	}
	for (const m of text.matchAll(/(\w+)\s*=\s*promisify\(\s*(\w+)\s*\)/g)) if (names.has(m[2])) names.add(m[1]);
	return [...names];
}

function checkJs(text, label) {
	const masked = maskJs(text);
	const problems = [];
	if (/\bplaywright\b/.test(masked)) problems.push(`${label} 不应启动浏览器`);
	const names = childNames(text);
	if (!names.length) problems.push(`${label} 没有从 node:child_process 导入入口`);
	const sites = names.flatMap((name) => callSites(masked, text, name));
	if (!sites.length) problems.push(`${label} 没有找到子进程调用`);
	for (const site of sites) {
		if (!/windowsHide\s*:\s*true/.test(site.code)) problems.push(`${label}:${site.line} 缺少 windowsHide: true`);
		// 选项名在代码里，字符串值在原文里；只看遮罩文本会漏掉 "inherit"。
		if (/\bstdio\s*:/.test(site.code) && /\bstdio\s*:\s*["']inherit["']/.test(site.source)) {
			problems.push(`${label}:${site.line} 用 stdio: "inherit" 接管了终端`);
		}
	}
	return problems;
}

function checkPy(text, label) {
	const masked = maskPy(text);
	const problems = [];
	if (!text.includes('NO_WINDOW = getattr(subprocess, "CREATE_NO_WINDOW", 0)')) problems.push(`${label} 缺少 NO_WINDOW 定义`);
	const sites = pyCalls.flatMap((name) => callSites(masked, text, name));
	if (!sites.length) problems.push(`${label} 没有找到 subprocess 调用`);
	for (const site of sites) {
		if (!site.code.includes("creationflags=NO_WINDOW")) problems.push(`${label}:${site.line} 缺少 creationflags=NO_WINDOW`);
	}
	const launches = callSites(masked, text, "chromium.launch");
	if (launches.length !== 1) problems.push(`${label} 应只有一处浏览器启动，实际 ${launches.length} 处`);
	for (const site of launches) {
		if (!/\bheadless=True\b/.test(site.code) || /headless=False/.test(site.code)) {
			problems.push(`${label}:${site.line} 浏览器必须只以 headless=True 启动`);
		}
	}
	return problems;
}

for (const file of jsEntries) {
	test(`${file} 的子进程隐藏控制台且不接管终端`, () => {
		assert.deepEqual(checkJs(readFileSync(join(root, file), "utf8"), file), []);
	});
}

test(`${pyEntry} 的子进程静默且浏览器只 headless`, () => {
	assert.deepEqual(checkPy(readFileSync(join(root, pyEntry), "utf8"), pyEntry), []);
});

test("判据本身：缺 windowsHide、接管终端、headless=False 和漏掉的别名都会被拒绝", () => {
	const js = (body, imports = 'import { spawnSync } from "node:child_process";') =>
		`${imports}\nfunction run() {\n\t${body}\n}\n`;
	const alias = 'import { spawn as xyz } from "node:child_process";';
	const ok = js('spawnSync("git", ["status"], { windowsHide: true });');
	assert.deepEqual(checkJs(ok, "ok"), []);
	assert.deepEqual(checkJs(js("xyz('git', [], { windowsHide: true });", alias), "ok"), []);
	assert.deepEqual(checkJs(js('cp.spawn("git", [], { windowsHide: true });', 'import * as cp from "node:child_process";'), "ok"), []);
	assert.match(checkJs(js('spawnSync("git", ["status"], { windowsHide: true, stdio: "inherit" });'), "bad").join("；"), /stdio/);
	assert.match(checkJs(js("spawnSync('git', [], { windowsHide: true, stdio: 'inherit' });"), "bad").join("；"), /stdio/);
	assert.match(checkJs(js('spawnSync("git", ["status"], { encoding: "utf8" });'), "bad").join("；"), /windowsHide/);
	assert.match(checkJs(js("xyz('git', []);", alias), "bad").join("；"), /windowsHide/);
	assert.match(
		checkJs(js('cp.spawn("git", []);', 'import * as cp from "node:child_process";'), "bad").join("；"),
		/windowsHide/,
	);
	// 成员调用不是入口：blank.exec 是本地对象的语句，promisify 别名 exec 另在别处合规调用。
	const withExec = 'import { execFile } from "node:child_process";\nconst exec = promisify(execFile);';
	const member = `${withExec}\nfunction run() {\n\tconst blank = { exec: () => {} };\n\tblank.exec("CREATE TABLE t");\n\texec("git", ["status"], { windowsHide: true });\n}\n`;
	assert.deepEqual(checkJs(member, "ok"), []);
	assert.match(checkJs(`${withExec}\nconst blank = { exec: () => {} };\nblank.exec("CREATE TABLE t");\n`, "bad").join("；"), /没有找到子进程调用/);
	// 注释里提到 stdio: "inherit" 不算接管终端：选项名必须在代码里。
	assert.deepEqual(checkJs(js('// stdio: "inherit" 只是注释\n\tspawnSync("git", [], { windowsHide: true });'), "ok"), []);

	const py = (call, launch = "chromium.launch(headless=True)") =>
		`import subprocess\nNO_WINDOW = getattr(subprocess, "CREATE_NO_WINDOW", 0)\n${call}\n${launch}\n`;
	assert.deepEqual(checkPy(py("subprocess.run(['git'], capture_output=True, creationflags=NO_WINDOW)"), "ok"), []);
	assert.match(checkPy(py("subprocess.run(['git'], capture_output=True)"), "bad").join("；"), /creationflags/);
	assert.match(
		checkPy(py("subprocess.run(['git'], capture_output=True, creationflags=NO_WINDOW)", "chromium.launch(headless=False)"), "bad").join("；"),
		/headless/,
	);
});
