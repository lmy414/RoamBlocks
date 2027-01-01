#!/usr/bin/env python3
"""Build or promote a signed local Windows desktop release (not the Pi plugin)."""

import argparse
import base64
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import struct
import subprocess
import sys
import tempfile
import zipfile

REPO = Path(__file__).resolve().parents[1]
ORIGIN = "https://github.com/lmy414/RoamBlocks.git"
TARGET = "windows-amd64"
GO_VERSION = "go1.27.3"
NODE_VERSION = "26.15.1"
COMMIT = re.compile(r"[0-9a-f]{40}")
VERSION = re.compile(r"(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})")
LAUNCH_SCRIPTS = (
    "mio-desktop-launcher.mjs", "mio-desktop-pi.mjs", "mio-pi-models.mjs", "mio-managed-pi-process.mjs",
)
SERVICE = "services/mio"
BRIDGE = "plugins/roamblocks-bridge"
SOURCES = {
    "scripts": LAUNCH_SCRIPTS,
    SERVICE: (
        "API.md", "api-evidence.json", "api-list.mjs", "api.v1.json", "attachments.mjs", "chat.mjs", "cli.mjs", "configured.mjs",
        "connect.mjs", "contract.mjs", "delivery.mjs", "desktop-roots.mjs", "folder-dialog.mjs", "gateway.mjs", "memory.mjs", "models.mjs",
        "operations.mjs", "package-lock.json", "package.json", "plans.mjs", "projects.mjs", "receipt.mjs",
        "release.mjs", "runner.mjs", "schema.mjs", "search.mjs", "server.mjs", "store.mjs", "tasks.mjs",
        "task-paths.mjs", "watch.mjs",
    ),
    f"{SERVICE}/runtime": ("index.mjs", "managed.mjs", "package-lock.json", "package.json", "pi.mjs", "scope.mjs"),
    f"{SERVICE}/workspace": (
        "access.mjs", "browser.mjs", "cdp.mjs", "contract.mjs", "files.mjs", "index.mjs", "network.mjs",
        "package-lock.json", "package.json", "terminal.mjs",
    ),
    "coordinator": ("attribution.ts", "ledger.ts", "routing.ts", "usage.ts"),
    "plugins/roamblocks-home": ("memory.ts", "roles.ts", "task-wire.ts"),
    "plugins/roamblocks-bunny": ("worktree.ts",),
    BRIDGE: ("contract.ts", "files.ts", "launch.ts", "package.json", "plugin.json", "plugin.ts", "server.ts", "tsconfig.json", "worker.ts"),
}
BROWSER = "chrome-headless-shell.exe"
BROWSER_FILES = (
    BROWSER, "ABOUT", "LICENSE.headless_shell", "headless_command_resources.pak", "headless_lib_data.pak",
    "headless_lib_strings.pak", "icudtl.dat", "libEGL.dll", "libGLESv2.dll", "v8_context_snapshot.bin",
    "vk_swiftshader.dll", "vk_swiftshader_icd.json", "vulkan-1.dll", "locales/en-US.pak",
    "resources/accessibility/reading_mode_gdocs_helper/content.js",
    "resources/accessibility/reading_mode_gdocs_helper/gdocs_script.js",
    "resources/accessibility/reading_mode_gdocs_helper_manifest.json",
)


class ReleaseError(Exception):
    pass


def require(ok, message):
    if not ok:
        raise ReleaseError(message)


def run(args, cwd, label, *, env=None, stdout=subprocess.PIPE):
    # Never forward subprocess output (in particular, signing diagnostics or local paths).
    try:
        result = subprocess.run(
            args, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=stdout, stderr=subprocess.PIPE,
            check=True, timeout=600, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        )
    except (OSError, subprocess.SubprocessError) as error:
        raise ReleaseError(f"{label}失败") from error
    return result.stdout or b""


def child_env():
    return {k: v for k, v in os.environ.items() if not k.upper().startswith(("MIO_", "NODE_", "GIT_", "GO"))}


