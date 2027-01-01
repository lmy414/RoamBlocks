#!/usr/bin/env node
// RoamBlocks 门禁：零依赖，只要 node 和 git。
//
//   node scripts/guard.mjs staged          提交前，检查已暂存的内容（从 git 索引读）
//   node scripts/guard.mjs all             推送前和 CI，检查全部已跟踪文件（从工作区读）
//   node scripts/guard.mjs install-hooks   把 scripts/git-hooks 装成 git hooks
//
// 检查四类问题：禁入路径、密钥与 owner 登录链接、本机路径（用户目录/临时目录/工程私有依赖）、合并冲突标记。
// 命中时只报文件名、行号和规则名，不把命中内容打印出来。

import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, lstatSync, readFileSync } from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

// #294 / docs/工程资产清单.md：规则照旧扫描；站长只授权此固定的公开上游原件按来源豁免。
// 命中仍是门禁发现，不代表它们都已判为误报。
// 摘要沿用 b5b86a44 的 scripts/release.mjs:67（sha，直接哈希原始字节）；不做换行转换。
// 上游同步须同审固定提交、清单及硬编码摘要；null 禁用豁免，不从运行环境取得信任锚。
const ORCA_UPSTREAM = '0b8f0a3a6cffa6bd27ed73663a74889b1fc7099c';
const ORCA_MANIFEST_PATH = 'scripts/orca-reviewed.json';
const ORCA_MANIFEST_SHA256 = '8e83ed946e528344cdf479bd201b309e60f369dcd0652c7018d5758289f042e1';
const SHA256_RE = /^[a-f0-9]{64}$/;
const sha256 = buf => createHash('sha256').update(buf).digest('hex');

