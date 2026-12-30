"""Exercise a local Pi rollout in a disposable folder. No live Pi commands or shared sessions."""
import json
import os
from pathlib import Path
import re
import runpy
import socket
import statistics
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
NODE = ROOT / ".local/node26/node.exe"
PI = ROOT / ".local/roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"
# A background runner may have no console to inherit. Keep its output pipes without opening one.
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

# Run only the GitHub listener regression with a disposable native Pi and a loopback model.
# Exit before the upgrade fixture links any installed plugins or launches a browser.
if __name__ == "__main__" and os.environ.get("RB_TEST_BOT") == "listener":
    subprocess.run(
        [NODE, "--test", "--test-isolation=none", "plugins/roamblocks-home/wake.test.ts"],
        cwd=ROOT, check=True, creationflags=NO_WINDOW,
        env={**os.environ, "PATH": str(NODE.parent) + os.pathsep + os.environ["PATH"]},
        creationflags=NO_WINDOW,
    )
    raise SystemExit(0)

from playwright.sync_api import Error as PlaywrightError, sync_playwright

shadow = Path(tempfile.mkdtemp(prefix="update-", dir=ROOT / ".local"))
# The loop CLI requires <project>/.local/pi-roam, while release fixtures live under shadow/.local.
LOOP = os.environ.get("RB_TEST_BOT") == "loop"
QA = shadow / (".local/.local" if LOOP else ".local/lab")
DATA = QA / "pi-roam"
RELEASE = shadow / "scripts/release.mjs"
STORE = QA / "rb-releases"
NAME = "roamblocks-home"


def run(*args, fail=False):
    p = subprocess.run([NODE, *args], cwd=ROOT, capture_output=True, timeout=100, creationflags=NO_WINDOW)
    if (p.returncode != 0) != fail:
        # Never print Pi's output: even the normal start contains a private sign-in.
        raise RuntimeError("Local check failed: " + Path(args[0]).name + " " + str(args[1]))
    return p.stdout.decode("utf-8")


def pi(*args):
    return run(PI, "--dir", DATA, *args)


def release(*args, fail=False):
    return run(RELEASE, *args, "--data", DATA, fail=fail)


def status():
    return json.loads(release("status"))


def check_switch(version):
    deadline = time.monotonic() + 50
    while time.monotonic() < deadline:
        if not (STORE / "switch.lock").exists():
            result = status()
            if not result.get("installing") and result["current"] == version:
                return
        time.sleep(0.3)
    raise RuntimeError("Version switch was not confirmed")


def init():
    (QA / "fixture").mkdir(parents=True)
    scripts = ("release.mjs", "home-junction.cjs", "guard.mjs", "sync-task-pr.mjs", "isolated-runs.mjs",
        "isolated-retire.mjs", "isolated-retire-host.mjs", "worktree-retirement.mjs",
        "test-windows.pyw")
    for part in ["plugins/roamblocks-home", "plugins/roamblocks-home/dist", "scripts", "coordinator", "github-loop"]:
        (shadow / part).mkdir(parents=True)
        for f in (ROOT / part).iterdir():
            if f.is_file() and (part != "scripts" or f.name in scripts):
                (shadow / part / f.name).write_bytes(f.read_bytes())
    # The manifest also ships the archive companion plugin and the two retirement manuals.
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
    for part in [".local/roam", "plugins/roamblocks-starter/node_modules"]:
        run("-e", 'require("node:fs").symlinkSync(process.argv[1],process.argv[2],"junction")',
            ROOT / part, shadow / part)
    (DATA / "plugins").mkdir(parents=True)
    for name in ["roamblocks-ui", "roamblocks-lead", "roamblocks-shell", "roamblocks-bunny"]:
        source = (ROOT / ".local/pi-roam/plugins" / name).resolve(strict=True)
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


def check_first_paint(page, width, height, theme):
    """Keep Pi running behind the loading desk, including during the first Home.read."""
    probe = page.context.browser.new_page(
        storage_state=page.context.storage_state(), viewport={"width": width, "height": height}, color_scheme=theme)
    probe.set_default_timeout(20000)
    errors = []
    probe.on("pageerror", lambda _: errors.append(1))
    queued = []
    released = False

    def proxy(ws):
        server = ws.connect_to_server()

        def receive(message):
            # Hold the snapshot and subsequent frames in order. Never log the connection or its contents.
            body = message.encode() if isinstance(message, str) else message
            if not released and (queued or all(key in body for key in (b"directory", b"messages", b"tasks", b"folder"))):
                queued.append((ws, message))
            else:
                ws.send(message)

        server.on_message(receive)

    probe.route_web_socket("**/*", proxy)
    probe.add_init_script("""
        window.hostFrames = 0;
        requestAnimationFrame(function sample() {
            const front = document.elementFromPoint(innerWidth / 2, innerHeight / 2);
            if (document.querySelector("#root [data-frame]") &&
                !front?.closest("dialog[open]:is([data-rb-opening],[data-rb-home])")) window.hostFrames++;
            if (!document.querySelector("dialog[open][data-rb-home]")) requestAnimationFrame(sample);
        });
    """)
    opening = probe.locator("dialog[open][data-rb-opening]")
    desk = probe.locator("dialog[open][data-rb-home]")
    geometry = """panel => [getComputedStyle(panel).fontSize, ...["aside", "main > header", "main > footer"].map(s => {
        const {x, y, width, height} = panel.querySelector(s).getBoundingClientRect();
        return [x, y, width, height];
    })]"""
    try:
        probe.goto(page.url, wait_until="domcontentloaded")
        deadline = time.monotonic() + 20
        while not queued and time.monotonic() < deadline:
            probe.wait_for_timeout(50)
        assert queued, "No coordinator snapshot"
        assert opening.count() == 1 and not desk.count(), "Workspace missing or prematurely ready"
        before = opening.evaluate(geometry)
        probe.evaluate("() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))")
        assert probe.evaluate("window.hostFrames") == 0
        released = True
        for ws, message in queued:
            ws.send(message)
        desk.locator("textarea").wait_for()
        assert desk.evaluate(geometry) == before, "Font or workspace geometry changed on first read"
        assert probe.evaluate("window.hostFrames") == 0 and not errors
        print("First paint stable", theme, before, flush=True)
    finally:
        probe.close()


