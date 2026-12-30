// Pi 官方测试只在临时树中建链接。Windows 目录链接使用联接，避免要求管理员权限。
const fs = require("node:fs/promises");
const { realpathSync } = require("node:fs");
const { syncBuiltinESMExports } = require("node:module");
const { tmpdir } = require("node:os");
const { basename, dirname, join, relative, sep } = require("node:path");
const children = require("node:child_process");

const repository = realpathSync(process.cwd());
const stage = dirname(repository);
const temp = realpathSync(tmpdir());
if (
	!/^\.tone-check-\w+$/.test(basename(stage)) ||
	repository !== join(stage, "roamblocks-ui") ||
	temp !== join(stage, "tmp")
) {
	throw new Error("Tone UI 临时目录校验失败");
}

if (process.platform === "win32") {
	const model = realpathSync(
		join(stage, "node_modules", "@earendil-works", "pi-roam", "src", "api", "v1", "testing", "faux-model-provider"),
	);
	const symlink = fs.symlink;
	fs.symlink = async (target, link, type) => {
		if (type !== "dir") return symlink(target, link, type);
		const parent = await fs.realpath(dirname(link));
		const location = relative(temp, join(parent, basename(link)))
			.split(sep)
			.join("/");
		const destination = await fs.realpath(target);
		const tested = destination === repository && /^pi-roam-tested-\w+\/roamblocks-ui$/.test(location);
		const check = destination === repository && /^pi-roam-repository-\w+\/repository$/.test(location);
		const shipped = destination === model && /^pi-roam-test-\w+\/shipped\/faux-model-provider$/.test(location);
		if (!tested && !check && !shipped) throw new Error(`Pi 测试目录链接超出允许范围 ${location}`);
		return symlink(destination, link, "junction");
	};
}

if (process.env.PI_ROAM_BROWSER_TESTS === "1") {
	// Pi 测试服务器从本机用户名生成 owner。仅在本次浏览器测试进程中使用虚构身份。
	const os = require("node:os");
	const userInfo = os.userInfo;
	os.userInfo = (options) => ({ ...userInfo(options), username: "Tone Tester" });
	os.hostname = () => "tone-test";
	// 仅限制官方 Browser.start 创建的临时 Chrome，关闭后台联网和外部域名解析。
	const spawn = children.spawn;
	children.spawn = (file, args, options) => {
		if (file === process.env.CHROMIUM_BIN && args.includes("--headless=new")) {
			args = [
				"--disable-background-networking",
				"--disable-component-update",
				"--no-proxy-server",
				"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE 127.0.0.1",
				...args,
			];
		}
		return spawn(file, args, options);
	};
}
syncBuiltinESMExports();