def file_inventory(root):
    return {p.relative_to(root).as_posix(): sha(p) for p in sorted(root.rglob("*")) if p.is_file()}


def git(repo, *args, stdout=subprocess.PIPE):
    env = dict(child_env(), GIT_OPTIONAL_LOCKS="0", GIT_NO_REPLACE_OBJECTS="1", GIT_NO_LAZY_FETCH="1", GIT_TERMINAL_PROMPT="0")
    return run(["git", *args], repo, f"Git {args[0]}", env=env, stdout=stdout)


def live_main(private_dir):
    env = dict(child_env(), GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1", GIT_TERMINAL_PROMPT="0")
    ref = run(
        ["git", "-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "credential.helper=",
         "-c", "http.followRedirects=false", "ls-remote", "--exit-code", ORIGIN, "refs/heads/main"],
        private_dir, "读取本仓库远端 main", env=env,
    ).decode("ascii").strip().split("\t")
    require(len(ref) == 2 and COMMIT.fullmatch(ref[0]) and ref[1] == "refs/heads/main", "远端 main 回执无效")
    return ref[0]


def clean_main(repo, requested, main_tip):
    require(COMMIT.fullmatch(requested), "--commit 必须是 40 位小写提交 SHA")
    root = Path(os.fsdecode(git(repo, "rev-parse", "--show-toplevel").strip())).resolve(strict=True)
    require(root == repo and (repo / ".git").is_file(), "请使用独立的 Git worktree")
    require(git(repo, "rev-parse", "--abbrev-ref", "HEAD").strip() == b"HEAD", "请使用 detached worktree")
    require(not git(repo, "status", "--porcelain=v1", "--untracked-files=all", "--ignored"), "发布工作树不干净")
    for ref in ("HEAD", "refs/remotes/origin/main"):
        require(git(repo, "rev-parse", "--verify", f"{ref}^{{commit}}").strip() == requested.encode("ascii"),
                "指定提交、HEAD 和本地 origin/main 必须相同")
    require(requested == main_tip(), "指定提交与远端 main 不同")


def export_source(repo, commit, temp, paths):
    # Read Git blobs, not checkout files or smudge filters. A moving branch cannot change these objects.
    source = temp / "source"
    source.mkdir()
    rows = git(repo, "ls-tree", "-r", "-z", commit, "--", *paths).split(b"\0")[:-1]
    entries = []
    for row in rows:
        meta, raw_name = row.split(b"\t", 1)
        mode, kind, oid = meta.split()
        name = raw_name.decode("utf-8")
        require(mode in (b"100644", b"100755") and kind == b"blob" and COMMIT.fullmatch(oid.decode("ascii"))
                and all(part not in {"", ".", ".."} for part in name.split("/"))
                and not ({"\\", ":"} & set(name)), "发布源码包含不支持的路径或文件类型")
        entries.append((oid, source / name))
    with tempfile.TemporaryFile(dir=temp) as requests, tempfile.TemporaryFile(dir=temp) as blobs:
        requests.writelines(oid + b"\n" for oid, _ in entries)
        requests.seek(0)
        env = dict(child_env(), GIT_OPTIONAL_LOCKS="0", GIT_NO_REPLACE_OBJECTS="1", GIT_NO_LAZY_FETCH="1", GIT_TERMINAL_PROMPT="0")
        try:
            subprocess.run(["git", "cat-file", "--batch"], cwd=repo, env=env, stdin=requests, stdout=blobs,
                           stderr=subprocess.DEVNULL, check=True, timeout=180,
                           creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        except (OSError, subprocess.SubprocessError) as error:
            raise ReleaseError("读取提交对象失败") from error
        blobs.seek(0)
        for oid, dest in entries:
            ident, kind, size = blobs.readline(256).strip().split()
            require(ident == oid and kind == b"blob" and size.isdigit(), "导出源码对象不符")
            remaining = int(size)
            dest.parent.mkdir(parents=True, exist_ok=True)
            with dest.open("xb") as out:
                while remaining:
                    chunk = blobs.read(min(remaining, 1 << 20))
                    require(chunk, "源码对象读取不完整")
                    out.write(chunk)
                    remaining -= len(chunk)
            require(blobs.read(1) == b"\n", "源码对象边界不符")
        require(not blobs.read(1), "源码对象数目不符")
    return source


def under(child, parent):
    return child == parent or parent in child.parents


def plain(path, *, directory=False):
    """Reject aliases, reparse points and hard-linked files before any copy."""
    path = Path(os.path.abspath(path))
    require(os.name != "nt" or re.fullmatch(r"[A-Za-z]:", path.drive), "只接受本机盘符路径")
    st = path.lstat()
    expected = stat.S_ISDIR if directory else stat.S_ISREG
    require(path.resolve(strict=True) == path and expected(st.st_mode)
            and not (getattr(st, "st_file_attributes", 0) & stat.FILE_ATTRIBUTE_REPARSE_POINT)
            and (directory or st.st_nlink == 1), "输入须为无重定向的普通文件或目录")
    return path


def safe_destination(raw, repo, *, new):
    raw = Path(os.path.abspath(raw))
    path = plain(raw.parent, directory=True) / raw.name if new else plain(raw, directory=True)
    require(not under(path, repo) and not under(repo, path), "输出必须与构建工作树分开")
    if new:
        require(not os.path.lexists(path), "输出目录已存在，拒绝覆盖")
    return path


def copy_file(src, dst, *, durable=False):
    src = plain(src)
    dst.parent.mkdir(parents=True, exist_ok=True)
    with src.open("rb") as r, dst.open("xb") as w:
        shutil.copyfileobj(r, w, 1 << 20)
        if durable:
            w.flush()
            os.fsync(w.fileno())


def load_json(path):
    def unique(pairs):
        result = {}
        for key, value in pairs:
            require(key not in result, "JSON 有重复字段")
            result[key] = value
        return result
    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=unique)


def write_json(path, data):
    with path.open("x", encoding="utf-8", newline="\n") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)
        f.write("\n")


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def copy_sources(source, payload):
    require({p.name for p in (source / BRIDGE).iterdir()} == set(SOURCES[BRIDGE]), "桥接文件集与打包清单不同")
    for folder, names in SOURCES.items():
        for name in names:
            rel = Path(folder) / name
            copy_file(source / rel, payload / rel)


