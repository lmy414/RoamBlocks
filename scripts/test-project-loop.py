"""Browser scenario for RB_TEST_BOT=loop python scripts/test-home-update.py.

The parent supplies a disposable Pi, its local model endpoint and an uninstalled
release copy. Only the copy's GitHub transport reads synthetic repository data.
"""
import json
import re
import sqlite3
import subprocess
import time
from contextlib import closing
from pathlib import Path


DOCUMENT = "docs/任务工作树.md"
CHAT = "隔离验证主对话"
DRAFT = "未发送草稿"
PRIVATE = "PRIVATE_SIMULATED_TEXT"
REPORT = "已校对任务工作树说明。"
ORDER = f"交办 #206\n目标：修正任务说明\n验收：说明与实际操作一致\n文件：{DOCUMENT}"

UNSAFE_SCREENSHOT = re.compile(
    r"https?://|[a-z]:[\\/]|\.local\b|[a-f0-9]{8}-[a-f0-9-]{27}|bearer\s|sign-in|token="
    # Match absolute paths at a token boundary while allowing owner/repo and spaced separators.
    r"|(?<![a-z0-9_.-])/(?=\S)"
    # Also catch common roots immediately following a label without a separator.
    r"|/(?:users|home|root|usr|var|etc|tmp|opt|mnt|media|volumes|private|srv)(?=/|\b)",
    re.IGNORECASE,
)

# No transport fallback. Local Git still sees the actual worktrees and tracking ref.
OFFLINE = r'''export function network(paths) {
    const git = async (args) => {
        active(paths);
        if (!["worktree list --porcelain", "rev-parse refs/remotes/origin/main"].includes(args.join(" ")))
            throw Error("Unsupported fixture operation");
        return execute(paths.project, "git", args);
    };
    const sync = async () => (await git(["rev-parse", "refs/remotes/origin/main"])).trim();
    const api = async (path) => {
        active(paths);
        const issues = json(join(paths.project, "simulated.json"));
        if (path.startsWith("issues?")) return issues;
        if (path === "issues/206") return issues.find(row => row.number === 206);
        if (path.startsWith("branches?")) return [{name: "main", commit: {sha: await sync()}}];
        if (path.startsWith("actions/runs?")) return {workflow_runs: []};
        if (/^(pulls|issues\/comments|pulls\/comments)\?/.test(path)) return [];
        throw Error("Unsupported fixture endpoint");
    };
    return {api, git, sync, gh: async () => { throw Error("External transport disabled"); }};
}'''


def tool(name, **args):
    call = dict(name=name, arguments=json.dumps(args, ensure_ascii=False))
    return dict(role="assistant", content=None, tool_calls=[dict(
        index=0, id=f"call{time.time_ns()}", type="function", function=call)])


def wait(page, predicate, description, timeout=55):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if predicate():
            return
        page.wait_for_timeout(500)
    raise RuntimeError("Timed out waiting for " + description)


