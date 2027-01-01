import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

test('large files pass both guards but content and path rules still apply', (t) => {
	const cwd = mkdtempSync(join(tmpdir(), 'mio-guard-'));
	t.after(() => rmSync(cwd, { recursive: true, force: true }));
	const env = { ...process.env };
	for (const key of ['GIT_DIR', 'GIT_WORK_TREE', 'GIT_INDEX_FILE', 'GIT_COMMON_DIR']) delete env[key];
	const options = { cwd, env, windowsHide: true, encoding: 'utf8' };
	const git = (...args) => execFileSync('git', args, options);
	const check = (mode, expected) => {
		const result = spawnSync(process.execPath, ['scripts/guard.mjs', mode], options);
		assert.equal(result.status, expected, result.stderr);
		return result.stderr;
	};
	git('init', '--quiet');
	git('config', 'core.autocrlf', 'false');
	mkdirSync(join(cwd, 'scripts'));
	copyFileSync(new URL('./guard.mjs', import.meta.url), join(cwd, 'scripts/guard.mjs'));
	const large = 'generated content\n'.repeat(66000);
	const file = join(cwd, 'sample.txt');
	writeFileSync(file, large);
	for (let i = 0; i < 257; i++) writeFileSync(join(cwd, `a ${i}.bin`), Buffer.from([0, 10, i]));
	git('add', 'sample.txt', '*.bin');
	check('staged', 0);
	check('all', 0);
	writeFileSync(file, large + 'ghp_' + 'a'.repeat(36) + '\n' + '<'.repeat(7) + ' HEAD\n');
	check('staged', 0);
	const working = check('all', 1);
	assert.match(working, /GitHub 令牌/);
	assert.match(working, /合并冲突标记/);
	git('add', 'sample.txt');
	writeFileSync(file, large);
	const staged = check('staged', 1);
	assert.match(staged, /GitHub 令牌/);
	assert.match(staged, /合并冲突标记/);
	check('all', 0);
	writeFileSync(join(cwd, '.env'), '');
	git('add', '-f', '.env');
	for (const mode of ['staged', 'all']) assert.match(check(mode, 1), /禁入路径/);
});

test('local temp and project dependency absolute path rules catch variants without blocking safe examples', (t) => {
	const cwd = mkdtempSync(join(tmpdir(), 'mio-guard-paths-'));
	t.after(() => rmSync(cwd, { recursive: true, force: true }));
	const env = { ...process.env };
	for (const key of ['GIT_DIR', 'GIT_WORK_TREE', 'GIT_INDEX_FILE', 'GIT_COMMON_DIR']) delete env[key];
	const options = { cwd, env, windowsHide: true, encoding: 'utf8' };
	const git = (...args) => execFileSync('git', args, options);
	const check = (mode, expected) => {
		const result = spawnSync(process.execPath, ['scripts/guard.mjs', mode], options);
		assert.equal(result.status, expected, result.stderr);
		return result.stderr;
	};
	git('init', '--quiet');
	git('config', 'core.autocrlf', 'false');
	mkdirSync(join(cwd, 'scripts'));
	copyFileSync(new URL('./guard.mjs', import.meta.url), join(cwd, 'scripts/guard.mjs'));

	// Safe negative examples: relative paths, env vars, Unix /tmp, and sanitized placeholders.
	const safeLines = [
		'D:' + '\\' + 'Temp' + '\\' + '<用户名>' + '\\' + 'pi-roam-repository-*',
		'C:' + '/' + 'Temp' + '/' + '${USER}' + '/' + 'sub',
		'C:' + '\\' + 'Temp' + '\\' + '%USERNAME%' + '\\' + 'sub',
		'C:' + '/' + 'Temp' + '/' + '...' + '/' + 'sub',
		'%TEMP%' + '\\' + 'alice' + '\\' + 'sub',
		'$TMPDIR' + '/' + 'alice' + '/' + 'sub',
		'Temp' + '/' + 'alice' + '/' + 'sub',
		'/' + 'tmp' + '/' + 'alice' + '/' + 'sub',
		'.local' + '/' + 'roam' + '/' + 'node_modules' + '/' + 'pkg',
		'./.local' + '/' + 'node26' + '/' + 'node_modules',
		'$REPO_ROOT' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules',
		'E:' + '/' + '<workspace>' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules',
		'E:' + '/' + '...' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules',
		'"' + 'D:' + '\\' + 'Temp' + '\\' + '<用户名>' + '\\' + 'sub dir' + '"',
		'"' + 'E:' + '/' + '<my workspace>' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules' + '"',
		'https://example.com/c/Temp/alice/sub',
	].join('\n');

	const doc = join(cwd, 'notes.md');
	writeFileSync(doc, safeLines + '\n');
	git('add', 'notes.md');
	check('staged', 0);
	check('all', 0);

	// Positive examples: forward slash, backslash, escaped backslash, Git Bash, and quoted spaces.
	// Constructed dynamically so this test file itself stays clean under `guard.mjs all`.
	const tempVariants = [
		'C:' + '/' + 'Temp' + '/' + 'alice' + '/' + 'go-build123' + '/' + 'app.test.exe',
		'D:' + '\\' + 'Temp' + '\\' + 'bob' + '\\' + 'go-build456' + '\\' + 'app.test.exe',
		'E:' + '\\\\' + 'Temp' + '\\\\' + 'u1001' + '\\\\' + 'sub' + '\\\\' + 'bin.exe',
		'/' + 'e' + '/' + 'Temp' + '/' + 'u1001' + '/' + 'sub' + '/' + 'bin.exe',
		'"' + 'C:' + '\\' + 'Temp' + '\\' + 'my user' + '\\' + 'sub dir' + '\\' + 'app.test.exe' + '"',
		"'" + 'E:' + '/' + 'Temp' + '/' + 'u1001' + '/' + 'sub dir' + '/' + 'app.test.exe' + "'",
	];
	const depVariants = [
		'D:' + '/' + 'proj' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules' + '/' + 'ws',
		'E:' + '\\' + 'work' + '\\' + 'repo' + '\\' + '.local' + '\\' + 'roam' + '\\' + 'node_modules',
		'E:' + '\\\\' + 'work' + '\\\\' + 'repo' + '\\\\' + '.local' + '\\\\' + 'roam' + '\\\\' + 'node_modules',
		'/' + 'e' + '/' + 'work' + '/' + 'repo' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules',
		'"' + 'E:' + '\\' + 'My Workbench' + '\\' + 'My Repo' + '\\' + '.local' + '\\' + 'roam' + '\\' + 'node_modules' + '"',
		'`' + '/' + 'e' + '/' + 'My Workbench' + '/' + 'My Repo' + '/' + '.local' + '/' + 'roam' + '/' + 'node_modules' + '`',
	];

	for (const sample of tempVariants) {
		writeFileSync(doc, sample + '\n');
		const working = check('all', 1);
		assert.match(working, /本机临时目录路径/);
		git('add', 'notes.md');
		const staged = check('staged', 1);
		assert.match(staged, /本机临时目录路径/);
	}

	for (const sample of depVariants) {
		writeFileSync(doc, sample + '\n');
		const working = check('all', 1);
		assert.match(working, /本机工程私有依赖绝对路径/);
		git('add', 'notes.md');
		const staged = check('staged', 1);
		assert.match(staged, /本机工程私有依赖绝对路径/);
	}
});