def copy_runtime(source, payload, node, npm, browser):
    copy_file(node, payload / "node/node.exe")
    copy_file(node.parent / "LICENSE", payload / "licenses/Node.txt")
    require(run([payload / "node/node.exe", "--version"], payload, "核对 Node 版本", env=child_env()).strip()
            == f"v{NODE_VERSION}".encode("ascii"), "Node 版本不符")
    for name, subdir, license_id, roots, folders in (
        ("ws", SERVICE, "MIT", ("index.js", "wrapper.mjs", "browser.js"), ("lib",)),
        ("diff", f"{SERVICE}/workspace", "BSD-3-Clause", (), ("libcjs", "libesm")),
    ):
        locked = load_json(source / subdir / "package-lock.json")["packages"][f"node_modules/{name}"]
        package = load_json(plain(npm / name / "package.json"))
        require(package["name"] == name and package["version"] == locked["version"]
                and package["license"] == locked["license"] == license_id, f"{name} 版本或许可与锁文件不符")
        out = payload / subdir / "node_modules" / name
        for file in ("package.json", "LICENSE", *roots):
            copy_file(npm / name / file, out / file)
        for folder in folders:
            allowed = re.compile(r"(?:[\w-]+\.js|package\.json)", re.ASCII)
            copy_assets(npm / name / folder, out / folder, allowed, nested=(name == "diff"))
    require(browser.name == BROWSER, "MIO_BROWSER 必须指向 Chromium Headless Shell")
    for rel in BROWSER_FILES:
        copy_file(browser.parent / rel, payload / "tools/browser" / rel)
    for folder, pattern in (("locales", r"[A-Za-z0-9_-]+\.pak"), ("hyphen-data", r"hyph-[A-Za-z0-9-]+\.hyb")):
        copy_assets(browser.parent / folder, payload / "tools/browser" / folder, re.compile(pattern), skip=("en-US.pak",))
    pe(payload / f"tools/browser/{BROWSER}")
    pe(payload / "node/node.exe")
    return {
        "node": file_inventory(payload / "node"),
        "browser": file_inventory(payload / "tools/browser"),
        "ws": file_inventory(payload / SERVICE / "node_modules/ws"),
        "diff": file_inventory(payload / SERVICE / "workspace/node_modules/diff"),
    }


