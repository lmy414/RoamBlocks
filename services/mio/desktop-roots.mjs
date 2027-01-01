import { lstatSync, realpathSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, isAbsolute, join, parse, relative, resolve, sep } from "node:path";
import { check } from "./schema.mjs";
import { validName } from "./workspace/access.mjs";

const windows = process.platform === "win32";
const key = (path) => (windows ? path.toLowerCase() : path);
function overlaps(a, b) {
	const part = relative(key(a), key(b));
	return !isAbsolute(part) && part !== ".." && !part.startsWith(`..${sep}`);
}

function protectedPaths(paths) {
	const home = homedir();
	const env = process.env;
	const known = [
		...paths,
		...[
			"SystemRoot",
			"ProgramFiles",
			"ProgramFiles(x86)",
			"ProgramW6432",
			"ProgramData",
			"APPDATA",
			"LOCALAPPDATA",
		].map((name) => env[name]),
		...[".ssh", ".gnupg", ".aws", ".azure", ".config", ".pi", ".pi-roam"].map((name) => join(home, name)),
	];
	return known.filter(Boolean).map((path) => resolve(path));
}

// Also resolve an absent protected path via its closest existing ancestor. A later
// creation or change of a configured link must not silently expand the grant.
export function physical(path) {
	try {
		return realpathSync.native(path);
	} catch (error) {
		if (error.code !== "ENOENT" || dirname(path) === path) throw error;
		return join(physical(dirname(path)), relative(dirname(path), path));
	}
}

function rootInfo(path) {
	check(typeof path === "string" && path.length <= 2048 && path.isWellFormed(), "目录不可用", "FORBIDDEN");
	const root = parse(path).root;
	check(
		isAbsolute(path) && resolve(path) === path && path !== root && (!windows || /^[a-z]:\\$/i.test(root)),
		"仅允许本地项目目录",
		"FORBIDDEN",
	);
	let cursor = root;
	let stat;
	for (const part of path.slice(root.length).split(sep)) {
		check(validName(part) && !/^node_modules$/i.test(part), "项目目录包含受保护路径", "FORBIDDEN");
		cursor = join(cursor, part);
		stat = lstatSync(cursor, { bigint: true });
		check(
			stat.isDirectory() && !stat.isSymbolicLink() && key(realpathSync.native(cursor)) === key(cursor),
			"项目目录不能包含链接或别名",
			"FORBIDDEN",
		);
	}
	check(stat.ino, "无法核验目录身份", "FORBIDDEN");
	return { path: realpathSync.native(path), identity: `${stat.dev}:${stat.ino}:${stat.birthtimeNs}` };
}

export function desktopRoots(store, pickRoot, protectedItems) {
	const paths = protectedPaths(protectedItems);
	const initial = paths.map(physical);
	store.db.exec(`
		CREATE TABLE IF NOT EXISTS desktop_projects (project TEXT PRIMARY KEY);
		CREATE TABLE IF NOT EXISTS desktop_roots (project TEXT NOT NULL,path TEXT NOT NULL,identity TEXT NOT NULL,
			PRIMARY KEY(project,path));
	`);
	const project = store.db.prepare("SELECT 1 FROM desktop_projects WHERE project=?");
	const mark = store.db.prepare("INSERT INTO desktop_projects VALUES(?)");
	const get = store.db.prepare("SELECT identity FROM desktop_roots WHERE project=? AND path=?");
	const put = store.db.prepare("INSERT OR REPLACE INTO desktop_roots VALUES(?,?,?)");
	const list = store.db.prepare("SELECT path FROM desktop_roots WHERE project=?");
	const remove = store.db.prepare("DELETE FROM desktop_roots WHERE project=? AND path=?");
	let pending;
	let active = false;
	const inspect = (path) => {
		try {
			const info = rootInfo(path);
			for (const other of [...paths, ...initial, ...paths.map(physical)])
				check(
					!overlaps(info.path, other) && !overlaps(other, info.path),
					"项目目录与受保护路径重叠",
					"FORBIDDEN",
				);
			return info;
		} catch {
			return check(false, "项目目录不可用、包含链接或与受保护路径重叠", "FORBIDDEN");
		}
	};
	const valid = (id, path) => {
		const saved = get.get(id, path);
		if (!saved) return undefined;
		const info = inspect(path);
		check(
			info.path === path && saved.identity === info.identity,
			"目录身份已变化，请重新选择",
			"FORBIDDEN",
		);
		return info;
	};
	return {
		owns: (id) => !!project.get(id),
		mark: (id) => mark.run(id),
		async pick(signal) {
			check(pickRoot, "本机目录选择器不可用", "UNAVAILABLE");
			check(!active, "目录选择已打开", "CONFLICT");
			active = true;
			pending = undefined;
			try {
				const chosen = await pickRoot(signal);
				check(!signal.aborted, "目录选择已取消", "CANCELLED");
				if (chosen === null) return { path: null };
				const info = inspect(chosen);
				pending = { ...info, expires: Date.now() + 5 * 60 * 1000 };
				return { path: info.path };
			} finally {
				active = false;
			}
		},
		valid,
		claim(path) {
			check(
				pending?.path === path && Date.now() < pending.expires,
				"请通过本机目录选择器选择目录",
				"FORBIDDEN",
			);
			check(inspect(path).identity === pending.identity, "目录身份已变化，请重新选择", "FORBIDDEN");
			return pending;
		},
		refresh(id, roots, claim, afterCommit) {
			for (const { path } of list.all(id)) if (!roots.includes(path)) remove.run(id, path);
			if (!claim) return;
			put.run(id, claim.path, claim.identity);
			afterCommit(() => {
				if (pending === claim) pending = undefined;
			});
		},
		picked: (path) => pending?.path === path && Date.now() < pending.expires,
	};
}
