"""Exercise the native Pi switch in a disposable folder (Issue #43). No live Pi commands or shared sessions.

The fixture starts as the legacy v12 workbench with its five plugin links on their installed originals: the
trees that still carry the page entries, named by the switch record when the formal installation serves web-less
copies (Issue #46). It stages and activates the native release, makes the plugin folders web-less in the shadow's
own data folder, and reads the page back: the interface is gone while the plugins — and the facets behind it —
stay loaded. The formal installation is only read; nothing of the owner's is opened or written there.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import socket
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
NODE = ROOT / ".local/node26/node.exe"
PI = ROOT / ".local/roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"
NO_WINDOW = getattr(subprocess, "CREATE_NO_WINDOW", 0)

# A direct Python invocation must also enter the private desktop before importing Playwright.
if __name__ == "__main__" and os.name == "nt":
    launcher = Path(__file__).with_name("test-windows.pyw").resolve()
    if not runpy.run_path(str(launcher))["in_test_desktop"]():
        result = subprocess.run(
            [Path(sys.executable).with_name("pythonw.exe"), "-I", "-S", launcher, "--step", "900000",
             NODE, sys.executable, "-I", "-X", "utf8", Path(__file__).resolve(), *sys.argv[1:]],
            cwd=ROOT, stdin=subprocess.DEVNULL, creationflags=NO_WINDOW,
        )
        raise SystemExit(result.returncode)

from playwright.sync_api import sync_playwright

shadow = Path(tempfile.mkdtemp(prefix="native-", dir=ROOT / ".local"))
QA = shadow / ".local/lab"
DATA = QA / "pi-roam"
RELEASE = shadow / "scripts/release.mjs"
NATIVE = shadow / "scripts/native.mjs"
STORE = QA / "rb-releases"
SHOTS = shadow / "shots"
NAME = "roamblocks-home"
# The plugin folders the formal installation links to, and the facets that keep their后台.
FOLDERS = ["roamblocks-ui", "roamblocks-lead", "roamblocks-shell", "roamblocks-starter", "roamblocks-bunny"]
BACKEND = {
    "dev.roamblocks.bunny": ["server.ts", "worker.ts"],
    "dev.roamblocks.lead": ["server.ts"],
    "dev.roamblocks.navigation": ["server.ts"],
    "dev.roamblocks.starter": ["server.ts"],
}


def run(*args, fail=False):
    p = subprocess.run([NODE, *args], cwd=ROOT, capture_output=True, timeout=600, creationflags=NO_WINDOW)
    if (p.returncode != 0) != fail:
        # Never print Pi's output: even the normal start contains a private sign-in. Keep only the program's own
        # error lines, without addresses or paths.
        tail = " | ".join(line for line in p.stderr.decode("utf-8", "replace").splitlines()
            if line.strip() and "http://" not in line and "127.0.0.1" not in line)[-400:]
        raise RuntimeError("Local check failed: " + Path(args[0]).name + " " + str(args[1]) + " :: " + tail)
    return p.stdout.decode("utf-8")


def pi(*args):
    return run(PI, "--dir", DATA, *args)


def release(*args, fail=False):
    return run(RELEASE, *args, "--data", DATA, fail=fail)


def native(*args, fail=False):
    return json.loads(run(NATIVE, *args, "--data", DATA, fail=fail))


def status():
    return json.loads(release("status"))


def install_root():
    """The checkout holding the formal Pi installation; a linked worktree (.git is a file) keeps none of its own."""
    if not (ROOT / ".git").is_file() and (ROOT / ".local/pi-roam/plugins").is_dir():
        return ROOT
    common = subprocess.run(["git", "-C", str(ROOT), "rev-parse", "--path-format=absolute", "--git-common-dir"],
        capture_output=True, check=True, creationflags=NO_WINDOW).stdout.decode().strip()
    main = Path(common).parent
    return main.resolve() if (main / ".local/pi-roam/plugins").is_dir() else ROOT


def init():
    (QA / "fixture").mkdir(parents=True)
    scripts = ("release.mjs", "native.mjs", "home-junction.cjs", "guard.mjs", "sync-task-pr.mjs", "isolated-runs.mjs",
        "isolated-retire.mjs", "isolated-retire-host.mjs", "worktree-retirement.mjs", "test-windows.pyw")
    for part in ["plugins/roamblocks-home", "plugins/roamblocks-home/dist", "scripts", "coordinator", "github-loop"]:
        (shadow / part).mkdir(parents=True)
        for f in (ROOT / part).iterdir():
            if f.is_file() and (part != "scripts" or f.name in scripts):
                (shadow / part / f.name).write_bytes(f.read_bytes())
    for part in ["scripts/isolated-archive", "docs"]:
        (shadow / part).mkdir(parents=True)
    for f in (ROOT / "scripts/isolated-archive").iterdir():
        if f.is_file():
            (shadow / "scripts/isolated-archive" / f.name).write_bytes(f.read_bytes())
    for name in ["隔离会话回收.md", "历史工作树回收.md"]:
        (shadow / "docs" / name).write_bytes((ROOT / "docs" / name).read_bytes())
    engine = Path("plugins/roamblocks-bunny/worktree.ts")
    (shadow / engine).parent.mkdir()
    (shadow / engine).write_bytes((ROOT / engine).read_bytes())
    (shadow / "plugins/roamblocks-starter").mkdir()
    for part in [".local/roam", "plugins/roamblocks-starter/node_modules",
        "coordinator/node_modules", "plugins/roamblocks-home/node_modules"]:
        run("-e", 'require("node:fs").symlinkSync(process.argv[1],process.argv[2],"junction")',
            ROOT / part, shadow / part)
    sources = originals()
    for name in FOLDERS:
        assert [k for k in folder_tree(sources[name]) if Path(k).name == "web.tsx"], "原件缺少页面入口：" + name
    (DATA / "plugins").mkdir(parents=True)
    for name in FOLDERS:
        run("-e", 'require("node:fs").symlinkSync(process.argv[1],process.argv[2],"junction")',
            sources[name], DATA / "plugins" / name)
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    (DATA / "pi.json").write_text(json.dumps({"port": port}))
    models = {"providers": {"Magpie": {
        "name": "Test", "api": "openai-completions", "baseUrl": "http://127.0.0.1:1/v1",
        "apiKey": "local-fixture", "models": [{"id": "test", "name": "test", "reasoning": False,
        "input": ["text"], "cost": dict(input=0, output=0, cacheRead=0, cacheWrite=0),
        "contextWindow": 32000, "maxTokens": 4000}]}}}
    (DATA / "models.json").write_text(json.dumps(models))
    return port


def plugin_states():
    listed = json.loads(pi("plugin", "list", "--json"))["plugins"]
    return {row["name"]: (row["state"], row.get("switch", {}).get("on"))
        for row in listed if row["origin"] == "yours"}


def folder_tree(root):
    """Every file of a plugin folder, as name → digest; node_modules, links and junctions are never entered."""
    files = {}
    for parent, dirs, names in os.walk(root):
        dirs[:] = [d for d in dirs if d != "node_modules" and not (Path(parent) / d).is_symlink()
            and not os.path.isjunction(Path(parent) / d)]
        for name in names:
            path = Path(parent) / name
            if path.is_file() and not path.is_symlink():
                tree_path = str(path.relative_to(root)).replace(os.sep, "/")
                files[tree_path] = hashlib.sha256(path.read_bytes()).hexdigest()
    return files


def registered():
    """Which folder Pi loads for each installed plugin folder, and where the installed original is."""
    return {name: (DATA / "plugins" / name).resolve(strict=True) for name in FOLDERS}


def unlinked(path):
    """Whether a path is itself neither a link nor a junction."""
    return not path.is_symlink() and not os.path.isjunction(path)


def originals():
    """Each plugin folder's installed original: the tree that still carries its page entries.

    scripts/native.mjs points a link at a copy without page entries and records the tree it copied from;
    scripts/release.mjs installedRoots (2b6b750) reads that record the same way. Without a record the link stands
    on the original itself, which in an isolated candidate lives outside that folder. With a record the original
    has to stay inside this repository, and the copy at its recorded place under the data folder.
    """
    root = install_root()
    data = root / ".local/pi-roam"
    ledger = data / "roamblocks/native.json"
    record = {}
    if ledger.exists() or ledger.is_symlink():
        assert ledger.is_file() and unlinked(ledger), "切换记录不是普通文件"
        try:
            saved = json.loads(ledger.read_text(encoding="utf-8"))
        except ValueError:
            raise AssertionError("切换记录不是有效 JSON") from None
        assert isinstance(saved, dict), "切换记录格式不符"
        record = saved.get("folders", {})
        assert isinstance(record, dict), "切换记录格式不符"
    sources = {}
    for name in FOLDERS:
        live = (data / "plugins" / name).resolve(strict=True)
        if name not in record:
            # Nothing was switched: the link stands on the installed tree itself, page entries and all.
            sources[name] = live
            continue
        entry = record[name]
        assert isinstance(entry, dict), "切换记录格式不符：" + name
        copy, original = entry.get("copy"), entry.get("from")
        assert isinstance(copy, str) and isinstance(original, str), "切换记录格式不符：" + name
        copy, original = Path(copy), Path(original)
        assert copy.is_absolute() and original.is_absolute(), "切换记录路径不是绝对路径：" + name
        assert ".." not in (*copy.parts, *original.parts), "切换记录路径异常：" + name
        assert copy == data / "roamblocks/native" / name and original.name == name, "切换记录与插件目录不符：" + name
        assert unlinked(original) and original.is_dir(), "切换记录的原件不是真实目录：" + name
        assert original.resolve().is_relative_to(root), "切换记录的原件不在本仓库：" + name
        original = original.resolve()
        on_original = live == original
        if copy.exists() or copy.is_symlink():
            assert unlinked(copy) and copy.is_dir(), "切换记录的副本不是真实目录：" + name
            copy = copy.resolve()
            assert copy == (data / "roamblocks/native" / name).resolve() and copy.is_relative_to(root), (
                "切换记录的副本越出本仓库：" + name)
            on_original = on_original or live == copy
        assert on_original, "插件联接与切换记录不一致：" + name
        sources[name] = original
    return sources


def with_backend():
    """RoamBlocks plugins that keep a后台 facet. A plugin with only a page entry registers nothing once that facet
    is gone, and Pi stops listing it; every one of these has to stay listed and loaded."""
    kept = set()
    for root in originals().values():
        subdirs = [d for d in root.iterdir() if d.is_dir() and d.name != "node_modules" and unlinked(d)]
        for folder in [root, *subdirs]:
            manifest = folder / "plugin.json"
            if manifest.is_file() and ((folder / "server.ts").exists() or (folder / "worker.ts").exists()):
                kept.add(json.loads(manifest.read_text())["name"])
    return kept | {"dev.roamblocks.home"}


def data_files():
    """Every file the Pi keeps itself, as relative paths: nothing the switch does may remove or rewrite one."""
    files = []
    for parent, dirs, names in os.walk(DATA):
        # The plugin folders are links to the installed trees; what is behind them is checked file by file. The
        # build cache is the Pi's own scratch: an apply rewrites it and it holds nothing of the owner's.
        dirs[:] = [
            d for d in dirs
            if not os.path.isjunction(Path(parent) / d)
            and not (Path(parent) / d).is_symlink()
            and not (parent == str(DATA) and d in ("cache", "logs"))
        ]
        for name in names:
            path = Path(parent) / name
            if path.is_file() and not path.is_symlink():
                files.append(str(path.relative_to(DATA)))
    return sorted(files)


def check_home_backend(saved):
    """The backend stays: coordinator, listener, tasks, models and the owner's data folder are untouched."""
    config = DATA / "roamblocks/config.json"
    assert json.loads(config.read_text())["model"] == "test"
    assert (STORE / status()["current"] / "coordinator" / "host.ts").exists()
    assert (STORE / status()["current"] / "github-loop" / "monitor.mjs").exists()
    assert set(saved) <= set(data_files()), sorted(set(saved) - set(data_files()))[:8]
    print("backend files kept", len(saved), flush=True)


