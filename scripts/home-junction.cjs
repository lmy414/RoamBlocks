// As in bunny-junction.cjs, replace only the build check's temporary directory link.
const fs = require("node:fs/promises");
const { syncBuiltinESMExports } = require("node:module");
const { basename, dirname } = require("node:path");
const { tmpdir } = require("node:os");
const link = fs.symlink;
fs.symlink = async (target, path, type) => {
	if (
		process.platform === "win32" &&
		type === "dir" &&
		basename(path) === "repository" &&
		/^pi-roam-repository-\w+$/.test(basename(dirname(path))) &&
		(await fs.realpath(dirname(dirname(path)))) ===
			(await fs.realpath(tmpdir())) &&
		(await fs.realpath(target)) === (await fs.realpath(process.cwd()))
	)
		return link(target, path, "junction");
	return link(target, path, type);
};
syncBuiltinESMExports();