def check_home(page, desk):
    # The installed plugin must work without the Tone build directory or an external icon service.
    assert desk.get_attribute("data-placement") == "inline"
    assert desk.locator("aside").count() == 1
    rail = desk.locator("aside")
    main = desk.locator("main")
    lead = rail.get_by_role("button", name="Bunny", exact=True)
    find = rail.get_by_role("button", name="搜索项目 Bot")
    assert find.locator(".lucide-search").is_visible() and lead.is_visible()
    assert lead.bounding_box()["y"] < find.bounding_box()["y"]
    find.click()
    assert desk.get_by_role("button", name="交办", exact=True).locator(".lucide-clipboard-list").is_visible()
    send = desk.get_by_role("button", name="发送", exact=True)
    assert send.is_disabled() and send.locator(".lucide-arrow-up").is_visible()
    metrics = [rail.bounding_box()["width"], send.bounding_box()["width"], main.locator("footer").bounding_box()["height"]]
    print("Desktop rail, send, composer", metrics, flush=True)
    assert abs(metrics[0]-256) < 1 and abs(metrics[1]-26) < 1 and abs(metrics[2]-75) <= 2
    search = desk.get_by_role("searchbox", name="查找 Bot")
    search.fill("无此联系人")
    desk.get_by_text("未找到 Bot", exact=True).wait_for()
    assert lead.is_visible()
    desk.get_by_role("button", name="清除", exact=True).click()
    assert search.input_value() == "" and search.evaluate("el => el === document.activeElement")
    search.press("Escape")
    assert not search.count() and find.evaluate("el => el === document.activeElement")
    page.set_viewport_size({"width": 768, "height": 844})
    assert rail.is_visible() and rail.bounding_box()["width"] > 0
    page.set_viewport_size({"width": 767, "height": 844})
    toggle = desk.get_by_role("button", name="切换侧栏")
    assert not rail.is_visible() and toggle.is_visible()
    toggle.click()
    lead.wait_for()
    page.set_viewport_size({"width": 768, "height": 844})
    page.wait_for_function('document.querySelector("[data-rb-home]").dataset.drawer === "false"')
    assert rail.is_visible()
    page.set_viewport_size({"width": 390, "height": 844})
    assert not rail.is_visible() and send.bounding_box()["height"] >= 44
    toggle.press("Enter")
    find.wait_for()
    assert lead.evaluate("el => el === document.activeElement")
    page.keyboard.press("Tab")
    assert rail.evaluate("el => el.contains(document.activeElement)")
    page.keyboard.press("Escape")
    lead.wait_for(state="hidden")
    assert toggle.evaluate("el => el === document.activeElement")
    toggle.press("Enter")
    find.wait_for()
    assert find.bounding_box()["width"] >= 44
    find.click()
    search.wait_for()
    assert toggle.get_attribute("aria-expanded") == "true"
    page.keyboard.press("Escape")
    search.wait_for(state="hidden")
    page.set_viewport_size({"width": 1370, "height": 960})
    textbox = desk.get_by_role("textbox", name="给 Bunny 写消息")
    initial = textbox.bounding_box()["height"]
    textbox.fill("输入法选词")
    textbox.dispatch_event("keydown", {"key": "Enter", "isComposing": True})
    textbox.press("Shift+Enter")
    assert textbox.input_value() == "输入法选词\n"
    assert textbox.bounding_box()["height"] > initial
    desk.get_by_role("button", name="交办", exact=True).press("Space")
    consent = desk.get_by_role("checkbox", name="允许改源码")
    assert not consent.is_checked()
    consent.press("Space")
    assert consent.is_checked()
    desk.get_by_role("button", name="交办 · RoamBlocks").click()
    assert send.is_enabled() and textbox.input_value() == "输入法选词\n"
    assert not desk.locator("[data-author]").count()
    print("Tone controls, mobile drawer, composition and consent passed", flush=True)


from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import threading

def chat_reply(payload):
    turn = sum(m["role"] == "user" for m in payload["messages"])
    if turn == 1:
        return "收到。我会在独立工作树里核对改动。"
    if turn >= 6:
        return """我检查了“界面修复”工作树，主目录保持原样。

### 本轮检查结果

| 检查项 | 结果 | 说明 |
| --- | --- | --- |
| 直聊 | 通过 | 原会话和草稿都保留了 |
| 输入 | 通过 | 支持中文组词和换行 |
| 工作树 | 通过 | 只有选中的目录发生变化 |

可以点右上角的工作树名称查看改动。需要核对文件时，点「视图」打开文件面板。"""
    rows = "".join(f"| 样例 {i} | 通过 | 已检查原始目录，未发现未提交文件。 |\n" for i in range(6))
    section = ("这是一个用于验证聊天流畅度与工作树切换的本机示例。" * 3
        + "\n\n### 本机验证结果\n\n| 检查项 | 结果 | 说明 |\n| --- | --- | --- |\n" + rows
        + "\n\n- **会话恢复**。保留未发送的草稿。\n- 切换工作树后检查 `git status`。\n\n")
    return section * 14 + f"已核对 {turn} 轮。"


def check_shortcut_rule(page, active):
    selectors=page.evaluate("""() => Array.from(document.styleSheets)
        .filter(sheet=>sheet.href?.includes('/roamblocks-ui~composer.'))
        .flatMap(sheet=>Array.from(sheet.cssRules).filter(group=>group instanceof CSSMediaRule)
            .flatMap(group=>Array.from(group.cssRules).map(rule=>rule.selectorText)
                .filter(selector=>selector?.includes('composing'))))""")
    assert len(selectors)==1
    prefix = "[data-composer-field][data-rb-composing]" if active else "[data-composer-field]:has([data-message][data-composing])"
    assert selectors[0].startswith(prefix)