class ProjectLoop:
    def __init__(self, root, shadow, qa):
        self.root = root
        self.shadow = shadow
        self.qa = qa
        self.repo = qa.parent
        self.home = qa / "pi-roam/roamblocks"
        self.issues = self.repo / "simulated.json"
        self.batches = []
        self.chat_calls = 0
        self.dispatch_calls = 0
        self.dispatch_result = False
        self.leak = False

    def prepare(self, run):
        module = self.shadow / "github-loop/local.mjs"
        if (self.shadow.resolve().parent != self.root / ".local" or
                self.qa != self.shadow / ".local/.local" or module.resolve() != module or
                (self.repo / ".git").exists() or not (self.qa / "fixture").is_dir()):
            raise RuntimeError("Expected a fresh shadow installation")
        source = module.read_text(encoding="utf-8")
        start = source.index("export function network(")
        end = source.index("\n}", start) + 2
        module.write_text(source[:start] + OFFLINE + source[end:], encoding="utf-8")
        self.issues.write_text("[]", encoding="utf-8")
        run("-e", 'require("node:fs").symlinkSync(process.argv[1],process.argv[2],"junction")',
            self.root / ".local/node26", self.qa / "node26")

    def seed(self, repo):
        assert repo == self.repo
        (repo / "docs").mkdir()
        (repo / DOCUMENT).write_text("等待校对", encoding="utf-8")

    def reply(self, payload):
        messages = payload["messages"]
        content = json.dumps(messages, ensure_ascii=False)
        names = {t["function"]["name"] for t in payload.get("tools", [])}
        results = [m for m in messages if m["role"] == "tool"]
        batches = re.findall(r"inbox ([a-f0-9-]{36})", content)
        if batches:
            self.batches.append(batches[-1])
            if CHAT in content or DRAFT in content:
                self.leak = True
            return dict(role="assistant", content="等待范围确认。")
        if "rb_change" in names:
            assert names == {"rb_change", "rb_list", "rb_read"}
            if not results:
                return tool("rb_read", path=DOCUMENT)
            if len(results) == 1:
                return tool("rb_change", path=DOCUMENT, before="等待校对", after="校对完成")
            return dict(role="assistant", content=REPORT)
        if CHAT in content or "交办 #206" in content:
            self.chat_calls += 1
            if any(value in content for value in [PRIVATE, DRAFT, REPORT, *self.batches]):
                self.leak = True
            if "交办 #206" in content and "rb_dispatch" in names:
                if not results:
                    self.dispatch_calls += 1
                    return tool("rb_dispatch")
                self.dispatch_result = True
                return dict(role="assistant", content="请在任务中查看进度。")
        return dict(role="assistant", content="等待站长确认。")

    def book(self):
        uri = (self.home / "tasks.sqlite").as_uri() + "?mode=ro"
        with closing(sqlite3.connect(uri, uri=True)) as db:
            return json.loads(db.execute("SELECT data FROM book WHERE id=1").fetchone()[0])

    def panel(self, page, desk, hidden):
        desk.locator('summary[aria-label="会话操作"]').click()
        desk.get_by_role("button", name="运行记录", exact=True).click()
        panel = desk.locator('dialog[aria-label="运行记录"]')
        panel.get_by_text("GitHub", exact=True).wait_for()
        panel.get_by_text("待决策", exact=True).first.wait_for()
        wait(page, lambda: "206" in panel.inner_text() and "待决策 1" in panel.inner_text(), "held issue in panel")
        page.mouse.move(2, 2)
        for mode in ("channel", "mobile"):
            if mode == "mobile":
                panel.get_by_role("button", name="待决策", exact=True).click()
                page.set_viewport_size({"width": 390, "height": 844})
                page.wait_for_timeout(600)
                assert panel.evaluate("e => e.scrollWidth <= e.clientWidth + 1")
            # Capture the synthetic panel only, never the address bar, composer or workspace sidebar.
            text = panel.inner_text()
            if any(value in text for value in hidden) or UNSAFE_SCREENSHOT.search(text):
                raise RuntimeError("Unsafe content in fixture panel, screenshot skipped")
            panel.screenshot(path=str(self.root / f".local/isolated-{mode}.png"), animations="disabled")
        page.keyboard.press("Escape")
        panel.wait_for(state="detached")
        page.set_viewport_size({"width": 1440, "height": 910})

    def check(self, page, desk, record, errors):
        version = desk.get_attribute("data-rb-home")
        cli = self.qa / "rb-releases" / version / "github-loop/cli.mjs"
        if not cli.is_file() or not cli.resolve().is_relative_to(self.qa / "rb-releases"):
            raise RuntimeError("Expected the isolated release CLI")
        project = record["projects"][0]

        def invoke(*args, decision=None):
            data = None if decision is None else json.dumps(decision).encode()
            result = subprocess.run(
                [self.root / ".local/node26/node.exe", cli, *args], cwd=self.repo,
                input=data, capture_output=True, timeout=25,
                creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
            )
            if result.returncode:
                raise RuntimeError("Isolated CLI failed during " + args[0])
            return json.loads(result.stdout)

        invoke("enable", record["id"], project["id"])
        try:
            desk.get_by_role("button", name="RoamBlocks 工程 Bot", exact=True).click()
            direct = desk.locator('[data-rb-direct]')
            editor = direct.get_by_role("textbox", name="消息", exact=True)
            editor.wait_for()
            page.wait_for_timeout(1800)
            editor.fill(CHAT)
            editor.press("Enter")
            direct.get_by_text("等待站长确认。", exact=True).first.wait_for()
            editor.fill(DRAFT)
            wait(page, lambda: invoke("status").get("lastPoll"), "baseline poll")
            baseline = invoke("status")
            assert not baseline["pending"] and not self.batches and self.chat_calls == 1
            before = self.book()
            assert not before["tasks"]
            stamp = "2026-11-19T06:00:00Z"
            issue = dict(number=206, id=2206, title="核对帮助文档", body=PRIVATE, state="open",
                         updated_at=stamp, created_at=stamp)
            self.issues.write_text(json.dumps([issue]), encoding="utf-8")
            print("Waiting for the next native 60-second GitHub poll", flush=True)
            wait(page, lambda: self.batches, "listener notification", 110)
            wait(page, lambda: any(row["sent"] for row in invoke("status")["pending"]), "listener acknowledgement")
            # lastPoll records completion, so allow a few seconds of variation in processing time.
            assert invoke("status")["lastPoll"] - baseline["lastPoll"] >= 55_000
            assert len(self.batches) == 1 and self.chat_calls == 1 and not self.leak
            listener = json.loads((self.home / "github-loop/listener.json").read_text(encoding="utf-8"))
            assert listener["session"] != record["id"] and listener["projectId"] == project["id"]
            batch = self.batches[0]
            hidden = [PRIVATE, record["id"], listener["session"], project["id"], batch, str(self.root)]
            assert editor.text_content() == DRAFT
            assert not any(value in direct.inner_text() for value in [issue["title"], *hidden])
            rows = invoke("inbox", batch)
            assert len(rows) == 1 and rows[0]["event"]["number"] == 206 and not rows[0].get("decision")
            invoke("decide", batch, str(rows[0]["key"]), decision={"action": "hold", "note": "等待范围确认"})
            assert invoke("inbox", batch)[0]["decision"]["action"] == "hold"
            assert not invoke("status")["pending"]
            self.panel(page, desk, hidden)
            assert not self.book()["tasks"] and editor.text_content() == DRAFT
            editor.fill(ORDER)
            editor.press("Enter")
            wait(page, lambda: self.dispatch_result, "dispatch tool result")
            assert self.dispatch_calls == 1
            wait(page, lambda: self.book()["tasks"], "assignment")
            wait(page, lambda: self.book()["tasks"][0]["state"] in ("blocked", "review"), "native execution", 90)
            task, = self.book()["tasks"]
            delivery = task["delivery"]
            room = delivery["room"]
            assert task["state"] == "review" and delivery["issues"] == [206] and delivery["automation"]
            assert room["session"] not in (record["id"], listener["session"])
            assert room["phase"] == "resting" and "after" not in room and delivery["head"]
            assert task["report"] == REPORT and any(s["text"] == "执行回报\n" + REPORT for s in task["steps"])
            assert (self.repo / DOCUMENT).read_text(encoding="utf-8") == "等待校对"
        finally:
            # Leave the coordinator and its cleanup sweeps running, without starting publication or review.
            invoke("pause")

        print("Native result recorded. Checking retention past the old idle deadline", flush=True)
        page.wait_for_timeout(155000)
        book = self.book()
        retained, = book["tasks"]
        assert retained["id"] == task["id"] and retained["state"] == "review"
        assert retained["delivery"] == delivery and not delivery.get("released")
        binding = json.loads((self.home / "task-sessions" / (room["session"] + ".json")).read_text(encoding="utf-8"))
        tree = Path(binding["folder"]).resolve()
        assert tree.parent == self.repo / ".local/worktrees" and tree.name.startswith("bunny-") and binding["task"] == task["id"]
        assert (tree / DOCUMENT).read_text(encoding="utf-8") == "校对完成"
        assert book["messages"] == before["messages"] and book["turns"] == before["turns"]
        assert not self.leak and not any(value in direct.inner_text() for value in [REPORT, *hidden])
        assert not errors and desk.get_attribute("data-page-errors") == "0"
        print("Main chat, private listener, hold, dispatch, task report and retained checkout verified", flush=True)
