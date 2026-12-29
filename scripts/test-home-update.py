"""Exercise a local Pi rollout in a disposable folder. No live Pi commands or shared sessions."""
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import tempfile
import time

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
NODE = ROOT / ".local/node26/node.exe"
PI = ROOT / ".local/roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"
shadow = Path(tempfile.mkdtemp(prefix="update-", dir=ROOT / ".local"))
QA = shadow / ".local/lab"
DATA = QA / "pi-roam"
RELEASE = shadow / "scripts/release.mjs"
STORE = QA / "rb-releases"
NAME = "roamblocks-home"


def run(*args, fail=False):
    p = subprocess.run([NODE, *args], cwd=ROOT, capture_output=True, timeout=100)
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
    for part in ["plugins/roamblocks-home", "plugins/roamblocks-home/dist", "scripts", "coordinator"]:
        (shadow / part).mkdir(parents=True)
        for f in (ROOT / part).iterdir():
            if f.is_file() and (part != "scripts" or f.name in ("release.mjs", "home-junction.cjs", "guard.mjs")):
                (shadow / part / f.name).write_bytes(f.read_bytes())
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


def check_home(page, desk):
    # The installed plugin must work without the Tone build directory or an external icon service.
    assert desk.get_attribute("data-placement") == "inline"
    assert desk.locator("aside").count() == 1
    assert desk.locator("[data-tone-input-root] .lucide-search").is_visible()
    assert desk.get_by_role("button", name="交办", exact=True).locator(".lucide-clipboard-list").is_visible()
    send = desk.get_by_role("button", name="发送", exact=True)
    assert send.is_disabled() and send.locator(".lucide-send").is_visible()
    search = desk.get_by_role("searchbox", name="查找 Bot")
    search.fill("无此联系人")
    desk.get_by_text("未找到 Bot", exact=True).wait_for()
    desk.get_by_role("button", name="清除", exact=True).click()
    assert search.input_value() == "" and search.evaluate("el => el === document.activeElement")
    page.set_viewport_size({"width": 390, "height": 844})
    toggle = desk.get_by_role("button", name="切换侧栏")
    toggle.press("Enter")
    search.wait_for()
    assert toggle.get_attribute("aria-expanded") == "true"
    page.keyboard.press("Escape")
    search.wait_for(state="hidden")
    page.set_viewport_size({"width": 1370, "height": 960})
    textbox = desk.get_by_role("textbox", name="给 Bunny 写消息")
    textbox.fill("输入法选词")
    textbox.dispatch_event("keydown", {"key": "Enter", "isComposing": True})
    textbox.press("Shift+Enter")
    assert textbox.input_value() == "输入法选词\n"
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