def check_writing(page, desk, frame, tx, errors):
    # One frame per physical key. Check text and node reuse, report time without a machine-specific gate.
    page.set_viewport_size({"width": 1536, "height": 864})
    page.emulate_media(color_scheme="dark", reduced_motion="reduce")
    frame.get_by_text("收到。我会在独立工作树里核对改动。", exact=True).wait_for()
    for turn in range(2, 6):
        tx.fill(f"请继续验证第 {turn} 轮的工作树状态。")
        tx.press("Enter")
        frame.get_by_text(f"已核对 {turn} 轮。", exact=True).last.wait_for(timeout=40000)
    frame.locator("[data-composer-send]").wait_for()
    tx.focus()
    page.wait_for_timeout(450)
    tx.evaluate("""el => {
        const mirror = el.closest('[data-composer-field]').querySelector('textarea[aria-hidden]');
        const samples = [], replacements = [];
        const observer = new MutationObserver(changes => replacements.push(...changes));
        observer.observe(mirror, {childList:true});
        function key() {
            const start = performance.now();
            requestAnimationFrame(() => samples.push(performance.now() - start));
        }
        el.addEventListener('beforeinput', key);
        window.finishKeys = () => {
            observer.disconnect();
            el.removeEventListener('beforeinput', key);
            return {samples, replaced: replacements.length, same: mirror.value === mirror.defaultValue};
        };
    }""")
    keys = "abcdefghijklmnopqrstuvwxyz0123456789"
    for key in keys:
        page.keyboard.press(key)
        page.wait_for_timeout(16)
    page.wait_for_timeout(320)
    data = page.evaluate("finishKeys()")
    times = sorted(data["samples"])
    assert len(times) == len(keys) and tx.text_content() == keys and data["same"]
    print("beforeinput to RAF median, P95, maximum (ms)",
          [round(x, 1) for x in (statistics.median(times),times[(95*len(times)+99)//100-1],times[-1])],
          "mirror child changes", data["replaced"], flush=True)
    assert data["replaced"] <= 2
    tx.fill("")
    assert tx.evaluate("""el=>{
        const mirror=el.closest('[data-composer-field]').querySelector('textarea[aria-hidden]');
        return !mirror.value && !mirror.defaultValue && !mirror.textContent;
    }""")
    scroller = frame.locator("[data-transcript-scroller]")
    def scroll_sizes():
        return scroller.evaluate("""sc => {
            const row = Array.from(sc.querySelectorAll('[data-row-key][data-seen] [data-transcript-answer="final"]')).at(-1);
            const boxes = Array.from(row.querySelectorAll('[data-transcript-markdown] > [data-text-context] > div[data-fade]'));
            return [sc.scrollHeight, sc.scrollTop, boxes.length, boxes.every(box=>box.offsetHeight>0)];
        }""")
    check_shortcut_rule(page, True)
    # Pi decorates each row when it first becomes visible. Measure the last
    # answer at its own scroll position after the two-part response has settled.
    scroller.evaluate("sc=>{sc.scrollTop=sc.scrollHeight}")
    page.wait_for_timeout(640)
    before = scroll_sizes()
    assert before[2:] == [14, True], before
    tx.evaluate("""el => {
        const field=el.closest('[data-composer-field]'), mirror=field.querySelector('textarea[aria-hidden]');
        const node=mirror.firstChild;
        const samples=[];
        const key=()=>{const t=performance.now();requestAnimationFrame(()=>samples.push(Math.round(performance.now()-t)))};
        el.addEventListener('beforeinput',key);
        window.editCheck=()=>[mirror.firstChild===node, mirror.value, mirror.defaultValue, mirror.textContent,
            field.querySelector('[data-composer-send]').disabled, field.hasAttribute('data-rb-composing')];
        window.endEdits=()=>{el.removeEventListener('beforeinput',key);return samples};
    }""")
    def check_value(value):
        assert page.evaluate("editCheck()") == [True, value, value, value, not value, False]
    for _ in range(3):
        page.keyboard.press("a")
        check_value("a")
        page.keyboard.press("Backspace")
        check_value("")
    page.wait_for_timeout(100)
    print("first keys and clearing (ms)", page.evaluate("endEdits()"), flush=True)
    cdp = page.context.new_cdp_session(page)
    cdp.send("Performance.enable")
    def style_ms():
        return next(t["value"]*1000 for t in cdp.send("Performance.getMetrics")["metrics"]
                    if t["name"]=="RecalcStyleDuration")
    tools = frame.locator('[data-composer-field] [role=group] button')
    def compose(word):
        cdp.send("Input.imeSetComposition", dict(text=word, selectionStart=len(word), selectionEnd=len(word)))
    def hidden():
        return tools.evaluate_all("els => els.length>0 && els.every(b=>getComputedStyle(b).visibility==='hidden')")
    compose("zh")
    assert hidden() and page.evaluate("editCheck().at(-1)")
    compose("")
    assert not hidden()
    check_value("")
    readings = []
    for i in range(4):
        initial = style_ms()
        for word in ("z","zh","zho","zhon","zhong"):
            compose(word)
            page.wait_for_timeout(16)
        assert hidden()
        cdp.send("Input.insertText", {"text": "中"})
        page.wait_for_timeout(40)
        assert not hidden()
        check_value("中"*(i+1))
        readings.append(round(style_ms()-initial,1))
    print("style time per IME composition (ms)", readings, flush=True)
    cdp.detach()
    tx.press("ArrowLeft")
    page.keyboard.insert_text("文")
    check_value("中中中文中")
    tx.press("Backspace")
    check_value("中中中中")
    tx.fill("")
    check_value("")
    after = scroll_sizes()
    assert after[2:] == before[2:] and abs(after[0]-before[0])<2 and abs(after[1]-before[1])<2, (before,after)
    scroller.evaluate("sc=>{sc.scrollTop=0}")
    page.wait_for_timeout(420)
    scroller.evaluate("sc=>{sc.scrollTop=sc.scrollHeight}")
    page.wait_for_timeout(420)
    returned = scroll_sizes()
    # Visiting older rows can add their own copy controls. Check the original
    # answer and the final scroll anchor independently of those rows' heights.
    assert returned[2:] == before[2:], (before,returned)
    scroller.evaluate("sc=>{sc.scrollTop=sc.scrollHeight}")
    assert frame.get_by_text("已核对 5 轮。",exact=True).last.evaluate("""n=>{
        const rect=n.getBoundingClientRect(), port=n.closest('[data-transcript-scroller]').getBoundingClientRect()
        return rect.height>0 && rect.bottom<=port.bottom && rect.top>=port.top
    }""")
    tx.blur()
    assert tx.evaluate("""e=>!Object.hasOwn(e.closest('[data-composer-field]').querySelector('textarea'),'defaultValue')""")
    tx.focus()
    page.keyboard.insert_text("中文输入")
    tx.press("Shift+Enter")
    page.keyboard.insert_text("请核对本轮结果。")
    check_value("中文输入\n请核对本轮结果。")
    assert "中文输入" in tx.inner_text() and "请核对本轮结果。" in tx.inner_text()
    tx.press("Enter")
    frame.get_by_text("本轮检查结果", exact=True).last.wait_for()
    frame.locator("[data-composer-send]").wait_for()
    page.wait_for_timeout(640)
    # The Windows bridge reserves this rectangle for Minimize, Restore and Close.
    page.evaluate("document.documentElement.style.setProperty('--titlebar-area-width','calc(100vw - 140px)')")
    assert desk.get_by_role("button", name="管理工作树").evaluate("el=>el.getBoundingClientRect().right <= innerWidth-140")
    page.evaluate("document.documentElement.style.removeProperty('--titlebar-area-width')")
    page.mouse.move(250, 500)
    for width, height in [(1536,864), (375,812)]:
        page.set_viewport_size({"width": width, "height": height})
        page.wait_for_timeout(420)
        scroller = frame.locator("[data-transcript-scroller]")
        scroller.evaluate("el=>{ el.scrollTop=el.scrollHeight; }")
        page.wait_for_timeout(430)
        desk.screenshot(path=str(shadow / f"chat-{width}.png"))
        assert not frame.locator("[data-coding-session-header]").is_visible()
        assert not frame.locator("[data-coding-add]").is_visible()
        assert desk.get_by_role("heading", name="RoamBlocks 工程 Bot").count() == 1
        assert desk.evaluate("d=>d.scrollWidth<=d.clientWidth")
        assert frame.evaluate("""el=>{
            const rect=s=>el.querySelector(s).getBoundingClientRect();
            const msg=rect('[data-transcript-answer]'), input=rect('[data-composer-field]');
            return Math.abs(msg.x-input.x)<12 && Math.abs(msg.width-input.width)<14;
        }""")
        views = desk.get_by_role("button", name="会话视图")
        views.click()
        frame.locator("[data-coding-add]").wait_for()
        assert not desk.get_by_role("group",name="对话布局").count()
        views.click()
        assert not frame.locator("[data-coding-add]").is_visible()
    page.set_viewport_size({"width":1536,"height":864})
    page.emulate_media(color_scheme="light", reduced_motion="reduce")
    page.wait_for_timeout(450)
    desk.screenshot(path=str(shadow / "chat-light.png"))
    frame.locator("[data-providers-model-trigger]").click()
    option = page.get_by_role("option").first
    option.wait_for()
    # A body portal behind a modal dialog can pass is_visible() without being clickable.
    option.click(trial=True, timeout=4500)
    page.keyboard.press("Escape")
    tx.fill("保留这条未发送的草稿")
    tx.blur()
    page.wait_for_timeout(230)
    desk.get_by_role("button",name="返回 Bunny").click()
    draft=desk.get_by_role("textbox",name="给 Bunny 写消息")
    assert draft.input_value()=="Bunny 草稿"
    draft.press("End")
    draft.press("a")
    draft.press("b")
    assert draft.input_value()=="Bunny 草稿ab"
    assert draft.evaluate("el=>el.value===el.defaultValue && Object.hasOwn(el,'defaultValue')")
    assert not page.locator("#root").evaluate("el=>el.inert")
    desk.get_by_role("button",name="RoamBlocks 工程 Bot",exact=True).click()
    tx.wait_for()
    assert tx.text_content()=="保留这条未发送的草稿"
    page.reload()
    tx.wait_for()
    assert tx.text_content()=="保留这条未发送的草稿"
    # The native button may be replaced by the v12 toolbar during mount.
    tx.focus()
    frame.get_by_role("button", name="打开文件面板").wait_for()
    paperclip = frame.locator('[data-composer-field] button[aria-label="附加文件"]').filter(visible=True).first
    paperclip.click(trial=True, timeout=5000)
    with page.expect_file_chooser() as chooser:
        paperclip.click()
    chooser.value.set_files({"name":"sample.txt", "mimeType":"text/plain", "buffer":b"ok"})
    frame.locator("[data-composer]").get_by_text(re.compile("sample.txt")).first.wait_for(state="attached")
    assert not errors
    print("chat layout, title bar, views, IME, model picker, attachment and drafts passed", flush=True)


class Model(BaseHTTPRequestHandler):
    def log_message(self,*args):
        pass

    def do_POST(self):
        payload=json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if LOOP:
            return self.respond(self.server.loop.reply(payload))
        if os.environ.get("RB_MEMORY"):
            self.server.inputs.append(json.dumps(payload["messages"],ensure_ascii=False))
        names=[t["function"]["name"] for t in payload.get("tools",[])]
        q=sum(m["role"]=="tool" for m in payload["messages"])
        worker="rb_change" in names
        if worker:
            assert sorted(names)==["rb_change","rb_list","rb_read"]
            print("restricted native task",q,flush=True)
        if worker and os.environ.get("RB_MEMORY"):
            self.server.worker_inputs.append(json.dumps(payload["messages"],ensure_ascii=False))
        revision=worker and "第二轮核验" in json.dumps(payload["messages"],ensure_ascii=False)
        probe=worker and os.environ.get("RB_STEER")
        if probe:
            if q==0:
                time.sleep(5)
            if "补充验证" in json.dumps(payload["messages"],ensure_ascii=False):
                self.server.steered=True
            if q>=3:
                assert "开发任务仅允许本单项目工具" in json.dumps(payload["messages"],ensure_ascii=False)
        tool=worker and (q<2 or (revision and q==(3 if probe else 2)) or (probe and q==2))
        if worker and not tool:
            time.sleep(6)
        delta={"role":"assistant","content":None if tool else ("已核对新建 Bot 职责字段。" if worker else "等待站长确认。")}
        if os.environ.get("RB_TEST_BOT") == "chat":
            delta["content"] = chat_reply(payload)
        if tool:
            args={"path":"plugins/roamblocks-home/create-bot.tsx"}
            if q:
                args.update(before="维护工作台，核对改动",after="维护工作台，验证改动")
            if revision:
                args.update(before="维护工作台，验证改动",after="维护工作台，核验改动")
            delta["tool_calls"]=[dict(index=0,id="call"+str(time.time_ns()),type="function",function=dict(name="rb_change" if q else "rb_read",arguments=json.dumps(args)))]
        if probe and q==2:
            delta["tool_calls"][0]["function"]=dict(name="bash",arguments=json.dumps({"command":"echo denied"}))
        self.respond(delta)

    def respond(self, delta):
        tool=bool(delta.get("tool_calls"))
        block=dict(id="reply",object="chat.completion.chunk",created=int(time.time()),model="test",choices=[dict(index=0,delta=delta,finish_reason=None)])
        self.send_response(200)
        self.send_header("Content-Type","text/event-stream")
        self.end_headers()
        if os.environ.get("RB_TEST_BOT") == "chat" and delta.get("content","").endswith("已核对 5 轮。"):
            # Append to a row that Pi has already marked as laid out.
            text = delta["content"]
            delta["content"] = text[:120]
            self.wfile.write(("data: "+json.dumps(block)+"\n\n").encode())
            self.wfile.flush()
            time.sleep(0.5)
            block["choices"][0]["delta"] = {"content": text[120:]}
        raw="data: "+json.dumps(block)+"\n\n"
        block["choices"]=[dict(index=0,delta={},finish_reason="tool_calls" if tool else "stop")]
        raw+="data: "+json.dumps(block)+"\n\ndata: [DONE]\n\n"
        self.wfile.write(raw.encode())

def check_engineering(page, desk, sample, server, errors):
    def click(name):
        desk.get_by_role("button",name=name,exact=True).click()
    name="RoamBlocks 工程 Bot"
    path=DATA/"roamblocks/contacts.json"
    click("新建 Bot")
    desk.get_by_placeholder("例如 RoamBlocks 工程 Bot").fill(name)
    desk.get_by_placeholder("维护工作台，核对改动").fill("维护工作台，验证改动")
    click("头像 3")
    desk.get_by_role("checkbox").click()
    page.mouse.move(590,250)
    if not LOOP:
        desk.screenshot(path=str(ROOT/".local/create.png"))
    click("创建 Bot")
    contact = desk.get_by_role("button",name=name,exact=True)
    contact.wait_for()
    assert abs(contact.bounding_box()["height"] - 32) < 1
    # The live contact mark may arrive before the next directory poll supplies its profile.
    desk.get_by_title(name + " · 维护工作台，验证改动", exact=True).get_by_role("button", name=name, exact=True).wait_for()
    assert not desk.locator("aside nav section").count()
    if not LOOP:
        desk.screenshot(path=str(ROOT/".local/created.png"))
    assert path.exists(), "registration failed"
    record=json.loads(path.read_text(encoding="utf-8"))["bots"][0]
    if LOOP:
        return server.loop.check(page, desk, record, errors)
    assert not desk.locator("[data-author]").count()
    click("新建 Bot")
    desk.get_by_label("名称",exact=True).fill(name)
    desk.get_by_label("职责",exact=True).fill("维护工作台，验证改动")
    click("头像 3")
    desk.get_by_role("checkbox").click()
    click("创建 Bot")
    desk.get_by_text(re.compile("创建未确认")).wait_for()
    click("取消")
    assert json.loads(path.read_text(encoding="utf-8"))["bots"]==[record]
    page.reload()
    draft=desk.get_by_role("textbox",name="给 Bunny 写消息")
    if os.environ.get("RB_MEMORY"):
        click("记忆")
        panel=desk.get_by_role("dialog",name="长期记忆")
        def add(title,content):
            panel.get_by_label("记忆标题").fill(title)
            panel.get_by_label("记忆正文").fill(content)
            click("添加记忆")
            panel.get_by_text(content,exact=True).wait_for()
        add("验收规范","验收先看界面，单独检查窄屏。")
        click("置顶")
        panel.get_by_text("取消置顶").wait_for()
        panel.screenshot(path=str(ROOT/".local/bunny-memory.png"))
        scope=panel.get_by_label("记忆范围")
        scope.select_option(label=name+" · 私有")
        add("验收规范","交付前保留可回退版本。")
        click("置顶")
        panel.get_by_text("取消置顶").wait_for()
        scope.select_option(label="RoamBlocks · 项目共享")
        add("测试约定","桌面使用模拟数据。")
        click("置顶")
        panel.get_by_text("取消置顶").wait_for()
        panel.get_by_text("项目资料与读取权限").click()
        panel.get_by_label(name+" · 主聊天").click()
        panel.locator("input[type=checkbox]:checked").nth(1).wait_for()
        assert panel.get_by_label(name+" · 主聊天").is_checked()
        panel.screenshot(path=str(ROOT/".local/grant.png"))
        click("关闭")
        draft.fill("验收规范是什么")
        draft.press("Enter")
        desk.get_by_text("等待站长确认。",exact=True).first.wait_for()
        x=server.inputs[-1]
        assert "验收先看界面" in x and "交付前保留" not in x and "桌面使用" not in x
        print("Bunny private recall verified",flush=True)
        click(name)
        frame=desk.locator("[data-rb-direct]")
        tx=frame.get_by_role("textbox",name="消息",exact=True)
        tx.fill("记住：每次验收都要记录版本号")
        tx.press("Enter")
        frame.get_by_text("等待站长确认。",exact=True).first.wait_for()
        x=server.inputs[-1]
        print("bot recall", "交付前保留" in x,"桌面使用" in x,flush=True)
        assert "验收先看界面" not in x and "交付前保留" in x and "桌面使用" in x
        click("记忆")
        panel.get_by_text("每次验收都要记录版本号",exact=True).first.wait_for()
        scope.select_option(label="RoamBlocks · 项目共享")
        panel.get_by_text("项目资料与读取权限").click()
        panel.get_by_label(name+" · 主聊天").click()
        panel.locator("input[type=checkbox]:checked").nth(1).wait_for(state="detached")
        panel.locator("fieldset:enabled").wait_for()
        assert not panel.get_by_label(name+" · 主聊天").is_checked()
        click("关闭")
        page.reload()
        tx.fill("验收版本号")
        tx.press("Enter")
        frame.get_by_text("等待站长确认。",exact=True).nth(1).wait_for()
        x=server.inputs[-1]
        assert "桌面使用" not in x and "交付前保留" in x
        assert not errors
        print("direct capture, project grant, revocation and refresh verified",flush=True)
        click("记忆")
        panel.locator("article").filter(has_text="交付前保留").get_by_text("遗忘", exact=True).click()
        click("确认永久遗忘")
        panel.get_by_text("交付前保留可回退版本。",exact=True).wait_for(state="detached")
        click("关闭")
        page.set_viewport_size({"width":375,"height":760})
        click("切换侧栏")
        click("记忆")
        panel.get_by_text("每次验收都要记录版本号",exact=True).first.wait_for()
        assert panel.evaluate("el=>el.scrollWidth<=el.clientWidth+1")
        panel.screenshot(path=str(ROOT/".local/mobile-memory.png"))
        click("关闭")
        click("切换侧栏")
        page.set_viewport_size({"width":1370,"height":960})
        tx.fill("验收版本号")
        tx.press("Enter")
        frame.get_by_text("等待站长确认。",exact=True).nth(2).wait_for()
        assert "交付前保留" not in server.inputs[-1]
        click("管理工作树")
        desk.get_by_label("工作树名称").fill("版本验收")
        click("新建并切换")
        desk.get_by_role("button",name="管理工作树").get_by_text("版本验收",exact=True).wait_for()
        tx=desk.locator("[data-rb-direct]").get_by_role("textbox",name="消息",exact=True)
        tx.fill("验收版本号")
        tx.press("Enter")
        desk.locator("[data-rb-direct]").get_by_text("等待站长确认。",exact=True).first.wait_for()
        assert "每次验收都要记录版本号" in server.inputs[-1] and "交付前保留" not in server.inputs[-1]
        click("记忆")
        scope.select_option(label="RoamBlocks · 项目共享")
        panel.get_by_text("项目资料与读取权限").click()
        panel.get_by_label(name+" · 执行任务").click()
        panel.locator("input[type=checkbox]:checked").nth(1).wait_for()
        click("关闭")
        desk.get_by_label("会话操作").click()
        click("交办给此 Bot")
        desk.get_by_role("checkbox",name="允许改源码").click()
        desk.get_by_label("关联 Issue").fill("#2")
        desk.locator("textarea").fill("核对新建 Bot 表单，将职责示例中的核对改动改为验证改动，附差异。")
        click("确认交办")
        desk.locator('section[data-state=review]').wait_for(timeout=90000)
        assert len(server.worker_inputs)>=3
        assert all("桌面使用" in x and "每次验收" not in x and "验收先看" not in x for x in server.worker_inputs)
        assert not errors
        print("forget, new session and scoped worker requests verified",flush=True)
        server.shutdown()
        server.server_close()
        return
    draft.fill("原文")
    with page.expect_file_chooser() as chooser:
        click("插入文本文件")
    chooser.value.set_files({"name":"note.txt", "mimeType":"text/plain", "buffer":b"sample"})
    page.wait_for_function("document.querySelector('[data-rb-draft]').value.endsWith('sample')")
    assert draft.input_value()=="原文\n\nnote.txt\nsample"
    draft.fill("Bunny 草稿")
    before=page.url
    click(name)
    frame=desk.locator('[data-rb-direct] [data-coding-session="'+record['id']+'"]')
    frame.wait_for()
    assert page.url == before and not draft.count()
    tx=frame.get_by_role("textbox",name="消息",exact=True)
    trees=desk.get_by_role("button",name="管理工作树")
    trees.get_by_text("默认工作树",exact=True).wait_for()
    worktrees = QA / "RoamBlocks/.local/worktrees"
    assert not list(QA.glob("bunny-*"))
    assert len(list(worktrees.glob("bunny-*")))==1
    tx.fill("私聊隔离测试")
    tx.press("Enter")
    if os.environ.get("RB_TEST_BOT") == "chat":
        check_writing(page, desk, frame, tx, errors)
        release("rollback", "v12", "--live")
        desk.wait_for(state="detached")
        check_shortcut_rule(page, False)
        assert not errors
        print("toolbar selector restored on unload",flush=True)
        server.shutdown()
        server.server_close()
        return
    frame.get_by_text("等待站长确认。",exact=True).first.wait_for()
    click("管理工作树")
    desk.get_by_text("当前",exact=True).wait_for()
    desk.get_by_label("工作树名称").fill("界面修复")
    click("新建并切换")
    trees.get_by_text("界面修复",exact=True).wait_for()
    assert len(list(worktrees.glob("bunny-*")))==2
    desk.screenshot(path=str(shadow/"direct.png"))
    page.keyboard.press("Escape")
    page.reload()
    frame.get_by_text("等待站长确认。",exact=True).first.wait_for()
    trees.get_by_text("界面修复",exact=True).wait_for()
    assert page.url == before
    tx.fill("只属于项目 Bot 的草稿")
    tx.blur()
    page.wait_for_timeout(400)
    click("返回 Bunny")
    assert draft.input_value()=="Bunny 草稿"
    click(name)
    frame.get_by_text("等待站长确认。",exact=True).first.wait_for()
    assert page.url == before
    trees.get_by_text("界面修复",exact=True).wait_for()
    assert not desk.locator("[data-author]").count()
    assert "只属于项目 Bot 的草稿" in (tx.text_content() or tx.evaluate("el => el.value"))
    click("管理工作树")
    click("切换到默认工作树")
    trees.get_by_text("默认工作树",exact=True).wait_for()
    click("切换到界面修复")
    trees.get_by_text("界面修复",exact=True).wait_for()
    click("关闭工作树")
    assert not desk.locator("aside").get_by_text("项目文件夹").count()
    desk.get_by_label("会话操作").click()
    click("交办给此 Bot")
    assert desk.get_by_label("交办给").input_value()==record["id"]
    click("交办 · RoamBlocks")
    assert draft.input_value()=="Bunny 草稿"
    click(name)
    desk.get_by_label("会话操作").click()
    click("打开项目 RoamBlocks")
    page.locator('[data-coding-project="'+record["projects"][0]["id"]+'"]').wait_for()
    assert not errors
    project_prompt=page.locator('[data-coding-project] [data-composer-field] [data-message][contenteditable=true]:visible').first
    project_prompt.wait_for()
    assert not project_prompt.text_content()
    project_prompt.focus()
    assert project_prompt.evaluate("""el=>!el.closest('[data-rb-home]') &&
        Object.hasOwn(el.closest('[data-composer-field]').querySelector('textarea[aria-hidden]'),'defaultValue')""")
    page.keyboard.press("a")
    cdp = page.context.new_cdp_session(page)
    cdp.send("Input.imeSetComposition",dict(text="zho",selectionStart=3,selectionEnd=3))
    assert project_prompt.evaluate("el=>el.closest('[data-composer-field]').hasAttribute('data-rb-composing')")
    cdp.send("Input.insertText",dict(text="中"))
    cdp.detach()
    assert project_prompt.text_content()=="a中"
    project_prompt.press("Backspace")
    project_prompt.press("Backspace")
    assert not project_prompt.text_content()
    print("private chat and native project composer verified",flush=True)
    page.get_by_role("button",name="返回 Bunny").click()
    click("交办")
    assert draft.input_value()==""
    assert desk.get_by_label("交办给").input_value()==record["id"]
    tree_select=desk.get_by_label("交办工作树")
    tree_select.wait_for()
    assert "界面修复" in tree_select.locator("option:checked").inner_text()
    desk.get_by_role("checkbox",name="允许改源码").click()
    assert desk.get_by_role("button",name="确认交办",exact=True).is_disabled()
    desk.get_by_label("关联 Issue").fill("#2")
    assert tree_select.count()==0
    desk.locator("textarea").fill("核对新建 Bot 表单，将职责示例中的核对改动改为验证改动，附差异。")
    click("确认交办")
    task=desk.locator("section[data-state]")
    running=desk.get_by_role("button", name=re.compile("^进入任务会话 "))
    running.wait_for()
    assert running.count()==1 and "#2" in running.inner_text()
    assert not desk.locator("aside").get_by_text("界面修复").count()
    click(name)
    frame.wait_for()
    trees.get_by_text("界面修复",exact=True).wait_for()
    page.mouse.move(1,1)
    desk.screenshot(path=str(ROOT/".local/working.png"))
    running.click()
    native=desk.locator('[data-rb-direct] [data-coding-session]:not([data-coding-session="'+record['id']+'"])')
    native.wait_for()
    session=native.get_attribute("data-coding-session")
    assert session and session!=record["id"]
    assert (DATA/"roamblocks/task-sessions"/(session+".json")).exists()
    native.get_by_role("textbox",name="消息",exact=True).wait_for()
    page.mouse.move(1,1)
    desk.screenshot(path=str(ROOT/".local/native.png"))
    if os.environ.get("RB_STEER"):
        field=native.get_by_role("textbox",name="消息",exact=True)
        field.fill("补充验证，请保留工作树。")
        clip=native.locator('[data-composer-field] button[aria-label="附加文件"]').filter(visible=True).first
        with page.expect_file_chooser() as chooser:
            clip.click()
        chooser.value.set_files({"name":"sample.txt", "mimeType":"text/plain", "buffer":b"task note"})
        native.locator("[data-composer]").get_by_text(re.compile("sample.txt")).first.wait_for(state="attached")
        field.press("Enter")
        native.get_by_text(re.compile("补充验证")).first.wait_for()
        field.fill("独立任务草稿")
        field.blur()
        print("sent owner message and attachment to task",flush=True)
        running.wait_for(state="detached",timeout=35000)
        assert field.text_content()=="独立任务草稿" and server.steered
        print("steer, blocked shell and draft verified",flush=True)
        if os.environ.get("RB_ARCHIVE"):
            # A viewer and a draft must survive a cleanup sweep.
            page.wait_for_timeout(35000)
            assert field.text_content()=="独立任务草稿"
    # The worker must finish its Git checks, commit and report before the rail can retire the row.
    running.wait_for(state="detached", timeout=90000)
    if native.count():
        page.get_by_role("button",name="返回 Bunny").click()
    progress = task.locator("button[aria-expanded]").first
    if progress.get_attribute("aria-expanded") == "false":
        progress.click()
    desk.get_by_text(re.compile("esbuild tsx")).first.wait_for()
    page.wait_for_timeout(420)
    desk.locator('section[data-state=review]').wait_for()
    running.wait_for(state="detached")
    desk.get_by_text(re.compile("任务分支已提交")).first.wait_for()
    report="已核对新建 Bot 职责字段。"
    def check_report(round_number):
        # Each round is rendered beside the progress section. Both rounds may have identical text.
        label=task.locator("xpath=following-sibling::div").get_by_text(re.compile(rf"第\s*{round_number}\s*轮回报"))
        answer=label.locator('xpath=ancestor-or-self::div[.//button[@aria-label="下载 Markdown"]][1]')
        answer.get_by_text(report, exact=True).wait_for()
        assert not desk.locator('[data-author="worker"]').count()
        assert draft.input_value()=="Bunny 草稿"
        with page.expect_download() as download:
            answer.get_by_role("button", name="下载 Markdown", exact=True).click()
        assert download.value.path().read_text(encoding="utf-8")==report
        answer.get_by_role("button", name="复制回答", exact=True).click()
        answer.get_by_text("已复制", exact=True).wait_for()
        answer.get_by_role("button", name="引用", exact=True).click()
        assert draft.input_value().strip()=="Bunny 草稿\n\n> "+report
        draft.fill("Bunny 草稿")
    check_report(1)
    page.mouse.move(1,1)
    page.wait_for_timeout(500)
    desk.screenshot(path=str(ROOT/".local/task.png"))
    task.evaluate("e=>e.scrollIntoView({block:'start'})")
    page.wait_for_timeout(450)
    desk.screenshot(path=str(ROOT/".local/task-summary.png"))
    task.get_by_label("执行步骤").wait_for()
    page.wait_for_timeout(350)
    desk.screenshot(path=str(ROOT/".local/task-expanded.png"))
    progress.click()
    task.get_by_label("执行步骤").wait_for(state="hidden")
    page.set_viewport_size({"width": 944, "height": 755})
    page.mouse.move(1,1)
    page.wait_for_timeout(350)
    assert desk.evaluate("d=>d.scrollWidth <= d.clientWidth")
    desk.screenshot(path=str(ROOT/".local/chat-compact.png"))
    assert "维护工作台，核对改动" in sample.read_text(encoding="utf8")
    modified=[t for t in worktrees.glob("bunny-*") if "维护工作台，验证改动" in (t/sample.relative_to(QA/"RoamBlocks")).read_text(encoding="utf8")]
    assert len(modified)==1 and tree_select.count()==0
    if os.environ.get("RB_ARCHIVE"):
        import sqlite3
        def state():
            with sqlite3.connect(DATA/"roamblocks/tasks.sqlite") as db:
                row=db.execute("SELECT data FROM book WHERE id=1").fetchone()
            book=json.loads(row[0])
            assert not book["turns"] and not any(m.get("task") and m["author"]!="owner" for m in book["messages"])
            return book["tasks"][0]
        current=state()
        room=current["delivery"]["room"]
        assert room["session"]==session and room["phase"]=="resting" and "after" not in room
        assert current["report"]==report
        assert any(step["text"]=="执行回报\n"+report for step in current["steps"])
        # Let the old idle deadline and the next 30-second sweep pass with no viewer.
        page.wait_for_timeout(155000)
        waiting=state()
        assert waiting["state"]=="review" and waiting["delivery"]["room"]==room
        assert modified[0].is_dir()
        print("unmerged task retained beyond idle deadline",flush=True)
        click("退回补证")
        desk.locator("textarea").fill("第二轮核验，改成核验改动。")
        click("请原执行者补证")
        running.wait_for()
        running.click()
        native.wait_for()
        assert native.get_attribute("data-coding-session")==session
        if os.environ.get("RB_REVOKE"):
            # Keep the viewer present when the reply loses its project grant.
            editor=native.get_by_role("textbox",name="消息",exact=True)
            editor.fill("保留本轮草稿")
            grant=path.read_bytes()
            task_binding=DATA/"roamblocks/task-sessions"/(session+".restore")
            assert not task_binding.exists()
            # Keep the project visible while revoking the engineering grant.
            revoked=json.loads(grant)
            assert revoked["bots"][0].pop("face")
            path.write_text(json.dumps(revoked))
            try:
                deadline=time.monotonic()+40
                while state()["state"]!="blocked":
                    assert time.monotonic()<deadline
                    page.wait_for_timeout(300)
            finally:
                path.write_bytes(grant)
            assert editor.text_content()=="保留本轮草稿"
            click("返回 Bunny")
            page.wait_for_timeout(35000)
            blocked=state()
            assert blocked["state"]=="blocked" and blocked["failed"]
            assert blocked["delivery"]["head"]==current["delivery"]["head"]
            assert blocked["delivery"]["room"]==room
            assert blocked["delivery"]["branch"]==current["delivery"]["branch"]
            assert modified[0].is_dir() and not task_binding.exists()
            print("lost authorization blocked delivery and preserved the session and checkout",flush=True)
            server.shutdown()
            server.server_close()
            return
        running.wait_for(state="detached")
        if native.count():
            click("返回 Bunny")
        desk.locator('section[data-state=review]').wait_for()
        check_report(2)
        again=state()
        assert again["round"]==2 and again["worker"]==current["worker"]
        assert not (DATA/"roamblocks/task-sessions"/(session+".restore")).exists()
        assert again["delivery"]["room"]==room
        assert [step["round"] for step in again["steps"] if current["report"] in step["text"]]==[1,2]
        assert again["delivery"]["branch"]==current["delivery"]["branch"]
        assert "维护工作台，核验改动" in (modified[0]/sample.relative_to(QA/"RoamBlocks")).read_text(encoding="utf8")
        assert not errors
        print("same private session and tree resumed without premature archive",flush=True)
        server.shutdown()
        server.server_close()
        return
    for tag in ["Bot · "+name,"项目 · RoamBlocks"]:
        desk.get_by_label("筛选任务").select_option(label=tag)
        assert task.count()==1
    page.reload()
    desk.locator('section[data-state=review]').wait_for()
    assert task.count()==1
    click(name)
    trees.get_by_text("界面修复",exact=True).wait_for()
    page.set_viewport_size({"width": 375, "height": 812})
    page.emulate_media(color_scheme="dark", reduced_motion="reduce")
    assert desk.evaluate("d=>d.scrollWidth<=d.clientWidth")
    desk.get_by_label("会话操作").click()
    desk.locator("details[open]").get_by_text("维护工作台，验证改动", exact=True).wait_for()
    desk.screenshot(path=str(shadow/"narrow-actions.png"))
    click("查看此 Bot 的任务")
    assert task.count()==1
    click("切换侧栏")
    click(name)
    click("管理工作树")
    desk.get_by_text("当前",exact=True).wait_for()
    panel = desk.get_by_role("region", name="项目工作树")
    assert panel.evaluate("el => el.scrollWidth <= el.clientWidth && el.getBoundingClientRect().right <= innerWidth")
    desk.screenshot(path=str(shadow/"narrow.png"))
    click("关闭工作树")
    click("切换侧栏")
    click("Bunny")
    draft.wait_for()
    assert not errors
    print("UI assignment, scoped write, diff, syntax, filters, reload passed",flush=True)
    server.shutdown()
    server.server_close()


def pilot_upgrade(page):
    # Replay the previous installation, including its own installer and bridge, in an empty Pi data directory.
    prior = "0.3.11"
    pilot = ROOT / ".local/rb-releases" / prior
    manifest = json.loads((pilot / "manifest.json").read_text(encoding="utf-8"))
    sources = {}
    for name in manifest["files"]:
        candidate = shadow / name
        sources[candidate] = candidate.read_bytes()
        candidate.write_bytes((pilot / name).read_bytes())
    release("stage")
    release("activate", prior, "--live")
    desk = page.locator("dialog[data-rb-home]")
    desk.wait_for()
    assert desk.get_attribute("data-rb-home") == prior
    draft = desk.get_by_role("textbox", name="给 Bunny 写消息")
    draft.fill("跨版本保留草稿")
    for candidate, contents in sources.items():
        candidate.write_bytes(contents)
    # The previous installer may restore the old main-chat monitor on failure.
    config = DATA / "roamblocks/github-loop/config.json"
    config.parent.mkdir(exist_ok=True)
    paused = json.dumps({"enabled": False, "botId": "fixture"})
    config.write_text(paused, encoding="utf-8")
    release("stage")
    candidate = status()["next"]
    for previous, target, action in [(prior, candidate, "升级到 "), (candidate, prior, "回退到 "), (prior, candidate, "升级到 ")]:
        desk.get_by_role("button", name="RoamBlocks " + previous).click()
        desk.get_by_role("button", name=action + target).click()
        desk.get_by_role("button", name="确认切换").click()
        page.locator(f'dialog[data-rb-home="{target}"]').wait_for(timeout=50000)
        check_switch(target)
        assert draft.input_value() == "跨版本保留草稿"
        assert desk.get_attribute("data-page-errors") == "0"
        assert config.read_text(encoding="utf-8") == paused
        print("pilot switch", previous, target, "and draft recovery passed", flush=True)
    if os.environ.get("RB_PILOT_FAILURE"):
        desk.get_by_role("button", name="RoamBlocks " + candidate).click()
        desk.get_by_role("button", name="回退到 " + prior).click()
        desk.get_by_role("button", name="确认切换").click()
        page.locator(f'dialog[data-rb-home="{prior}"]').wait_for(timeout=50000)
        check_switch(prior)
        page.close()
        run(STORE / prior / "scripts/release.mjs", "activate", candidate, "--data", DATA, "--live", fail=True)
        state = status()
        assert state["current"] == prior and state["last"]["automatic"] and state["problem"]
        assert config.read_text(encoding="utf-8") == paused
        print("old installer recovered with the legacy monitor still paused", flush=True)


def exercise(browser, port):
    login = re.search(r"http://127\.0\.0\.1:" + str(port) + r"/\S+", pi())
    assert login
    page = browser.new_page(viewport={"width": 1370, "height": 960}, permissions=["clipboard-write"])
    page.set_default_timeout(20000)
    errors = []
    page.on("pageerror", lambda _: errors.append(1))
    try:
        page.goto(login.group(), wait_until="domcontentloaded")
        page.wait_for_selector("html[data-rb-layout]", timeout=60000)
    except PlaywrightError:
        # Playwright call logs may contain the private sign-in URL.
        host_mounted = layout_mounted = None
        try:
            host_mounted = page.locator("#root [data-frame]").count() > 0
            layout_mounted = page.locator("html[data-rb-layout]").count() > 0
        except PlaywrightError:
            pass
        raise RuntimeError(
            f"v12 startup failed (host_mounted={host_mounted}, layout_mounted={layout_mounted}, "
            f"page_errors={len(errors)})"
        ) from None
    if os.environ.get("RB_TEST_BOT") == "pilot":
        pilot_upgrade(page)
        assert not errors
        return
    release("stage")
    version = status()["next"]
    manifest = json.loads((STORE / version / "manifest.json").read_text())
    if not any(name.endswith(".tsx") for name in manifest["files"]):
        # 0.3.17 起发布不再带页面（Issue #43）。界面回归改由 scripts/test-native.py 覆盖原生版，
        # 本脚本只核对仍带页面的旧版，页面控件、草稿和热更新都在那些版本里。
        raise SystemExit("staged release ships no page facet: run scripts/test-native.py for a native release")
    module = Path("plugins") / NAME / "dist"
    for asset in ("tone.js", "tone.d.ts", "tone.module.css", "THIRD_PARTY_LICENSES"):
        assert (STORE / version / module / asset).read_bytes() == (ROOT / module / asset).read_bytes()
    ready = STORE / version / module / "tone.js"
    original = ready.read_bytes()
    ready.write_bytes(original + b"// damage")
    release("activate", version, fail=True)
    assert status()["current"] == "v12"
    ready.write_bytes(original)
    print("rejected damaged candidate", flush=True)
    if LOOP or os.environ.get("RB_TEST_BOT") in ("1", "chat"):
        repo=QA.parent if LOOP else QA/"RoamBlocks"
        sample=repo/"plugins/roamblocks-home/create-bot.tsx"
        sample.parent.mkdir(parents=True)
        sample.write_bytes((ROOT/"plugins/roamblocks-home/create-bot.tsx").read_bytes())
        def git(*args):
            subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True, creationflags=NO_WINDOW)
        (repo/"scripts").mkdir()
        (repo/"scripts/guard.mjs").write_bytes((ROOT/"scripts/guard.mjs").read_bytes())
        git("init","-q","-b","main")
        if LOOP:
            loop.seed(repo)
            git("add","plugins","scripts","docs")
        else:
            git("add",".")
        git("-c","user.email=test@example.invalid","-c","user.name=Test","commit","-qm","base")
        server=ThreadingHTTPServer(("127.0.0.1",0),Model)
        if LOOP:
            git("update-ref","refs/remotes/origin/main","HEAD")
            server.loop=loop
        server.steered=False
        server.inputs=[]
        server.worker_inputs=[]
        threading.Thread(target=server.serve_forever,daemon=True).start()
        models=DATA/"models.json"
        models.write_text(models.read_text().replace("127.0.0.1:1/v1","127.0.0.1:"+str(server.server_port)+"/v1"))
        pi("apply")
        cfg=DATA/"roamblocks/config.json"
        cfg.write_text(json.dumps({**json.loads(cfg.read_text()),"project":str(repo)}))
    # Keep Chrome processing the apply while waiting for the CLI and its mounted-page receipt.
    release("activate", version, "--live")
    desk = page.locator("dialog[data-rb-home]")
    desk.wait_for()
    assert desk.get_attribute("data-rb-home") == version
    assert desk.get_attribute("data-page-errors") == "0"
    if LOOP:
        try:
            check_engineering(page, desk, sample, server, errors)
        finally:
            server.shutdown()
            server.server_close()
        return
    if os.environ.get("RB_TEST_BOT") in ("1", "chat"):
        check_engineering(page, desk, sample, server, errors)
        return
    check_first_paint(page, 1370, 960, "light")
    check_first_paint(page, 390, 844, "dark")
    check_home(page, desk)
    textbox = desk.locator("textarea")
    textbox.fill("未发送的草稿")
    assert status()["current"] == version
    print("live apply", version, flush=True)
    menu = desk.get_by_role("button", name="RoamBlocks " + version)
    menu.click()
    desk.get_by_role("button", name="回退到 v12").click()
    desk.get_by_role("button", name="确认切换").click()
    desk.wait_for(state="detached")
    check_switch("v12")
    release("activate", version, "--live")
    desk.wait_for()
    assert textbox.input_value() == "未发送的草稿"
    print("rollback and draft recovery passed", flush=True)
    # A private copy of the source makes a simulated patch. Only the test copy changes.
    patch = version.rsplit(".", 1)[0] + "." + str(int(version.split(".")[-1]) + 1)
    for name in ["release.ts", "plugin.json", "package.json"]:
        f = shadow / "plugins" / NAME / name
        f.write_text(f.read_text(encoding="utf-8").replace(version, patch), encoding="utf-8")
    release("stage")
    menu.click()
    desk.get_by_role("button", name="升级到 " + patch).click()
    desk.get_by_role("button", name="确认切换").click()
    page.locator(f'dialog[data-rb-home="{patch}"]').wait_for()
    page.locator("dialog[data-rb-home] header output").wait_for(state="hidden")
    check_switch(patch)
    assert textbox.input_value() == "未发送的草稿"
    assert not errors
    print("isolated upgrade click", patch, "errors", len(errors), flush=True)
    page.close()
    # The target itself can load, but with no mounted client it must lose the switch.
    release("rollback", version, "--live", fail=True)
    state = status()
    assert state["current"] == patch and state["last"]["automatic"] and state["problem"]
    print("unacknowledged switch reverted", flush=True)


if __name__ == "__main__":
    print(shadow.name, flush=True)
    test_port = init()
    if LOOP:
        scenario = runpy.run_path(str(Path(__file__).resolve().with_name("test-project-loop.py")))
        loop = scenario["ProjectLoop"](ROOT, shadow, QA)
        loop.prepare(run)
    try:
        with sync_playwright() as pw:
            chrome = pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_BIN",
                "C:/Program Files/Google/Chrome/Application/chrome.exe"), headless=True)
            try:
                exercise(chrome, test_port)
            finally:
                chrome.close()
    finally:
        pi("stop")
    print("browser checks completed:", os.environ.get("RB_TEST_BOT", "default"), flush=True)