def copy_assets(src, dst, pattern, *, nested=False, skip=()):
    for item in sorted(plain(src, directory=True).iterdir()):
        if item.name in skip:
            continue
        if nested and item.is_dir() and re.fullmatch(r"[a-z]+", item.name):
            copy_assets(item, dst / item.name, pattern, nested=True)
        elif pattern.fullmatch(item.name):
            copy_file(item, dst / item.name)


def pe(path, *, subsystem=None, resource=False):
    with path.open("rb") as f:
        require(f.read(2) == b"MZ", "程序不是 Windows PE")
        f.seek(0x3c)
        f.seek(struct.unpack("<I", f.read(4))[0])
        magic, machine, count, _, _, _, opt_size, _ = struct.unpack("<4sHHIIIHH", f.read(24))
        opt = f.read(opt_size)
        require(magic == b"PE\0\0" and machine == 0x8664 and opt[:2] == b"\x0b\x02", "程序不是 Windows AMD64 PE")
        if subsystem is not None:
            require(opt[68:70] == struct.pack("<H", subsystem), "程序的 Windows 子系统错误")
        if resource:
            require(any(f.read(40)[:8] == b".rsrc\0\0\0" for _ in range(count)), "桌面程序缺少 Windows 图标资源")


def go_cache(name):
    value = os.environ.get(name)
    require(value and Path(value).is_absolute(), f"{name} 必须是已存在的本机缓存目录绝对路径")
    try:
        return plain(Path(value), directory=True)
    except (OSError, ReleaseError) as error:
        raise ReleaseError(f"{name} 须为已存在且无重定向的本机缓存目录") from error


def go_build_env(scratch):
    # Preserve only explicitly selected caches. GOENV, GOPATH, GOFLAGS and all
    # other inherited Go settings stay out of the release build.
    modules = go_cache("GOMODCACHE")
    if "GOCACHE" in os.environ:
        build_cache = go_cache("GOCACHE")
    else:
        build_cache = scratch / "go-cache"
        build_cache.mkdir(exist_ok=True)
    return dict(child_env(), GOWORK="off", GOTOOLCHAIN="local", GOOS="windows", GOARCH="amd64", CGO_ENABLED="0",
                GOPROXY="off", GOSUMDB="off", GOVCS="*:off", GOMAXPROCS="2", GOFLAGS="-mod=readonly", GOENV="off",
                GOTMPDIR=str(scratch), GOMODCACHE=str(modules), GOCACHE=str(build_cache))


