"""Exercise the native Pi switch in a disposable folder (Issue #43). No live Pi commands or shared sessions.

The fixture starts as the legacy v12 workbench with the same plugin links the formal installation has, stages
and activates the native release, turns the RoamBlocks UI plugins off, and then reads the page back.
"""
import json
import os
from pathlib import Path
import re
import runpy
import socket
import subprocess
import sys
import tempfile
import time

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
UI = ["dev.roamblocks.activity", "dev.roamblocks.bunny", "dev.roamblocks.composer", "dev.roamblocks.conversation",
    "dev.roamblocks.dock", "dev.roamblocks.frame", "dev.roamblocks.lead", "dev.roamblocks.menus",
    "dev.roamblocks.navigation", "dev.roamblocks.panels", "dev.roamblocks.shell", "dev.roamblocks.start",
    "dev.roamblocks.starter"]


def run(*args, fail=False):
    p = subprocess.run([NODE, *args], cwd=ROOT, capture_output=True, timeout=180, creationflags=NO_WINDOW)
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
    """The checkout holding the formal Pi data; a linked worktree has none of its own."""
    if (ROOT / ".local/pi-roam/plugins").is_dir():
        return ROOT
    common = subprocess.run(["git", "-C", str(ROOT), "rev-parse", "--path-format=absolute", "--git-common-dir"],
        capture_output=True, check=True, creationflags=NO_WINDOW).stdout.decode().strip()
    return Path(common).parent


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
    (DATA / "plugins").mkdir(parents=True)
    for name in ["roamblocks-ui", "roamblocks-lead", "roamblocks-shell", "roamblocks-bunny"]:
        source = (install_root() / ".local/pi-roam/plugins" / name).resolve(strict=True)
        run("-e", 'require("node:fs").symlinkSync(process.argv[1],process.argv[2],"junction")',
            source, DATA / "plugins" / name)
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


def data_files():
    """Every file the Pi keeps, as relative paths: the switch must not remove or rewrite any of them."""
    return sorted(str(p.relative_to(DATA)) for p in DATA.rglob("*") if p.is_file())


def check_home_backend(saved):
    """The backend stays: coordinator, listener, tasks, models and the owner's data folder are untouched."""
    config = DATA / "roamblocks/config.json"
    assert json.loads(config.read_text())["model"] == "test"
    assert (STORE / status()["current"] / "coordinator" / "host.ts").exists()
    assert (STORE / status()["current"] / "github-loop" / "monitor.mjs").exists()
    assert set(saved) <= set(data_files()), sorted(set(saved) - set(data_files()))
    print("backend files kept", len(saved), flush=True)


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

    release("stage")
    version = status()["next"]
    manifest = json.loads((STORE / version / "manifest.json").read_text())
    assert not any(name.endswith(".tsx") for name in manifest["files"]), "native release still ships a page"
    assert "plugins/roamblocks-home/web.tsx" not in manifest["files"]
    print("staged native release", version, "files", len(manifest["files"]), flush=True)

    # No page is open: the release has to confirm itself, and nothing may invent the receipt for it.
    release("activate", version, "--live")
    assert status()["current"] == version, "activation did not settle"
    ready = json.loads((STORE / "ready.json").read_text())
    state = json.loads((STORE / "state.json").read_text())
    assert ready["version"] == version and ready["activation"] == state["activation"]
    print("activated without a page", version, flush=True)

    off = native("off")
    assert off["native"] is True and off["release"] == version
    states = plugin_states()
    for name in UI:
        if name in states:
            assert states[name] == ("off", False), name
    assert len([n for n in UI if n in states]) >= 12, states
    assert states["dev.roamblocks.home"] == ("loaded", True)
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
    assert on["native"] is False
    restored = plugin_states()
    for name in UI:
        if name in restored:
            assert restored[name] == ("loaded", True), name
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
