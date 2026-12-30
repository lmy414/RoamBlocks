#!/usr/bin/env node
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { lstatSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const target = 'vendor/tone-ui';
const source = {
	repository: 'https://github.com/realchendahuang/tonenote',
	commit: '95cdb924accd12f6c476fc4a340bee9fd6238240',
	package: '@tone-ui/css',
	version: '1.3.0',
	license: 'MIT',
};

// Pin the canonical manifest independently of the copy in vendor/.
const manifestHash = '678dae34ae34d0e6b1a748a23754a1828cf09c28dd40028feaeb5eaba6ba0170';
const paths = [
	'LICENSE',
	'packages/css/package.json',
	'packages/css/src/components/alert.css',
	'packages/css/src/components/auto-floor.css',
	'packages/css/src/components/badge.css',
	'packages/css/src/components/button.css',
	'packages/css/src/components/card.css',
	'packages/css/src/components/color-picker.css',
	'packages/css/src/components/feedback.css',
	'packages/css/src/components/input.css',
	'packages/css/src/components/interactive.css',
	'packages/css/src/components/overlays.css',
	'packages/css/src/components/typography.css',
	'packages/css/src/index.css',
	'registry/systems/brands/tone/styles/00-layers.css',
	'registry/systems/brands/tone/styles/01-tokens.generated.css',
	'registry/systems/brands/tone/styles/02-base-typography.css',
	'registry/systems/brands/tone/styles/02b-prose.css',
	'registry/systems/brands/tone/styles/02c-layout-utilities.css',
	'registry/systems/brands/tone/styles/03-surfaces-glass.css',
	'registry/systems/brands/tone/styles/04-controls-tactile.css',
	'registry/systems/brands/tone/styles/05-motion-transitions.css',
	'registry/systems/brands/tone/styles/06-prose-code.css',
	'registry/systems/brands/tone/styles/07-a11y-print.css',
];

function hash(bytes) {
	return createHash('sha256').update(bytes).digest('hex');
}

function check(condition, message) {
	if (!condition) throw new Error(message);
}

function directory(relative) {
	let current = root;
	for (const part of relative.split('/')) {
		current = join(current, part);
		const stat = lstatSync(current, { throwIfNoEntry: false });
		if (!stat) return false;
		check(stat.isDirectory(), `Expected a real directory: ${relative}`);
	}
	return true;
}

function read(relative) {
	check(directory(dirname(relative)), `Missing directory: ${dirname(relative)}`);
	const file = join(root, relative);
	const stat = lstatSync(file, { throwIfNoEntry: false });
	check(stat?.isFile() && stat.nlink === 1, `Expected a regular file: ${relative}`);
	return readFileSync(file);
}

function verify() {
	const manifest = read(`${target}/manifest.json`);
	check(hash(manifest) === manifestHash, 'Manifest differs from the pinned source');
	const { files } = JSON.parse(manifest);
	const allowed = new Set([...paths, 'manifest.json', 'README.md']);
	const directories = new Set(['.']);
	for (const path of paths) {
		check(hash(read(`${target}/${path}`)) === files[path], `SHA-256 mismatch: ${path}`);
		for (let dir = dirname(path); dir !== '.'; dir = dirname(dir)) {
			directories.add(dir);
			allowed.add(dir);
		}
	}
	// Only enumerate directories already checked by read(). Never follow unknown links.
	for (const dir of directories) {
		for (const name of readdirSync(join(root, target, dir))) {
			const path = dir === '.' ? name : `${dir}/${name}`;
			check(allowed.has(path), `Unexpected entry: ${path}`);
		}
	}
}

function fromGit(relative) {
	const gitDir = directory(`${relative}/.git`) ? `${relative}/.git` : relative;
	check(directory(`${gitDir}/objects`), 'Expected a local Git object database');
	const git = (...args) =>
		execFileSync('git', ['--no-lazy-fetch', '--no-replace-objects', '--git-dir', gitDir, ...args], {
			cwd: root,
			env: { ...process.env, GIT_ALLOW_PROTOCOL: '' },
			stdio: ['ignore', 'pipe', 'pipe'],
		});
	check(git('cat-file', '-t', source.commit).toString().trim() === 'commit', 'Expected pinned commit');
	const entries = git('ls-tree', '-r', source.commit, '--', ...paths).toString().trimEnd().split('\n');
	check(entries.length === paths.length, 'Incomplete upstream tree');
	return paths.map((path, index) => {
		const [header, name] = entries[index].split('\t');
		check(name === path && header.startsWith('100644 blob '), `Unexpected Git entry: ${path}`);
		return git('cat-file', 'blob', `${source.commit}:${path}`);
	});
}

function update(mode, relative) {
	const parts = relative.split('/');
	check(
		parts.every((part) => /^[a-zA-Z0-9_./-]+$/.test(part) && !part.endsWith('.')),
		'Use a repository-relative local path without traversal',
	);
	check(directory(relative), 'Missing local source directory');
	const exists = directory(target);
	if (exists) verify();

	const bytes = mode === '--git'
		? fromGit(relative)
		: paths.map((path) => read(`${relative}/${path}`));
	const files = Object.fromEntries(paths.map((path, index) => [path, hash(bytes[index])]));
	const manifest = JSON.stringify({ ...source, files }, null, 2) + '\n';
	check(hash(manifest) === manifestHash, 'Local source differs from the pinned snapshot');
	if (exists) return;

	// Validate the entire source before creating anything. Never replace an existing file.
	mkdirSync(join(root, 'vendor'), { recursive: true });
	mkdirSync(join(root, target));
	for (const [index, path] of paths.entries()) {
		const file = join(root, target, path);
		mkdirSync(dirname(file), { recursive: true });
		writeFileSync(file, bytes[index], { flag: 'wx' });
	}
	writeFileSync(join(root, target, 'manifest.json'), manifest, { flag: 'wx' });
	verify();
}

try {
	const args = process.argv.slice(2);
	if (args.length === 1 && args[0] === 'verify') {
		verify();
	} else if (args.length === 3 && args[0] === 'update' && ['--git', '--checkout'].includes(args[1])) {
		update(args[1], args[2]);
	} else {
		throw new Error('Usage: verify | update (--git | --checkout) <local-directory>');
	}
	console.log(`${source.package} ${source.version} · ${source.commit} · ${paths.length} files verified`);
} catch (error) {
	console.error(error.message);
	process.exitCode = 1;
}