def build_go(source, scratch, payload, public):
    env = go_build_env(scratch)
    require(run(["go", "env", "GOVERSION"], source, "读取 Go 版本", env=env).strip() == GO_VERSION.encode(), "Go 版本不符")
    desktop = "apps/desktop"
    native = f"{SERVICE}/workspace/native"
    run(["go", "-C", desktop, "mod", "verify"], source, "核对 Go 模块缓存", env=env)
    stub, cli = scratch / "mio-setup-gui.exe", scratch / "mio-setup-cli.exe"
    key_flag = f"-X main.releasePublicKey=MIO_RELEASE_ED25519_V1:{public}"
    for folder, pkg, dest, ldflags, gui in (
        (desktop, ".", payload / "mio-desktop.exe", "-H=windowsgui", True),
        (native, ".", payload / "tools/mio-terminal.exe", "", False),
        (desktop, "./cmd/mio-setup", stub, f"-H=windowsgui {key_flag}", True),
        (desktop, "./cmd/mio-setup", cli, key_flag, False),
    ):
        dest.parent.mkdir(parents=True, exist_ok=True)
        run(["go", "-C", folder, "build", "-trimpath", "-buildvcs=false", f"-ldflags={ldflags}", "-o", dest, pkg],
            source, f"构建 {dest.name}", env=env)
        pe(dest, subsystem=2 if gui else 3, resource=(dest.name in {"mio-desktop.exe", stub.name}))
    goroot = Path(os.fsdecode(run(["go", "env", "GOROOT"], source, "读取 Go 安装", env=env).strip()))
    licenses = payload / "licenses"
    for src, dest in (
        (source / "LICENSE", "Mio.txt"), (source / "vendor/mygo/LICENSE", "MyGo.txt"),
        (source / "vendor/mygo/internal/shader/LICENSE", "MyGo-shader.txt"),
        (source / f"{desktop}/assets/LICENSE-ICONS", "Kubai.txt"),
        (source / f"{desktop}/assets/THIRD-PARTY-NOTICES.txt", "Icons-notices.txt"),
        (goroot / "LICENSE", "Go.txt"), (goroot / "PATENTS", "Go-patents.txt"),
    ):
        copy_file(src, licenses / dest)
    listing = run(["go", "-C", desktop, "list", "-deps", "-f",
                   '{{with .Module}}{{if .Version}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{end}}{{end}}',
                   ".", "./cmd/mio-setup"], source, "读取 Go 依赖清单", env=env).decode("utf-8")
    modules = {}
    for row in sorted(set(listing.splitlines()) - {""}):
        module, version, directory = row.split("\t")
        if module == "github.com/egoist/mygo":
            require(Path(directory).resolve() == source / "vendor/mygo", "MyGo 须来自同仓固定源码")
            continue
        directory = plain(directory, directory=True)
        notices = [p for p in sorted(directory.iterdir()) if re.fullmatch(r"(?:LICENSE|NOTICE|COPYING|PATENTS)(?:[.-].+)?", p.name)]
        require(any(p.name.startswith(("LICENSE", "COPYING")) for p in notices), f"Go 依赖缺少许可：{module}")
        for p in notices:
            copy_file(p, licenses / f'{module.replace("/", "_")}@{version}-{p.name}')
        modules[module] = version
    return cli, stub, modules


SMOKE = r"""
import assert from 'node:assert/strict';
import { readFileSync, realpathSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { randomBytes } from 'node:crypto';
import { startConfigured } from './services/mio/configured.mjs';
import { chromium } from './services/mio/workspace/cdp.mjs';
assert.equal(typeof createRequire(new URL('./services/mio/workspace/files.mjs', import.meta.url))('diff').createPatch, 'function');
const token = process.env.MIO_TOKEN = randomBytes(32).toString('hex');
const config = `${process.argv[1]}/smoke.json`;
writeFileSync(config, JSON.stringify({ workspace: true }));
const service = await startConfigured(process.argv[1], config, {
  desktopManaged: true,
  terminalExecutable: realpathSync.native(process.argv[3]),
  browserExecutable: realpathSync.native(process.argv[2]),
});
try {
  const result = await fetch(`http://127.0.0.1:${service.port}/v1/contract`, {
    headers: { Authorization: `Bearer ${token}` }, signal: AbortSignal.timeout(5000), redirect: 'error',
  });
  assert.equal(result.status, 200);
  const expected = JSON.parse(readFileSync('services/mio/api.v1.json', 'utf8'));
  const live = (await result.json()).result;
  assert.equal(live.version, expected.version);
  assert.equal(live.rpc.path, expected.rpc.path);
  assert.ok(live.methods['service.status']);
} finally { await service.close(); }
const browser = chromium(process.argv[2], () => {}, () => {});
try {
  const { product, revision } = await browser.send('Browser.getVersion');
  assert.match(product, /^(?:HeadlessChrome|Chrome)\/[0-9.]+$/);
  assert.match(revision, /^@[0-9a-f]{40}$/);
  console.log(JSON.stringify({ product, revision }));
} finally { await browser.close(); }
"""


