import { spawn, spawnSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import {
	existsSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	readdirSync,
	renameSync,
	rmSync,
	rmdirSync,
	writeFileSync,
} from "node:fs";
import path from "node:path";
import process from "node:process";
import { setTimeout as delay } from "node:timers/promises";
import { connectOwnedPi } from "../services/mio/runtime/pi.mjs";
import { canonicalPath, credentialCommandPrefix, localPath, piModelsFile } from "./mio-pi-models.mjs";

const piPackagePath = path.join("roam", "node_modules", "@earendil-works", "pi-roam");
const ownerPath = "/_pi-roam/sign-in/owner/";
const managedConfig = JSON.stringify({
	plugins: {
		sources: [],
		updateChecks: false,
		off: [
			"pi.radius",
			"pi.ssh",
			"pi.public-address",
			"pi.mcp",
			"pi.ports",
			"pi.terminals",
			"pi.backup",
			"pi.onboarding",
			"pi.tools",
			"pi.model-tools",
			"pi.agent-to-agent",
			"pi.subagents",
		],
	},
});

export function findPiPaths(rootDir, env) {
	// Bundles may live beside or below a checkout. Do not read ~/.config, the registry, or launch another Pi to discover paths.
	let local;
	for (let cursor = rootDir; cursor !== path.dirname(cursor); cursor = path.dirname(cursor)) {
		const candidate = path.join(cursor, ".local");
		if (
			existsSync(path.join(candidate, piPackagePath, "package.json")) ||
			existsSync(path.join(candidate, "pi-roam", "models.json"))
		) {
			local = candidate;
			break;
		}
	}
	return {
		piRoot: env.MIO_PI_ROOT ?? (local && path.join(local, piPackagePath)),
		source: env.MIO_PI_MODELS ?? (local && path.join(local, "pi-roam", "models.json")),
	};
}

export function protectPiSources(paths, env) {
	const found = findPiPaths(paths.rootDir, env);
	const targets = [path.join(paths.rootDir, ".local", "pi-roam")];
	if (found.source) {
		try {
			targets.push(path.dirname(localPath(found.source)));
		} catch {}
	}
	if (found.piRoot) {
		try {
			targets.push(localPath(found.piRoot));
		} catch {}
	}
	for (const target of targets) {
		separate(paths.dataDir, target);
		separate(paths.clientDir, target);
	}
	return targets;
}

function statOrMissing(target) {
	try {
		return lstatSync(target);
	} catch (error) {
		if (error.code !== "ENOENT") throw error;
	}
}

function separate(a, b) {
	const below = (parent, child) => {
		const part = path.relative(parent, child);
		return !part || (part !== ".." && !part.startsWith(".." + path.sep) && !path.isAbsolute(part));
	};
	if (below(a, b) || below(b, a)) throw Error("托管 Pi 目录不能与来源重叠");
}

function replaceOwned(target, text) {
	const current = statOrMissing(target);
	if (current && (!current.isFile() || current.isSymbolicLink() || current.nlink !== 1))
		throw Error("拒绝替换非托管配置文件");
	if (current && readFileSync(target, "utf8") === text) return;
	const temp = `${target}.${randomBytes(8).toString("hex")}.tmp`;
	try {
		writeFileSync(temp, text, { flag: "wx", mode: 0o600 });
		renameSync(temp, target);
	} finally {
		rmSync(temp, { force: true });
	}
}

const bridgeFiles = [
	"contract.ts",
	"files.ts",
	"launch.ts",
	"package.json",
	"plugin.json",
	"plugin.ts",
	"server.ts",
	"tsconfig.json",
	"worker.ts",
];
const manifestFile = ".mio-owned.json";
function bridgeSnapshot(dir) {
	canonicalPath(dir, "dir");
	const files = Object.fromEntries(
		bridgeFiles.map((name) => [name, readFileSync(canonicalPath(path.join(dir, name), "file"))]),
	);
	const manifest = JSON.stringify(
		Object.fromEntries(bridgeFiles.map((name) => [name, createHash("sha256").update(files[name]).digest("hex")])),
	);
	return { files, manifest };
}
function trustedCopy(copy) {
	const { manifest } = bridgeSnapshot(copy);
	const expected = [...bridgeFiles, manifestFile].sort();
	if (
		JSON.stringify(readdirSync(copy).sort()) !== JSON.stringify(expected) ||
		readFileSync(canonicalPath(path.join(copy, manifestFile), "file"), "utf8") !== manifest
	)
		throw Error("托管 Pi 桥接副本校验失败");
	return manifest;
}
function syncBridge(dataDir, plugins, bridge) {
	const copy = path.join(plugins, "roamblocks-bridge");
	const backup = path.join(dataDir, ".mio-bridge-rollback");
	if (statOrMissing(backup)) {
		trustedCopy(backup);
		if (!statOrMissing(copy)) renameSync(backup, copy);
		else {
			trustedCopy(copy);
			rmSync(backup, { recursive: true });
		}
	}
	const { files, manifest } = bridgeSnapshot(bridge);
	const previous = statOrMissing(copy) && trustedCopy(copy);
	if (previous === manifest) return;
	const stage = mkdtempSync(path.join(dataDir, ".mio-bridge-stage-"));
	try {
		for (const name of bridgeFiles) writeFileSync(path.join(stage, name), files[name], { flag: "wx" });
		writeFileSync(path.join(stage, manifestFile), manifest, { flag: "wx" });
		if (previous) renameSync(copy, backup);
		try {
			renameSync(stage, copy);
		} catch (error) {
			if (previous) renameSync(backup, copy);
			throw error;
		}
		if (previous) rmSync(backup, { recursive: true });
	} finally {
		rmSync(stage, { recursive: true, force: true });
	}
}

// Default data inherits the current Windows profile. Tighten only our newly created Pi subdirectory.
// A reused or explicitly supplied parent is never changed. The restricted child is verified on each start.
function checkPiAcl(dir, created) {
	if (process.platform !== "win32") return;
	const system = canonicalPath(path.join(process.env.SystemRoot, "System32"), "dir");
	const shell = canonicalPath(path.join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "system-file");
	const program = `
$ErrorActionPreference = 'Stop'
$p = $env:MIO_ACL_DIR
$id = [Security.Principal.WindowsIdentity]::GetCurrent().User
$admins = [Security.Principal.SecurityIdentifier]::new('S-1-5-32-544')
$system = [Security.Principal.SecurityIdentifier]::new('S-1-5-18')
if ($env:MIO_ACL_NEW -eq '1') {
  $a = [Security.AccessControl.DirectorySecurity]::new()
  $a.SetAccessRuleProtection($true, $false)
  $a.SetOwner($id)
  foreach ($sid in @($id,$admins,$system)) {
    $a.AddAccessRule([Security.AccessControl.FileSystemAccessRule]::new($sid,'FullControl','ContainerInherit,ObjectInherit','None','Allow'))
  }
  Set-Acl -LiteralPath $p -AclObject $a
}
$a = Get-Acl -LiteralPath $p
$allowed = @($id.Value,$admins.Value,$system.Value)
if ($a.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $id.Value -or -not $a.AreAccessRulesProtected) { exit 2 }
$rules = @($a.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier]))
foreach ($r in $rules) { if ($r.AccessControlType -eq 'Allow' -and $r.IdentityReference.Value -notin $allowed) { exit 2 } }
if (-not @($rules | Where-Object { $_.IdentityReference.Value -eq $id.Value -and $_.AccessControlType -eq 'Allow' -and $_.FileSystemRights -eq 'FullControl' -and $_.InheritanceFlags -eq 'ContainerInherit, ObjectInherit' }).Count) { exit 2 }
`;
	const checked = spawnSync(
		shell,
		["-NoProfile", "-NonInteractive", "-EncodedCommand", Buffer.from(program, "utf16le").toString("base64")],
		{
			windowsHide: true,
			stdio: "ignore",
			timeout: 6000,
			env: {
				SystemRoot: process.env.SystemRoot,
				MIO_ACL_DIR: dir,
				MIO_ACL_NEW: created ? "1" : "0",
			},
		},
	);
	if (checked.status !== 0) throw Error("无法核对 Mio 专用 Pi 目录的私有 ACL");
}

function privateDir(dir) {
	const fresh = !statOrMissing(dir);
	if (fresh) mkdirSync(dir, { mode: 0o700 });
	else canonicalPath(dir, "dir");
	try {
		checkPiAcl(dir, fresh);
	} catch (error) {
		if (fresh) rmdirSync(dir);
		throw error;
	}
}

function initializeDirs(paths, piRoot, source) {
	const base = canonicalPath(paths.dataDir, "dir");
	const bridge = canonicalPath(path.join(paths.rootDir, "plugins", "roamblocks-bridge"), "dir");
	for (const outside of [path.dirname(source), piRoot, bridge]) separate(base, outside);
	const dataDir = path.join(base, "pi");
	const dir = path.join(base, "pi-bindings");
	privateDir(dataDir);
	privateDir(dir);
	const plugins = path.join(dataDir, "plugins");
	if (!statOrMissing(plugins)) mkdirSync(plugins, { mode: 0o700 });
	canonicalPath(plugins, "dir");
	if (readdirSync(plugins).some((name) => name !== "roamblocks-bridge")) throw Error("托管 Pi 插件目录包含其他插件");
	syncBridge(dataDir, plugins, bridge);
	const prior = path.join(dataDir, "pi.json");
	if (
		statOrMissing(prior) &&
		(!lstatSync(prior).isFile() ||
			lstatSync(prior).isSymbolicLink() ||
			lstatSync(prior).nlink !== 1 ||
			readFileSync(prior, "utf8") !== managedConfig)
	)
		throw Error("托管 Pi 配置已被替换");
	if (!statOrMissing(prior)) writeFileSync(prior, managedConfig, { flag: "wx", mode: 0o600 });
	return { dataDir, dir, bridge };
}

function runEnv(env, additions) {
	// No user's shell, provider, proxy, launcher, or application credentials are forwarded to Pi.
	const keep = new Set([
		"SYSTEMROOT",
		"WINDIR",
		"SYSTEMDRIVE",
		"COMSPEC",
		"PATH",
		"PATHEXT",
		"TEMP",
		"TMP",
		"TMPDIR",
		"USERPROFILE",
		"HOMEDRIVE",
		"HOMEPATH",
		"APPDATA",
		"LOCALAPPDATA",
		"HOME",
		"LANG",
		"LC_ALL",
		"XDG_RUNTIME_DIR",
	]);
	return {
		...Object.fromEntries(Object.entries(env).filter(([key]) => keep.has(key.toUpperCase()))),
		...additions,
	};
}

function launchPi(cli, dataDir, env, argv) {
	const child = spawn(process.execPath, [cli, "--dir", dataDir, ...argv], {
		cwd: dataDir,
		env,
		stdio: [argv[0] === "server" ? "pipe" : "ignore", "pipe", "ignore"],
		windowsHide: true,
	});
	const gone = new Promise((resolve) => {
		child.once("error", () => resolve(null));
		child.stdin?.on("error", () => {});
		child.once("close", resolve);
	});
	return { child, gone };
}

// Only the just-spawned, foreground CLI's frame is used. No printing and no pathname or fragment passthrough.
function awaitOwnerFrame(pi, dataDir, signal) {
	return new Promise((resolve, reject) => {
		let buffer = "";
		const failed = () => finish(Error("托管 Pi 启动或授权超时"));
		const finish = (error, answer) => {
			signal.removeEventListener("abort", failed);
			pi.child.stdout.off("data", got);
			pi.child.stdout.resume();
			if (error) reject(error);
			else resolve(answer);
		};
		const got = (chunk) => {
			buffer += chunk;
			let newline;
			while ((newline = buffer.indexOf("\n")) !== -1) {
				const row = buffer.slice(0, newline).replace(/\r$/, "");
				buffer = buffer.slice(newline + 1);
				const match =
					/^Pi Roam on (.+), port (\d{1,5})\. Open http:\/\/127\.0\.0\.1:(\d{1,5})\/_pi-roam\/sign-in\/owner\/#([A-Za-z0-9_-]{20,200})$/.exec(
						row,
					);
				if (
					match &&
					!path.relative(dataDir, match[1]) &&
					match[2] === match[3] &&
					Number(match[2]) <= 65535 &&
					Number(match[2]) > 0
				) {
					finish(null, {
						origin: `http://127.0.0.1:${Number(match[2])}`,
						nonce: match[4],
					});
					return;
				}
			}
			if (buffer.length > 8192) buffer = "";
		};
		pi.child.stdout.setEncoding("utf8");
		pi.child.stdout.on("data", got);
		signal.addEventListener("abort", failed, { once: true });
		if (signal.aborted) failed();
		void pi.gone.then(failed);
	});
}

