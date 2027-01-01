import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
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

const upstream = '0b8f0a3a6cffa6bd27ed73663a74889b1fc7099c';
const reviewPath = 'scripts/orca-reviewed.json';
const reviewedFile = 'vendor/orca/src/logs/demo.ts';
const directoryFinding = [0, '禁入路径：日志'];
const userPathFinding = [1, '本机用户目录路径'];
const samplePath = '/' + 'home' + '/' + 'orca-fixture';
// Two matches on one line: the fingerprint must preserve multiplicity.
const sample = `${samplePath} ${samplePath}\nfixture A\n`;
const sha256 = (bytes) => createHash('sha256').update(bytes).digest('hex');
const record = (file, findings, bytes = sample, mode = '100644') => ({ path: file, mode, sha256: sha256(bytes), findings });
const reviewedRecord = record(reviewedFile, [directoryFinding, userPathFinding, userPathFinding]);

function reviewFixture(t) {
	const cwd = mkdtempSync(join(tmpdir(), 'mio-guard-review-'));
	t.after(() => rmSync(cwd, { recursive: true, force: true }));
	const env = { ...process.env };
	for (const key of ['GIT_DIR', 'GIT_WORK_TREE', 'GIT_INDEX_FILE', 'GIT_COMMON_DIR', 'GIT_OBJECT_DIRECTORY', 'GIT_ALTERNATE_OBJECT_DIRECTORIES']) delete env[key];
	const options = { cwd, env, windowsHide: true, encoding: 'utf8' };
	const git = (...args) => execFileSync('git', args, options).trim();
	const write = (file, bytes) => {
		const full = join(cwd, file);
		mkdirSync(dirname(full), { recursive: true });
		writeFileSync(full, bytes);
	};
	const remove = (file) => rmSync(join(cwd, file));
	const check = (mode, status) => {
		const result = spawnSync(process.execPath, ['scripts/guard.mjs', mode], options);
		const output = result.stdout + result.stderr;
		assert.equal(result.status, status, output);
		return output;
	};
	git('init', '--quiet');
	git('config', 'core.autocrlf', 'true');
	write('.gitattributes', '* text=auto eol=lf\n');
	git('add', '.gitattributes');
	const script = readFileSync(new URL('./guard.mjs', import.meta.url), 'utf8');
	const pin = (bytes) => {
		// Set a trust anchor only in the disposable script. Production has no overrides.
		const expr = /^const ORCA_MANIFEST_SHA256 = (?:null|'[a-f0-9]{64}');$/m;
		assert.match(script, expr);
		write('scripts/guard.mjs', script.replace(expr, `const ORCA_MANIFEST_SHA256 = '${sha256(bytes)}';`));
	};
	const manifest = (files, version = upstream) => JSON.stringify({ upstream: version, files }) + '\n';
	const install = (files, version) => {
		const bytes = manifest(files, version);
		write(reviewPath, bytes);
		pin(bytes);
		git('add', '--', reviewPath);
		return bytes;
	};
	const chmod = (file, mode) => chmodSync(join(cwd, file), mode);
	return { git, write, remove, check, install, pin, chmod };
}

const assertReview = (output, count) => assert.match(output, new RegExp(`上游来源豁免 ${count} 个命中`));
const assertBlocked = (output, count) => assert.match(output, new RegExp(`发现 ${count} 个问题`));
const assertNoReview = (output) => assert.doesNotMatch(output, /上游来源豁免/);

test('review requires exact raw bytes, path and full findings from the scanned source', (t) => {
	const f = reviewFixture(t);
	f.install([reviewedRecord]);
	f.write(reviewedFile, sample);
	f.git('add', reviewedFile);
	for (const mode of ['staged', 'all']) {
		const output = f.check(mode, 0);
		assertReview(output, 3);
		assert.match(output, /禁入路径：日志 1、本机用户目录路径 2/);
		assert.ok(!output.includes(reviewedFile));
	}

	// One unrelated byte changes; positions, rules and counts remain identical.
	f.write(reviewedFile, sample.replace('fixture A', 'fixture B'));
	assertReview(f.check('staged', 0), 3);
	assertBlocked(f.check('all', 1), 3);
	f.git('add', reviewedFile);
	f.write(reviewedFile, sample);
	assertBlocked(f.check('staged', 1), 3);
	assertReview(f.check('all', 0), 3);

	// A different file at the same path has the same rule but a different line.
	// CRLF is also a different working file even if Git normalizes it on add.
	for (const replacement of ['\n' + sample, sample.replaceAll('\n', '\r\n')]) {
		f.write(reviewedFile, replacement);
		assertBlocked(f.check('all', 1), 3);
	}
	f.write(reviewedFile, sample);
	f.git('add', reviewedFile);
	const copy = 'vendor/orca/src/logs/copy.ts';
	const elsewhere = 'project-copy.ts';
	for (const file of [copy, elsewhere]) {
		f.write(file, sample);
		f.git('add', file);
	}
	for (const mode of ['staged', 'all']) {
		const output = f.check(mode, 1);
		assertReview(output, 3);
		assertBlocked(output, 5);
		assert.ok(output.includes(`${copy}:1  本机用户目录路径`));
		assert.ok(output.includes(`${elsewhere}:1  本机用户目录路径`));
		assert.ok(!output.includes(reviewedFile));
	}
});