def smoke(payload, scratch):
    home = scratch / "smoke"
    home.mkdir()
    env = dict(child_env(), HOME=str(home), USERPROFILE=str(home), LOCALAPPDATA=str(home),
               APPDATA=str(home), TEMP=str(home), TMP=str(home))
    node = payload / "node/node.exe"
    run([node, "scripts/mio-desktop-launcher.mjs", "--help"], payload, "核对包内桌面启动入口", env=env)
    run([node, f"{SERVICE}/contract.mjs", "--check"], payload, "核对包内 API 契约", env=env)
    result = run([node, "--input-type=module", "--eval", SMOKE, home, payload / "tools/browser" / BROWSER,
                  payload / "tools/mio-terminal.exe"],
                 payload, "本机隔离 API 与浏览器冒烟", env=env)
    return json.loads(result)


def archive_payload(payload, archive):
    # Omit directory entries; all names are package-relative with fixed mtime and regular-file mode.
    files = sorted(p for p in payload.rglob("*") if not p.is_dir())
    with zipfile.ZipFile(archive, "x", zipfile.ZIP_DEFLATED, compresslevel=6, allowZip64=False) as z:
        for path in files:
            name = path.relative_to(payload).as_posix()
            require(re.fullmatch(r"[A-Za-z0-9._@-]+(?:/[A-Za-z0-9._@-]+)*", name)
                    and all(part not in {".", ".."} and not part.endswith(".") for part in name.split("/")), "包内路径不适合 Windows 安装")
            entry = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            entry.create_system = 3
            entry.external_attr = (stat.S_IFREG | 0o644) << 16
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.compress_level = 6
            with plain(path).open("rb") as r, z.open(entry, "w") as w:
                shutil.copyfileobj(r, w, 1 << 20)
    with zipfile.ZipFile(archive) as z:
        require(z.namelist() == [p.relative_to(payload).as_posix() for p in files] and z.testzip() is None,
                "全量 ZIP 文件或 CRC 校验失败")


def version_parts(version):
    require(VERSION.fullmatch(version), "版本必须是三段数字")
    return tuple(map(int, version.split(".")))


def check_next(version, previous):
    current = version_parts(version)
    if previous is None:
        require(current == (1, 0, 0), "首版必须是 1.0.0")
    else:
        major, minor, patch = version_parts(previous)
        require(current == (major, minor, patch + 1), "稳定版只递增末位")


def setup(cli, label, *args):
    run([cli, *args], cli.parent, label, env=child_env())


def verify_latest(cli, directory):
    directory = plain(directory, directory=True)
    require({p.name for p in directory.iterdir()} == {"latest.json", "update.zip"}, "更新源只允许固定清单和更新包")
    manifest, archive = plain(directory / "latest.json"), plain(directory / "update.zip")
    require(manifest.stat().st_size <= 1 << 20, "更新清单过大")
    before = sha(manifest)
    data = load_json(manifest)
    setup(cli, "安装器协议验签", "verify", "--manifest", manifest, "--zip", archive)
    require(sha(manifest) == before, "签名清单在校验时变化")
    require(set(data) == {"version", "commit", "sha256", "notes", "target", "size", "signature"}
            and COMMIT.fullmatch(data["commit"]) and data["target"] == TARGET
            and data["size"] == archive.stat().st_size and data["sha256"] == sha(archive), "清单与更新包摘要不符")
    version_parts(data["version"])
    return data


def checked_public(public):
    raw = base64.b64decode(public, validate=True)
    require(len(raw) == 32 and base64.b64encode(raw).decode("ascii") == public, "公钥必须是标准 Base64 Ed25519 公钥")
    return public


@contextmanager
def exclusive(lock):
    try:
        lock.mkdir()
    except FileExistsError as error:
        raise ReleaseError("已有打包或提升锁，拒绝并发写入") from error
    try:
        yield
    finally:
        lock.rmdir()


def publish_new(stage, dest):
    # Windows rename fails if dest exists, including an empty directory.
    require(not os.path.lexists(dest), "目标已存在，拒绝覆盖")
    stage.rename(dest)