// 禁入路径规则只看路径；命中照常阻断，除非该文件精确符合下方 #294 的来源豁免。
const FORBIDDEN_PATHS = [
	{ name: '运行时与依赖（.local/、node_modules/）', re: /(?:^|\/)(?:\.local|node_modules)\// },
	{ name: '日志', re: /(?:^|\/)logs?\// },
	{ name: '日志文件', re: /\.log$/ },
	{ name: '环境变量文件', re: /(?:^|\/)\.env(?:\.[^/]+)?$/ },
	{ name: '密钥或证书文件', re: /\.(?:pem|key|p12|pfx)$/ },
	{ name: '密钥目录', re: /(?:^|\/)(?:secrets?|credentials[^/]*)\// },
	{ name: '本地设置文件', re: /\.local$/ },
];

const DRIVE_PREFIX = String.raw`(?:[A-Za-z]:(?:\\\\|[\\/])|\/[A-Za-z]\/)`;
const SEP = String.raw`(?:\\\\|[\\/])`;

function localPathRule(name, buildBody) {
	const unquoted = `(?<![A-Za-z0-9._/-])${DRIVE_PREFIX}${buildBody(String.raw`\s`)}`;
	const quoted = `(?<=['"\`])${DRIVE_PREFIX}${buildBody(String.raw`\r\n`)}`;
	return { name, re: new RegExp(`(?:${quoted}|${unquoted})`, 'i') };
}

// 内容规则：每一项返回命中的位置。
const CONTENT_RULES = [
	{ name: 'GitHub 令牌', re: /\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b/ },
	{ name: 'npm 令牌', re: /\bnpm_[A-Za-z0-9]{30,}\b/ },
	{ name: 'AWS 访问密钥', re: /\bAKIA[0-9A-Z]{16}\b/ },
	{ name: '私钥', re: /-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----/ },
	{ name: 'Slack 令牌', re: /\bxox[baprs]-[A-Za-z0-9-]{10,}\b/ },
	{ name: 'OpenAI 风格密钥', re: /\bsk-[A-Za-z0-9_-]{20,}\b/ },
	{ name: 'JWT', re: /\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b/ },
	{ name: 'URL 里的账号密码', re: /\b[a-z][a-z0-9+.-]*:\/\/[^\s/:@]+:[^\s/@]+@/i },
	// 文档里允许占位写法（#<一次性口令>、#……），只拦真实口令。
	{ name: 'Pi Roam owner 登录链接', re: /_pi-roam\/sign-in\/owner\/#(?![<\s…])[^\s'"`)\]}]+/ },
	{ name: '合并冲突标记', re: /^(?:<{7}|>{7}) /m },
	// 本机用户名会随路径泄出去。占位写法（<用户名>）不算。
	{ name: '本机用户目录路径', re: /(?<![A-Za-z0-9._/-])(?:[A-Za-z]:[\\/]Users[\\/]|\/(?:Users|home)\/)[^\s\\/'"<>)]+/i },
	// Windows 临时目录常含本机用户或编号子目录；保留环境变量、相对路径与脱敏占位。
	localPathRule(
		'本机临时目录路径',
		(ws) => String.raw`Temp${SEP}(?!\.{2,}${SEP})[^${ws}\\/'"\`<>)$%{}…]+${SEP}[^${ws}\\/'"\`<>)]+`,
	),
	// 任意工程绝对路径下的 .local/.../node_modules 会暴露本机工作区布局；保留相对路径、环境变量与脱敏占位。
	localPathRule(
		'本机工程私有依赖绝对路径',
		(ws) =>
			String.raw`(?:(?!\.{2,}${SEP})[^${ws}\\/'"\`<>)$%{}…]+${SEP})*\.local${SEP}(?:[^${ws}\\/'"\`<>)]+${SEP})*node_modules(?=$|[\s\\/'"\`<>).,;:])`,
	),
];

// 形如 password = "…" 的赋值。占位值不算。
const ASSIGNMENT_NAME = '口令或令牌赋值';
const ASSIGNMENT_RE = /(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?token|auth[_-]?token|token)\s*[:=]\s*["'`]([^"'`\s]{8,})["'`]/gi;
const PLACEHOLDER_RE =
	/^(?:x{3,}|\.{3,}|\*{3,}|<[^>]*>|\$\{[^}]*\}|\{\{[^}]*\}\}|%[A-Z_]+%|your[_-]|changeme|placeholder|example|dummy|redacted|todo|none|null|undefined|true|false|empty)/i;

function git(args, options = {}) {
	return execFileSync('git', args, { cwd: ROOT, encoding: 'buffer', maxBuffer: 256 * 1024 * 1024, windowsHide: true, ...options });
}

function listStaged() {
	return git(['diff', '--cached', '--name-only', '--diff-filter=ACMR', '-z']).toString('utf8').split('\0').filter(Boolean);
}

function listTracked() {
	return git(['ls-files', '-z']).toString('utf8').split('\0').filter(Boolean);
}

// Git 2.43 git-cat-file --batch -Z uses NUL around raw, length-delimited blobs.
// Read stage 0, including paths with spaces or newlines. A failed read must stop the check.
function* stagedBlobs(files) {
	for (let start = 0; start < files.length; start += 256) {
		const batch = files.slice(start, start + 256);
		const input = batch.map(file => `:0:${file}\0`).join('');
		let data;
		try {
			data = git(['cat-file', '--batch', '-Z'], { input: Buffer.from(input), stdio: 'pipe' });
		} catch (err) {
			// Older Git lacks -Z. Large batches can also exceed the process buffer.
			if (err.status !== 129 && err.code !== 'ENOBUFS') throw err;
			for (const file of batch) yield [file, git(['show', `:0:${file}`])];
			continue;
		}
		let offset = 0;
		for (const file of batch) {
			const header = data.indexOf(0, offset);
			const match = /^[0-9a-f]+ blob (\d+)$/.exec(data.toString('ascii', offset, header));
			if (header < 0 || !match) throw new Error(`无法读取暂存文件 ${file}`);
			const end = header + 1 + Number(match[1]);
			if (data[end] !== 0) throw new Error(`暂存内容不完整 ${file}`);
			yield [file, data.subarray(header + 1, end)];
			offset = end + 1;
		}
	}
}

// 按 stage 0 的 Git 路径和文件模式校验；不接受符号链接、子模块或冲突状态。
function regularIndexModes() {
	const rows = git(['ls-files', '--stage', '-z', '--', ORCA_MANIFEST_PATH, 'vendor/orca/']);
	return new Map(rows.toString('utf8').split('\0').flatMap(row => {
		const match = /^(100(?:644|755)) [a-f0-9]+ 0\t([\s\S]+)$/.exec(row);
		return match ? [[match[2], match[1]]] : [];
	}));
}

function regularWorkingPath(file, gitMode) {
	const parts = file.split('/');
	try {
		let current = ROOT;
		for (const [i, part] of parts.entries()) {
			current = path.join(current, part);
			const st = lstatSync(current);
			if (i !== parts.length - 1) {
				if (!st.isDirectory()) return false;
				continue;
			}
			if (!st.isFile()) return false;
			// Windows 普通文件不保留 Unix 可执行位，仍由 Git 索引严格核对模式。
			if (process.platform !== 'win32' && Boolean(st.mode & 0o100) !== (gitMode === '100755')) return false;
		}
		return true;
	} catch {
		return false;
	}
}

// #294 观察到的正文规则名；不随新增规则扩张，也不允许 owner 链接或冲突标记。
// 这里只约束清单格式；不会仅凭规则名豁免任何命中。
const ORCA_CONTENT_RULES = new Set([
	'GitHub 令牌', 'AWS 访问密钥', '私钥', 'Slack 令牌', 'OpenAI 风格密钥', 'JWT',
	'URL 里的账号密码', '本机用户目录路径', ASSIGNMENT_NAME,
]);

function validOrcaPath(file) {
	return typeof file === 'string' && file.startsWith('vendor/orca/') &&
		!/[:\\\x00-\x1f\x7f\uFFFD]/.test(file) && file.split('/').every(part => part && !/[. ]$/.test(part));
}

function validOrcaFinding(file, line, rule) {
	if (!Number.isSafeInteger(line) || line < 0) return false;
	if (line !== 0) return ORCA_CONTENT_RULES.has(rule);
	if (!/\.tsx?$/.test(file)) return false;
	const dirs = file.split('/').slice(2, -1);
	if (rule === '禁入路径：日志') return dirs.includes('logs') && !dirs.includes('log');
	if (rule === '禁入路径：密钥目录') {
		return !dirs.includes('secret') && dirs.some(dir => dir === 'secrets' || dir.startsWith('credentials'));
	}
	return false;
}

function readOrcaManifest(mode) {
	if (ORCA_MANIFEST_SHA256 === null) return null;
	try {
		const modes = regularIndexModes();
		if (modes.get(ORCA_MANIFEST_PATH) !== '100644') return null;
		// staged 只信 stage 0；all 只读已跟踪的工作区文件。不在来源间回退。
		const buf = mode === 'staged' ? git(['show', `:0:${ORCA_MANIFEST_PATH}`], { stdio: 'pipe' }) :
			regularWorkingPath(ORCA_MANIFEST_PATH, '100644') ? readWorking(ORCA_MANIFEST_PATH) : null;
		if (!buf || sha256(buf) !== ORCA_MANIFEST_SHA256) return null;
		// findings 是原扫描顺序的 [行号, 规则名] 数组，保留重复命中；路径规则记为第 0 行。
		const manifest = JSON.parse(buf.toString('utf8'));
		if (manifest?.upstream !== ORCA_UPSTREAM || !Array.isArray(manifest.files) || Object.keys(manifest).length !== 2) return null;
		const files = new Map();
		for (const entry of manifest.files) {
			if (!entry || Object.keys(entry).length !== 4) return null;
			const { path: file, mode: gitMode, sha256: digest, findings } = entry;
			if (!validOrcaPath(file) || files.has(file) || (gitMode !== '100644' && gitMode !== '100755') ||
				typeof digest !== 'string' || !SHA256_RE.test(digest) ||
				!Array.isArray(findings) || findings.length === 0 || findings.some(f =>
					!Array.isArray(f) || f.length !== 2 || !validOrcaFinding(file, ...f))) return null;
			files.set(file, entry);
		}
		return { files, modes };
	} catch {
		// 不打印清单内容；不可读、无效或未绑定的清单不授予任何豁免。
		return null;
	}
}

function matchesOrcaManifest(entry, findings, buf) {
	return entry.findings.length === findings.length &&
		findings.every(([line, rule], i) => entry.findings[i][0] === line && entry.findings[i][1] === rule) &&
		entry.sha256 === sha256(buf);
}

function readWorking(file) {
	const full = path.join(ROOT, file);
	return existsSync(full) ? readFileSync(full) : null;
}

function isBinary(buf) {
	const end = Math.min(buf.length, 8000);
	for (let i = 0; i < end; i++) if (buf[i] === 0) return true;
	return false;
}

function lineOf(text, index) {
	let line = 1;
	for (let i = text.indexOf('\n'); i !== -1 && i < index; i = text.indexOf('\n', i + 1)) line++;
	return line;
}

function scanContent(buf, findings) {
	if (isBinary(buf)) return;
	const text = buf.toString('utf8');
	for (const rule of CONTENT_RULES) {
		const re = new RegExp(rule.re.source, rule.re.flags.includes('g') ? rule.re.flags : `${rule.re.flags}g`);
		for (const m of text.matchAll(re)) {
			findings.push([lineOf(text, m.index), rule.name]);
		}
	}
	for (const m of text.matchAll(ASSIGNMENT_RE)) {
		if (PLACEHOLDER_RE.test(m[1])) continue;
		findings.push([lineOf(text, m.index), ASSIGNMENT_NAME]);
	}
}

function check(mode) {
	const files = mode === 'staged' ? listStaged() : listTracked();
	const entries = mode === 'staged' ? stagedBlobs(files) : files.map(file => [file, null]);
	const manifest = readOrcaManifest(mode);
	const exempted = new Map();
	const problems = [];
	let scanned = 0;
	let exemptCount = 0;

	for (const [file, staged] of entries) {
		const posix = file.split(path.sep).join('/');
		const findings = [];
		for (const rule of FORBIDDEN_PATHS) {
			if (rule.re.test(posix)) findings.push([0, `禁入路径：${rule.name}`]);
		}
		const buf = staged ?? readWorking(file);
		if (buf) {
			scanned++;
			scanContent(buf, findings);
		}
		const entry = manifest?.files.get(file);
		if (entry && buf && manifest.modes.get(file) === entry.mode && (mode === 'staged' || regularWorkingPath(file, entry.mode)) &&
			matchesOrcaManifest(entry, findings, buf)) {
			for (const [, rule] of findings) exempted.set(rule, (exempted.get(rule) ?? 0) + 1);
			exemptCount += findings.length;
		} else {
			for (const [line, rule] of findings) problems.push(`${posix}${line === 0 ? '' : `:${line}`}  ${rule}`);
		}
	}

	if (exemptCount > 0) {
		const counts = [...exempted].map(([rule, count]) => `${rule} ${count}`).join('、');
		const log = problems.length ? console.error : console.log;
		log(`guard：固定 Orca 上游来源豁免 ${exemptCount} 个命中（${counts}）`);
	}

	if (problems.length > 0) {
		console.error(`guard：发现 ${problems.length} 个问题（${mode === 'staged' ? '已暂存' : '已跟踪'}文件）`);
		for (const p of problems) console.error(`  ${p}`);
		console.error('修复上述问题并重新检查后再提交。');
		return 1;
	}
	console.log(`guard：通过（${scanned} 个文件，${mode === 'staged' ? '已暂存' : '已跟踪'}）`);
	return 0;
}

function installHooks() {
	const hook = path.join(ROOT, 'scripts', 'git-hooks', 'pre-commit');
	if (!existsSync(hook)) {
		console.error(`guard：找不到 ${hook}`);
		return 1;
	}
	git(['config', 'core.hooksPath', 'scripts/git-hooks']);
	console.log('guard：已装 git hooks（core.hooksPath = scripts/git-hooks）');
	return 0;
}

const mode = process.argv[2] ?? 'staged';
const code = mode === 'install-hooks' ? installHooks() : mode === 'all' || mode === 'staged' ? check(mode) : (console.error('用法：guard.mjs staged | all | install-hooks'), 2);
process.exit(code);