def check_web_less(report, kept_off):
    """The interface is gone plugin by plugin: no page entry anywhere, and every后台 facet still loaded."""
    assert report["native"] is True and report["page"] is False, report["native"]
    before, now, sources = registered(), {}, originals()
    copied = sorted(report["changed"]["off"])
    assert copied == sorted(FOLDERS), copied
    for name in FOLDERS:
        path = before[name]
        now[name] = path
        assert path != sources[name], "the link still points at the installed tree"
        assert path.parent.name == "native", path
        copy, original = folder_tree(path), folder_tree(sources[name])
        # Nothing of the page entry is left, everything else is the installed file, byte for byte.
        pages = sorted(k for k in original if Path(k).name == "web.tsx")
        assert pages, name
        assert [k for k in copy if Path(k).name == "web.tsx"] == [], name
        assert sorted(copy) == sorted(k for k in original if k not in pages), name
        for file, digest in copy.items():
            assert digest == original[file], file
        # The original never changed: it still carries its page entries.
        assert sorted(k for k in folder_tree(sources[name]) if Path(k).name == "web.tsx") == pages, name
    # 有后台面的插件一个都不能少，全都照旧 loaded；只剩页面入口的插件撤下页面入口后 Pi 不再列出它们，
    # 也就是说没有任何 RoamBlocks 插件还在注册页面。开关一个都没被写过。
    listed = plugin_states()
    keep = with_backend()
    assert set(listed) == keep, (sorted(keep - set(listed)), sorted(set(listed) - keep))
    for name, (state, on) in listed.items():
        assert state == "loaded" and on is True, (name, state, on)
    assert not (set(listed) & kept_off), sorted(set(listed) & kept_off)
    print("kept plugins", len(listed), sorted(listed), flush=True)
    for name, facets in BACKEND.items():
        assert report["plugins"][name]["page"] is False, name
        assert report["plugins"][name]["facets"] == facets, (name, report["plugins"][name]["facets"])
        assert report["plugins"][name]["state"] == "loaded", name
    applied = json.loads((DATA / "server/last-apply.json").read_text())
    assert not applied["stopped"] and not applied["restartNeeded"], applied
    assert all(not host["failed"] for step in applied["steps"] for host in step["hosts"]), applied
    print("web-less copies", len(copied), "plugins", len(report["plugins"]), flush=True)