def build(args, repo=REPO):
    dest = safe_destination(args.out, repo, new=True)
    public = checked_public(args.public_key)
    version_parts(args.version)
    require(os.name == "nt", "本脚本只在 Windows 上生成正式桌面包")
    node = plain(Path(shutil.which("node.exe") or "node.exe"))
    key = plain(args.key_file)
    notes = plain(args.notes_file)
    require(not under(key, repo) and not under(key, dest.parent) and not under(key, notes.parent),
            "签名私钥须保存在独立目录，不能在工作树、产物或说明目录内")
    require(notes != key and 0 < notes.stat().st_size <= 64 << 10, "版本说明须为非空的 UTF-8 文本")
    npms = plain(args.npm_modules, directory=True)
    browser = plain(args.browser)
    require(not under(key, npms) and not under(key, node.parent) and not under(key, browser.parent), "签名私钥不能位于运行依赖目录")
    with exclusive(dest.with_name(f".{dest.name}.lock")), tempfile.TemporaryDirectory(prefix=".mio-build-", dir=dest.parent) as scratch:
        scratch = Path(scratch)
        main_tip = lambda: live_main(scratch)
        clean_main(repo, args.commit, main_tip)
        source = export_source(repo, args.commit, scratch, [*SOURCES, "apps/desktop", "vendor/mygo", "LICENSE"])
        require((source / "apps/desktop/cmd/mio-setup/main.go").is_file()
                and all((source / "scripts" / name).is_file() for name in LAUNCH_SCRIPTS), "当前主线尚缺稳定版启动器或安装器")
        payload = scratch / "payload"
        stage = scratch / "output"
        latest, installer = stage / "latest", stage / "installer"
        latest.mkdir(parents=True)
        installer.mkdir()
        copy_sources(source, payload)
        inputs = copy_runtime(source, payload, node, npms, browser)
        cli, stub, modules = build_go(source, scratch, payload, public)
        if args.previous:
            require(not under(key, Path(args.previous).resolve()), "签名私钥不能位于上一版更新源")
        previous = verify_latest(cli, args.previous)["version"] if args.previous else None
        check_next(args.version, previous)
        browser_version = smoke(payload, scratch)
        notes_bytes = notes.read_bytes()
        notes_text = notes_bytes.decode("utf-8")
        require("\x00" not in notes_text, "版本说明不能含 NUL")
        notes_staged = scratch / "notes.txt"
        notes_staged.write_bytes(notes_bytes)
        write_json(payload / "release.json", {
            "version": args.version, "commit": args.commit, "target": TARGET, "previous": previous,
            "node": NODE_VERSION, "go": GO_VERSION, "goModules": modules, "browser": browser_version,
        })
        with (payload / "PAYLOAD-SHA256.txt").open("x", encoding="utf-8", newline="\n") as sums:
            for file in sorted(p for p in payload.rglob("*") if p.is_file() and p != payload / "PAYLOAD-SHA256.txt"):
                sums.write(f"{sha(file)}  {file.relative_to(payload).as_posix()}\n")
        archive, manifest = latest / "update.zip", latest / "latest.json"
        archive_payload(payload, archive)
        clean_main(repo, args.commit, main_tip)
        setup(cli, "签名", "sign", "--zip", archive, "--key-file", key, "--version", args.version,
              "--commit", args.commit, "--notes-file", notes_staged, "--out", manifest)
        data = verify_latest(cli, latest)
        require(data["version"] == args.version and data["commit"] == args.commit and data["notes"] == notes_text,
                "清单的版本、提交或说明与构建输入不符")
        exe = installer / f"Mio-Setup-{args.version}-{TARGET}.exe"
        setup(cli, "生成自解压安装器", "build", "--stub", stub, "--manifest", manifest, "--zip", archive, "--out", exe)
        pe(exe, subsystem=2)
        copy_file(cli, stage / "tools/mio-setup-cli.exe")
        write_json(stage / "build.json", {
            "version": args.version, "commit": args.commit, "target": TARGET, "previous": previous,
            "origin": ORIGIN, "publicKey": public, "go": GO_VERSION, "node": NODE_VERSION,
            "goModules": modules, "browser": browser_version, "inputs": inputs, "archiveSha256": data["sha256"],
        })
        with (stage / "SHA256SUMS.txt").open("x", encoding="utf-8", newline="\n") as sums:
            for file in (exe, manifest, archive, stage / "build.json", stage / "tools/mio-setup-cli.exe"):
                sums.write(f"{sha(file)}  {file.relative_to(stage).as_posix()}\n")
        clean_main(repo, args.commit, main_tip)
        publish_new(stage, dest)
    print(f"已构建 {args.version} · {args.commit}")