class Model(BaseHTTPRequestHandler):
    def log_message(self,*args):
        pass

    def do_POST(self):
        payload=json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        names=[t["function"]["name"] for t in payload.get("tools",[])]
        q=sum(m["role"]=="tool" for m in payload["messages"])
        worker="change" in names
        tool=worker and q<2
        if worker and not tool:
            time.sleep(6)
        delta={"role":"assistant","content":None if tool else ("已核对新建 Bot 职责字段。" if worker else "等待站长确认。")}
        if tool:
            args={"path":"plugins/roamblocks-home/create-bot.tsx"}
            if q:
                args.update(before="维护工作台，核对改动",after="维护工作台，验证改动")
            delta["tool_calls"]=[dict(index=0,id="call"+str(time.time_ns()),type="function",function=dict(name="change" if q else "read",arguments=json.dumps(args)))]
        block=dict(id="reply",object="chat.completion.chunk",created=int(time.time()),model="test",choices=[dict(index=0,delta=delta,finish_reason=None)])
        raw="data: "+json.dumps(block)+"\n\n"
        block["choices"]=[dict(index=0,delta={},finish_reason="tool_calls" if tool else "stop")]
        raw+="data: "+json.dumps(block)+"\n\ndata: [DONE]\n\n"
        self.send_response(200)
        self.send_header("Content-Type","text/event-stream")
        self.end_headers()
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
    desk.screenshot(path=str(ROOT/".local/create.png"))
    click("创建 Bot")
    desk.get_by_role("button",name="和"+name+"直聊").wait_for()
    desk.screenshot(path=str(ROOT/".local/created.png"))
    assert path.exists(), "registration failed"
    record=json.loads(path.read_text(encoding="utf-8"))["bots"][0]
    direct="和"+name+"直聊"
    desk.get_by_role("button",name=direct).wait_for()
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
    draft.fill("Bunny 草稿")
    before=page.url
    click(name)
    click(direct)
    frame=desk.locator('[data-rb-direct] [data-coding-session="'+record['id']+'"]')
    frame.wait_for()
    assert page.url == before and not draft.count()
    tx=frame.get_by_role("textbox",name="消息",exact=True)
    trees=desk.get_by_role("button",name="管理工作树")
    trees.get_by_text("默认工作树",exact=True).wait_for()
    assert len(list(QA.glob("bunny-*")))==1
    tx.fill("私聊隔离测试")
    tx.press("Enter")
    frame.get_by_text("等待站长确认。",exact=True).first.wait_for()
    click("管理工作树")
    desk.get_by_text("当前",exact=True).wait_for()
    desk.get_by_label("工作树名称").fill("界面修复")
    click("新建并切换")
    trees.get_by_text("界面修复",exact=True).wait_for()
    assert len(list(QA.glob("bunny-*")))==2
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
    click("打开项目 RoamBlocks")
    page.locator('[data-coding-project="'+record["projects"][0]["id"]+'"]').wait_for()
    assert not errors
    print("private chat and project verified",flush=True)
    page.get_by_role("button",name="返回 Bunny").click()
    click("交办")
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
    task.locator("button").first.click()
    desk.get_by_text(re.compile("esbuild tsx")).first.wait_for()
    page.wait_for_timeout(420)
    desk.locator('section[data-state=review]').wait_for()
    desk.get_by_text(re.compile("任务分支已提交")).first.wait_for()
    page.wait_for_timeout(500)
    desk.screenshot(path=str(ROOT/".local/task.png"))
    task.evaluate("e=>e.scrollIntoView({block:'start'})")
    page.wait_for_timeout(450)
    desk.screenshot(path=str(ROOT/".local/task-summary.png"))
    assert "维护工作台，核对改动" in sample.read_text(encoding="utf8")
    modified=[t for t in QA.glob("bunny-*") if "维护工作台，验证改动" in (t/sample.relative_to(QA/"RoamBlocks")).read_text(encoding="utf8")]
    assert len(modified)==1 and tree_select.count()==0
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
    pilot = ROOT / ".local/rb-releases/0.4.0"
    manifest = json.loads((pilot / "manifest.json").read_text(encoding="utf-8"))
    sources = {}
    for name in manifest["files"]:
        candidate = shadow / name
        sources[candidate] = candidate.read_bytes()
        candidate.write_bytes((pilot / name).read_bytes())
    release("stage")
    release("activate", "0.4.0", "--live")
    desk = page.locator("dialog[data-rb-home]")
    desk.wait_for()
    assert desk.get_attribute("data-rb-home") == "0.4.0"
    draft = desk.get_by_role("textbox", name="给 Bunny 写消息")
    draft.fill("跨版本保留草稿")
    for candidate, contents in sources.items():
        candidate.write_bytes(contents)
    release("stage")
    candidate = status()["next"]
    for previous, target, action in [("0.4.0", candidate, "升级到 "), (candidate, "0.4.0", "回退到 "), ("0.4.0", candidate, "升级到 ")]:
        desk.get_by_role("button", name="RoamBlocks " + previous).click()
        desk.get_by_role("button", name=action + target).click()
        desk.get_by_role("button", name="确认切换").click()
        page.locator(f'dialog[data-rb-home="{target}"]').wait_for(timeout=50000)
        check_switch(target)
        assert draft.input_value() == "跨版本保留草稿"
        assert desk.get_attribute("data-page-errors") == "0"
        print("pilot switch", previous, target, "and draft recovery passed", flush=True)


def exercise(browser, port):
    login = re.search(r"http://127\.0\.0\.1:" + str(port) + r"/\S+", pi())
    assert login
    page = browser.new_page(viewport={"width": 1370, "height": 960})
    page.set_default_timeout(20000)
    errors = []
    page.on("pageerror", lambda _: errors.append(1))
    page.goto(login.group(), wait_until="domcontentloaded")
    page.wait_for_selector("html[data-rb-layout]")
    if os.environ.get("RB_TEST_BOT") == "pilot":
        pilot_upgrade(page)
        assert not errors
        return
    release("stage")
    version = status()["next"]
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
    if os.environ.get("RB_TEST_BOT") == "1":
        repo=QA/"RoamBlocks"
        sample=repo/"plugins/roamblocks-home/create-bot.tsx"
        sample.parent.mkdir(parents=True)
        sample.write_bytes((ROOT/"plugins/roamblocks-home/create-bot.tsx").read_bytes())
        def git(*args):
            subprocess.run(["git","-C",repo,*args],check=True,capture_output=True)
        (repo/"scripts").mkdir()
        (repo/"scripts/guard.mjs").write_bytes((ROOT/"scripts/guard.mjs").read_bytes())
        git("init","-q","-b","main")
        git("add",".")
        git("-c","user.email=test@example.invalid","-c","user.name=Test","commit","-qm","base")
        server=ThreadingHTTPServer(("127.0.0.1",0),Model)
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
    if os.environ.get("RB_TEST_BOT") == "1":
        check_engineering(page, desk, sample, server, errors)
        return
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
