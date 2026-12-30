// 只在 Windows 的 Pi 测试和检查子进程中加载。保留其他链接的原始行为。
const fs = require("node:fs/promises");
const { realpathSync } = require("node:fs");
const { syncBuiltinESMExports } = require("node:module");
const { tmpdir } = require("node:os");
const { basename, dirname, join, relative, sep } = require("node:path");

const plugin = realpathSync(process.cwd());
const temp = realpathSync(tmpdir());
const stage = dirname(plugin);
if (
	process.platform !== "win32" ||
	basename(dirname(stage)) !== "node_modules" ||
	!/^\.bunny-check-\w+$/.test(basename(stage)) ||
	temp !== join(stage, "tmp") ||
	plugin !== join(stage, "roamblocks-bunny")
) {
	throw new Error("Bunny 临时目录校验失败");
}
const model = realpathSync(
	join(dirname(stage), "@earendil-works", "pi-roam", "src", "api", "v1", "testing", "faux-model-provider"),
);
const symlink = fs.symlink;
fs.symlink = async (target, link, type) => {
	if (type !== "dir") return symlink(target, link, type);
	const parent = await fs.realpath(dirname(link));
	const location = relative(temp, join(parent, basename(link)))
		.split(sep)
		.join("/");
	const destination = await fs.realpath(target);
	const copy = destination === plugin && /^pi-roam-tested-\w+\/roamblocks-bunny$/.test(location);
	const lead =
		process.env.PI_ROAM_BROWSER_TESTS === "1" &&
		destination === join(stage, "roamblocks-lead") &&
		/^pi-roam-tested-\w+\/roamblocks-lead$/.test(location);
	const shipped = destination === model && /^pi-roam-test-\w+\/shipped\/faux-model-provider$/.test(location);
	const check = destination === plugin && /^pi-roam-repository-\w+\/repository$/.test(location);
	if (!copy && !lead && !shipped && !check) throw new Error("Pi 测试目录链接超出允许范围");
	return symlink(destination, link, "junction");
};
syncBuiltinESMExports();