def promote(args, repo=REPO):
    require(os.name == "nt", "本脚本只在 Windows 上提升稳定源")
    version_parts(args.confirm_version)
    source = plain(args.source, directory=True)
    target = safe_destination(args.channel, repo, new=False)
    require(not under(source, target) and not under(target, source), "候选更新源须与稳定渠道分开")
    verifier = plain(args.verifier)
    require(not under(verifier, target) and not under(verifier, source), "请提供已复核的渠道外签名核验程序")
    current = target / "latest"
    with exclusive(target / ".mio-promote.lock"), tempfile.TemporaryDirectory(prefix=".mio-promote-", dir=target) as scratch:
        cli = Path(scratch) / "mio-setup-cli.exe"
        copy_file(verifier, cli)
        require(re.fullmatch(r"[0-9a-f]{64}", args.verifier_sha256) and sha(cli) == args.verifier_sha256,
                "核验程序摘要与已复核值不符")
        pe(cli, subsystem=3)
        staged = Path(scratch) / "latest"
        staged.mkdir()
        data = verify_latest(cli, source)
        require(data["version"] == args.confirm_version, "确认版本与签名清单不符")
        for name in ("latest.json", "update.zip"):
            copy_file(source / name, staged / name, durable=True)
        require(verify_latest(cli, staged) == data, "候选复制后与签名清单不符")
        previous = verify_latest(cli, current)["version"] if os.path.lexists(current) else None
        check_next(data["version"], previous)
        history = target / "history"
        if previous is None:
            require(not os.path.lexists(history) or not any(plain(history, directory=True).iterdir()),
                    "更新源缺失但仍有历史版本，请先按文档恢复")
            publish_new(staged, current)
        else:
            history.mkdir(exist_ok=True)
            saved = plain(history, directory=True) / previous
            publish_new(current, saved)
            try:
                publish_new(staged, current)
            except BaseException:
                # No file-by-file mutation; restore the whole previous source if possible.
                publish_new(saved, current)
                raise
    print(f"已提升本机更新源 {args.confirm_version}")


def cli():
    parser = argparse.ArgumentParser(description=__doc__)
    verbs = parser.add_subparsers(dest="verb", required=True)
    b = verbs.add_parser("build", help="从受审 main 生成独立正式产物")
    for opt in ("commit", "version", "out", "notes-file", "key-file", "public-key", "npm-modules"):
        b.add_argument(f"--{opt}", required=True)
    b.add_argument("--browser", default=os.environ.get("MIO_BROWSER"), required="MIO_BROWSER" not in os.environ)
    b.add_argument("--previous", help="上一正式版的 latest 目录，首版不传")
    p = verbs.add_parser("promote", help="只替换同盘本机稳定源，不安装")
    for opt in ("source", "channel", "confirm-version", "verifier", "verifier-sha256"):
        p.add_argument(f"--{opt}", required=True)
    args = parser.parse_args()
    try:
        (build if args.verb == "build" else promote)(args)
    except ReleaseError as error:
        parser.exit(1, f"Mio: {error}\n")
    except (OSError, ValueError, KeyError, TypeError, struct.error, zipfile.BadZipFile):
        parser.exit(1, "Mio: 输入或读写校验失败，未完成本次操作\n")


if __name__ == "__main__":
    cli()