def page_state(page):
    return page.evaluate("""() => ({
        layout: !!document.querySelector("html[data-rb-layout]"),
        home: !!document.querySelector("dialog[data-rb-home]"),
        shell: !!document.querySelector("[data-rb-shell]"),
        panel: !!document.querySelector("[data-rb-home] aside"),
        frame: !!document.querySelector("#root [data-frame]"),
        text: document.body.innerText,
    })""")


def exercise(browser, port):
    login = re.search(r"http://127\.0\.0\.1:" + str(port) + r"/\S+", pi())
    assert login
    context = browser.new_context(viewport={"width": 1370, "height": 960})
    page = context.new_page()
    page.set_default_timeout(20000)
    errors = []
    page.on("pageerror", lambda _: errors.append(1))
    page.goto(login.group(), wait_until="domcontentloaded")
    page.wait_for_selector("html[data-rb-layout]", timeout=60000)
    app_url = page.url
    print("legacy workbench page loaded", flush=True)
    page.close()
    saved = data_files()
    # One plugin is already switched off before the switch: rollback has to leave it off.
    pi("plugin", "off", "dev.roamblocks.start", "--only")
    assert plugin_states()["dev.roamblocks.start"] == ("off", False)

    release("stage")
    version = status()["next"]
    manifest = json.loads((STORE / version / "manifest.json").read_text())
    assert not any(name.endswith(".tsx") for name in manifest["files"]), "native release still ships a page"
    assert "plugins/roamblocks-home/web.tsx" not in manifest["files"]
    print("staged native release", version, "files", len(manifest["files"]), flush=True)

    # No page is open: the release confirms itself only through its own coordinator's answer.
    release("activate", version, "--live")
    assert status()["current"] == version, "activation did not settle"
    ready = json.loads((STORE / "ready.json").read_text())
    state = json.loads((STORE / "state.json").read_text())
    assert ready["version"] == version and ready["activation"] == state["activation"]
    print("activated without a page", version, flush=True)

    off = native("off")
    check_web_less(off, {"dev.roamblocks.start"})
    # The release machinery still sees the installed trees while the switch is on.
    assert status()["current"] == version
    check_home_backend(saved)

    page = context.new_page()
    page.set_default_timeout(20000)
    page.goto(app_url, wait_until="domcontentloaded")
    page.wait_for_timeout(6000)
    print("native dom", json.dumps(page.evaluate("""() => ({
        ids: [...document.querySelectorAll("[id]")].map(e => e.id).slice(0, 16),
        frames: document.querySelectorAll("#root [data-frame]").length,
        size: document.documentElement.outerHTML.length,
        text: document.body.innerText.slice(0, 300),
    })"""), ensure_ascii=False)[:1200], flush=True)
    state = page_state(page)
    assert not state["layout"] and not state["home"] and not state["shell"] and not state["panel"], state
    assert "总管工作台" not in state["text"] and "RoamBlocks" not in state["text"], state["text"][:400]
    assert state["frame"], "the Pi host did not mount its own interface"
    assert not errors, errors
    SHOTS.mkdir()
    # 脱敏：隔离实例的 owner 名取自本机用户名，头像取它的首字母。截图时遮住整行问候和所有含用户名的节点。
    masks = [page.locator("#home-act-title").locator("xpath=..")]
    user = os.environ.get("USERNAME", "")
    if user:
        masks.append(page.locator(f"text={user}"))
        # 头像只显示用户名首字母，按整段文字精确匹配，避免遮到含该字符的容器。
        masks.append(page.locator(f'text="{user[:1]}"'))
    page.screenshot(path=str(SHOTS / "native-desktop.png"), mask=masks)
    print("native page", json.dumps({k: state[k] for k in ("layout", "home", "shell", "panel", "frame")}), flush=True)

    on = native("on")
    assert on["native"] is False and on["page"] is False
    back, sources = registered(), originals()
    for name in FOLDERS:
        assert back[name] == sources[name], name
    assert not (DATA / "roamblocks/native.json").exists() and not (DATA / "roamblocks/native").exists()
    # 恢复后 14 个插件全回到清单：先前停用的 start 仍是 off，回退没有顺手打开它。
    restored = plugin_states()
    assert len(restored) == 14, sorted(restored)
    for name, (state, on) in restored.items():
        assert state == ("off" if name == "dev.roamblocks.start" else "loaded"), (name, state)
        assert on is (name != "dev.roamblocks.start"), (name, on)
    print("links restored, copies removed", flush=True)

    release("rollback", status()["previous"], "--live")
    assert status()["current"] == "v12"
    page.reload(wait_until="domcontentloaded")
    page.wait_for_selector("html[data-rb-layout]", timeout=60000)
    assert not errors, errors
    print("rollback restored the workbench", flush=True)
    page.close()


if __name__ == "__main__":
    print(shadow.name, flush=True)
    test_port = init()
    try:
        with sync_playwright() as pw:
            chrome = pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_BIN",
                "C:/Program Files/Google/Chrome/Application/chrome.exe"), headless=True)
            try:
                exercise(chrome, test_port)
            finally:
                chrome.close()
    finally:
        try:
            pi("stop")
        except Exception:
            pass
    print("native checks completed", flush=True)