async function redeem(origin, nonce, signal) {
	const response = await fetch(origin + ownerPath, {
		method: "POST",
		headers: { "content-type": "application/json" },
		body: JSON.stringify({ token: nonce }),
		redirect: "error",
		signal,
	});
	if (!response.ok) throw Error("托管 Pi 未签发本机登录");
	const payload = await response.json();
	if (payload?.open !== "/" || !/^[\w-]{5,200}\.[\w-]{20,200}$/.test(payload?.token))
		throw Error("托管 Pi 登录响应无效");
	return payload.token;
}

async function stopPi(pi, cli, dataDir, env, origin) {
	if (pi.child.exitCode !== null || pi.child.signalCode !== null || !pi.child.pid) return;
	if (origin) {
		const stop = launchPi(cli, dataDir, env, ["stop", "--wait", "8"]);
		stop.child.stdout.resume();
		if (!(await Promise.race([stop.gone.then(() => true), delay(11000, false, { ref: false })]))) stop.child.kill();
	}
	if (pi.child.exitCode === null && pi.child.signalCode === null) {
		pi.child.stdin?.end();
		if (!(await Promise.race([pi.gone.then(() => true), delay(1500, false, { ref: false })]))) pi.child.kill();
	}
	await pi.gone;
}

export async function startDesktopPi(paths, env, signal) {
	const found = findPiPaths(paths.rootDir, env);
	const piRoot = canonicalPath(found.piRoot, "dir");
	const source = canonicalPath(found.source, "file");
	if (path.basename(source).toLowerCase() !== "models.json") throw Error("需要 Pi 的 models.json 文件");
	const pkg = JSON.parse(readFileSync(canonicalPath(path.join(piRoot, "package.json"), "file"), "utf8"));
	if (pkg.name !== "@earendil-works/pi-roam" || pkg.version !== "1.11.0") throw Error("托管 Pi 版本不符");
	const cli = canonicalPath(path.join(piRoot, "dist", "pi-roam.js"), "file");
	const { dataDir, dir, bridge } = initializeDirs(paths, piRoot, source);
	const models = path.join(dataDir, "models.json");
	const projection = piModelsFile(source);
	if (!Object.keys(projection.providers).length) throw Error("Pi 模型清单没有受支持的本机模型");
	replaceOwned(models, JSON.stringify(projection));
	const key = randomBytes(32).toString("hex");
	const childEnv = runEnv(env, {
		MIO_BRIDGE_KEY: key,
		MIO_MANAGED_MODELS_SOURCE: localPath(source),
		MIO_MANAGED_CREDENTIAL_PREFIX: credentialCommandPrefix(),
		MIO_MANAGED_LOCAL_MODELS: "1",
		MIO_MANAGED_CLI: cli,
		NODE_OPTIONS: `--import=${new URL("./mio-managed-pi-process.mjs", import.meta.url).href}`,
	});
	const pi = launchPi(cli, dataDir, childEnv, ["server", "--port", "0"]);
	let origin, token, timer, closing;
	const shutdown = () =>
		(closing ??= (async () => {
			clearInterval(timer);
			if (token)
				await fetch(origin + "/_pi-roam/sign-out", {
					method: "POST",
					headers: { authorization: `Bearer ${token}` },
					redirect: "error",
					signal: AbortSignal.timeout(1500),
				}).catch(() => {});
			await stopPi(pi, cli, dataDir, childEnv, origin);
		})());
	try {
		const budget = AbortSignal.any([signal, AbortSignal.timeout(35000)]);
		const ready = await awaitOwnerFrame(pi, dataDir, budget);
		origin = ready.origin;
		token = await redeem(origin, ready.nonce, budget);
		const connection = await connectOwnedPi({
			piRoot,
			origin,
			token,
			key,
			signal: budget,
		});
		const owner = connection.probe.owner;
		await connection.close();
		const activeRoutes = new Map(
			Object.entries(projection.providers).map(([name, p]) => [name, new URL(p.baseUrl).origin]),
		);
		const initialOrigins = new Set(activeRoutes.values());
		const modelOrder = [];
		const rememberOrder = (config) =>
			modelOrder.splice(
				0,
				modelOrder.length,
				...Object.values(config.providers).flatMap((provider) => provider.models.map((model) => model.id)),
			);
		rememberOrder(projection);
		const refresh = () => {
			try {
				const next = piModelsFile(source);
				// An existing provider may not move its credential to another route during a run.
				for (const [name, entry] of Object.entries(next.providers)) {
					if (
						!initialOrigins.has(new URL(entry.baseUrl).origin) ||
						(activeRoutes.has(name) && activeRoutes.get(name) !== new URL(entry.baseUrl).origin)
					)
						delete next.providers[name];
					else activeRoutes.set(name, new URL(entry.baseUrl).origin);
				}
				replaceOwned(models, JSON.stringify(next));
				rememberOrder(next);
			} catch {
				try {
					replaceOwned(models, '{"providers":{}}');
					modelOrder.length = 0;
				} catch {}
			}
		};
		timer = setInterval(refresh, 2500);
		timer.unref();
		return {
			runtime: {
				piRoot,
				dataDir,
				dir,
				origin,
				owner,
				token,
				key,
				managedModels: true,
				modelOrder,
				defaultModelName: env.MIO_PI_DEFAULT_MODEL,
			},
			protectedPaths: [source, piRoot, dataDir, dir, bridge],
			close: shutdown,
		};
	} catch (error) {
		await shutdown();
		throw error;
	}
}
