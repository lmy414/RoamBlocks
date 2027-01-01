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
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

// 禁入路径：命中即拒，不看内容。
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

function scanContent(file, buf, problems) {
	if (isBinary(buf)) return;
	const text = buf.toString('utf8');
	for (const rule of CONTENT_RULES) {
		const re = new RegExp(rule.re.source, rule.re.flags.includes('g') ? rule.re.flags : `${rule.re.flags}g`);
		for (const m of text.matchAll(re)) {
			problems.push(`${file}:${lineOf(text, m.index)}  ${rule.name}`);
		}
	}
	for (const m of text.matchAll(ASSIGNMENT_RE)) {
		if (PLACEHOLDER_RE.test(m[1])) continue;
		problems.push(`${file}:${lineOf(text, m.index)}  口令或令牌赋值`);
	}
}

function check(mode) {
	const files = mode === 'staged' ? listStaged() : listTracked();
	const entries = mode === 'staged' ? stagedBlobs(files) : files.map(file => [file, null]);
	const problems = [];
	let scanned = 0;

	for (const [file, staged] of entries) {
		const posix = file.split(path.sep).join('/');
		for (const rule of FORBIDDEN_PATHS) {
			if (rule.re.test(posix)) problems.push(`${posix}  禁入路径：${rule.name}`);
		}
		const buf = staged ?? readWorking(file);
		if (!buf) continue;
		scanned++;
		scanContent(posix, buf, problems);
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