test('index and worktree do not fall back to each other when the manifest is swapped or absent', (t) => {
	const f = reviewFixture(t);
	const good = f.install([reviewedRecord]);
	f.write(reviewedFile, sample);
	f.git('add', reviewedFile);
	f.remove(reviewPath);
	assertReview(f.check('staged', 0), 3);
	assertNoReview(f.check('all', 1));
	// Semantically identical JSON, wrong raw digest.
	f.write(reviewPath, good + '\n');
	assertReview(f.check('staged', 0), 3);
	assertBlocked(f.check('all', 1), 3);
	f.git('add', reviewPath);
	f.write(reviewPath, good);
	assertBlocked(f.check('staged', 1), 3);
	assertReview(f.check('all', 0), 3);
	f.git('rm', '--cached', '-f', reviewPath);
	for (const mode of ['staged', 'all']) assertBlocked(f.check(mode, 1), 3);

	// Even if the trust anchor matches a manifest stored as a symlink blob,
	// neither all nor staged can use it as a review record.
	f.write('manifest-blob', good);
	const blob = f.git('hash-object', '-w', 'manifest-blob');
	f.git('update-index', '--add', '--cacheinfo', `120000,${blob},${reviewPath}`);
	for (const mode of ['staged', 'all']) assertBlocked(f.check(mode, 1), 3);
});

test('a pinned but invalid or incomplete manifest cannot authorize an exemption', (t) => {
	const f = reviewFixture(t);
	f.write(reviewedFile, sample);
	f.git('add', reviewedFile);
	for (const [entries, version] of [
		[[reviewedRecord], 'other-version'],
		[[reviewedRecord, reviewedRecord], upstream],
		[[record(reviewedFile, [directoryFinding, userPathFinding])], upstream],
		[[record(reviewedFile, [directoryFinding, userPathFinding, [2, userPathFinding[1]]])], upstream],
		[[record(reviewedFile, [directoryFinding, userPathFinding, [1, '口令或令牌赋值']])], upstream],
		[[record(reviewedFile, [], sample)], upstream],
		[[record('vendor/orca/../' + reviewedFile, reviewedRecord.findings)], upstream],
	]) {
		f.install(entries, version);
		for (const mode of ['staged', 'all']) {
			const output = f.check(mode, 1);
			assertBlocked(output, 3);
			assertNoReview(output);
		}
	}
	const malformed = 'not JSON\n';
	f.pin(malformed);
	f.write(reviewPath, malformed);
	f.git('add', reviewPath);
	for (const mode of ['staged', 'all']) assertBlocked(f.check(mode, 1), 3);
});

test('path reviews are limited to specific TypeScript source directories and never waive other path rules', (t) => {
	const f = reviewFixture(t);
	const credentialDirectory = [0, '禁入路径：密钥目录'];
	const positives = ['vendor/orca/src/secrets/demo.tsx', 'vendor/orca/src/credentials-demo/demo.ts'];
	const text = 'synthetic source without credentials\n';
	const entries = positives.map(file => record(file, [credentialDirectory], text));
	for (const file of positives) {
		f.write(file, text);
		f.git('add', file);
	}
	f.install(entries);
	for (const mode of ['staged', 'all']) assertReview(f.check(mode, 0), 2);

	for (const [file, rule] of [
		['vendor/orca/log/demo.ts', directoryFinding],
		['vendor/orca/logs/demo.js', directoryFinding],
		['vendor/orca/secret/demo.ts', credentialDirectory],
		['vendor/orca/secrets/demo.pem', [0, '禁入路径：密钥或证书文件']],
		['vendor/orca/.local/demo.ts', [0, '禁入路径：运行时与依赖（.local/、node_modules/）']],
		['src/credentials-demo/copy.ts', credentialDirectory],
	]) {
		f.write(file, text);
		f.git('add', '-f', '--', file);
		f.install([...entries, record(file, [rule], text)]);
		for (const mode of ['staged', 'all']) {
			const output = f.check(mode, 1);
			assertNoReview(output);
			assert.ok(output.includes(`${file}  ${rule[1]}`));
		}
		f.git('rm', '-f', '--', file);
	}
	// The correct digest and findings still do not permit a symlink index entry.
	f.write(reviewedFile, sample);
	const blob = f.git('hash-object', '-w', reviewedFile);
	f.git('update-index', '--add', '--cacheinfo', `120000,${blob},${reviewedFile}`);
	f.install([reviewedRecord, ...entries]);
	for (const mode of ['staged', 'all']) {
		const output = f.check(mode, 1);
		assertBlocked(output, 3);
		assertReview(output, 2);
	}
});


test('regular files must retain the pinned Git mode, including an upstream executable', (t) => {
	const f = reviewFixture(t);
	f.write(reviewedFile, sample);
	f.git('add', '--chmod=+x', reviewedFile);
	if (process.platform !== 'win32') f.chmod(reviewedFile, 0o755);
	f.install([record(reviewedFile, reviewedRecord.findings, sample, '100755')]);
	for (const mode of ['staged', 'all']) assertReview(f.check(mode, 0), 3);

	if (process.platform !== 'win32') {
		f.chmod(reviewedFile, 0o644);
		assertReview(f.check('staged', 0), 3);
		assertBlocked(f.check('all', 1), 3);
	}
	f.git('add', '--chmod=-x', reviewedFile);
	for (const mode of ['staged', 'all']) assertBlocked(f.check(mode, 1), 3);
});
