"""Run: python -B scripts/mio-windows-release.test.py"""
import importlib.util
from pathlib import Path
from types import SimpleNamespace
import tempfile
import unittest
from unittest.mock import patch
import zipfile

spec = importlib.util.spec_from_file_location("windows_release", Path(__file__).with_name("mio-windows-release.py"))
mio = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mio)


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="mio-dist-test-")
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name).resolve()

    def test_clean_detached_main_and_immutable_export(self):
        # Disconnected, synthetic Git origin: no real remote or credentials.
        repo, detached = self.root / "repo", self.root / "build"
        repo.mkdir()
        mio.git(repo, "init", "-b", "main")
        (repo / "checked.txt").write_bytes(b"approved\n")
        (repo / ".gitignore").write_text("ignored\n", encoding="utf-8")
        mio.git(repo, "add", ".")
        mio.git(repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                "-c", "core.hooksPath=.git/no-hooks", "commit", "-m", "fixture")
        commit = mio.git(repo, "rev-parse", "HEAD").decode().strip()
        mio.git(repo, "update-ref", "refs/remotes/origin/main", commit)
        mio.git(repo, "worktree", "add", "--detach", str(detached), commit)
        mio.clean_main(detached, commit, lambda: commit)
        with self.assertRaisesRegex(mio.ReleaseError, "远端 main"):
            mio.clean_main(detached, commit, lambda: "d" * 40)
        with self.assertRaisesRegex(mio.ReleaseError, "origin/main"):
            mio.clean_main(detached, "a" * 40, lambda: commit)
        with self.assertRaisesRegex(mio.ReleaseError, "worktree"):
            mio.clean_main(repo, commit, lambda: commit)
        mio.git(detached, "switch", "-c", "candidate")
        with self.assertRaisesRegex(mio.ReleaseError, "detached"):
            mio.clean_main(detached, commit, lambda: commit)
        mio.git(detached, "switch", "--detach", commit)
        for file in ("ignored", "untracked"):
            with self.subTest(file=file):
                (detached / file).touch()
                with self.assertRaisesRegex(mio.ReleaseError, "不干净"):
                    mio.clean_main(detached, commit, lambda: commit)
                (detached / file).unlink()
        (detached / "checked.txt").write_text("local change\n", encoding="utf-8")
        with self.assertRaisesRegex(mio.ReleaseError, "不干净"):
            mio.clean_main(detached, commit, lambda: commit)
        source = mio.export_source(detached, commit, self.root, ["checked.txt"])
        self.assertEqual([p.name for p in source.iterdir()], ["checked.txt"])
        self.assertEqual((source / "checked.txt").read_bytes(), b"approved\n")

    def test_copy_allowlist_and_links(self):
        src, dst = self.root / "src", self.root / "dst"
        src.mkdir()
        for file in ("en-US.pak", "en-US_ALT.pak", "debug.log", "credential.json"):
            (src / file).touch()
        mio.copy_assets(src, dst, mio.re.compile(r"[A-Za-z0-9_-]+\.pak"))
        self.assertEqual({p.name for p in dst.iterdir()}, {"en-US.pak", "en-US_ALT.pak"})
        link = src / "linked.pak"
        link.hardlink_to(src / "credential.json")
        with self.assertRaisesRegex(mio.ReleaseError, "普通文件"):
            mio.copy_file(link, dst / link.name)
        self.assertFalse((dst / link.name).exists())

    def test_zip_root_and_determinism(self):
        payload = self.root / "payload"
        expected = ["node/node.exe", "scripts/mio-desktop-launcher.mjs"]
        for name in reversed(expected):
            p = payload / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_bytes(b"fixture")
        first, second = self.root / "first.zip", self.root / "second.zip"
        mio.archive_payload(payload, first)
        mio.archive_payload(payload, second)
        self.assertEqual(mio.sha(first), mio.sha(second))
        with zipfile.ZipFile(first) as z:
            self.assertEqual(z.namelist(), expected)
            self.assertIsNone(z.testzip())
        with self.assertRaises(FileExistsError):
            mio.archive_payload(payload, first)

    def test_go_build_env_uses_only_checked_cache_overrides(self):
        modules, artifacts = self.root / "modules", self.root / "artifacts"
        modules.mkdir()
        artifacts.mkdir()
        untrusted = {
            "GOPATH": "ignored", "GOENV": "ignored", "GOFLAGS": "-mod=vendor", "GOPROXY": "ignored",
            "GOSUMDB": "ignored", "GOTOOLCHAIN": "auto", "GOWORK": "ignored", "GOEXPERIMENT": "ignored",
        }
        with patch.dict(mio.os.environ, dict(untrusted, GOMODCACHE=str(modules), GOCACHE=str(artifacts)), clear=True):
            env = mio.go_build_env(self.root)
            self.assertEqual(env["GOMODCACHE"], str(modules))
            self.assertEqual(env["GOCACHE"], str(artifacts))
            self.assertEqual({key: env[key] for key in ("GOENV", "GOFLAGS", "GOPROXY", "GOSUMDB", "GOVCS", "GOTOOLCHAIN", "GOWORK")},
                             {"GOENV": "off", "GOFLAGS": "-mod=readonly", "GOPROXY": "off", "GOSUMDB": "off",
                              "GOVCS": "*:off", "GOTOOLCHAIN": "local", "GOWORK": "off"})
            self.assertNotIn("GOPATH", env)
            self.assertNotIn("GOEXPERIMENT", env)
        with patch.dict(mio.os.environ, {"GOMODCACHE": str(modules)}, clear=True):
            expected = self.root / "go-cache"
            self.assertEqual(mio.go_build_env(self.root)["GOCACHE"], str(expected))
            self.assertTrue(expected.is_dir())

    def test_go_build_env_rejects_invalid_cache_directories(self):
        regular = self.root / "file"
        regular.touch()
        for invalid in (None, "modules", str(self.root / "missing"), str(regular)):
            supplied = {"GOMODCACHE": invalid} if invalid is not None else {}
            with self.subTest(cache=invalid), patch.dict(mio.os.environ, supplied, clear=True):
                with self.assertRaisesRegex(mio.ReleaseError, "GOMODCACHE"):
                    mio.go_build_env(self.root)
        with patch.dict(mio.os.environ, {"GOMODCACHE": str(self.root), "GOCACHE": str(regular)}, clear=True):
            with self.assertRaisesRegex(mio.ReleaseError, "GOCACHE"):
                mio.go_build_env(self.root)

    def test_increment(self):
        mio.check_next("1.0.0", None)
        mio.check_next("1.0.2", "1.0.1")
        for proposed, previous in (("1.0.1", None), ("1.0.0", "1.0.0"), ("1.0.3", "1.0.1"),
                                   ("1.1.0", "1.0.1"), ("1.00.1", "1.0.0"), ("1.0.1-dev", "1.0.0")):
            with self.subTest(proposed=proposed), self.assertRaises(mio.ReleaseError):
                mio.check_next(proposed, previous)

    def latest(self, name, version):
        d = self.root / name
        d.mkdir(parents=True)
        contents = str(version).encode()
        (d / "update.zip").write_bytes(contents)
        mio.write_json(d / "latest.json", {
            "commit": "c" * 40, "version": version, "notes": "synthetic fixture", "target": mio.TARGET,
            "sha256": mio.sha(d / "update.zip"), "size": len(contents), "signature": "fixture-only",
        })
        return d

    def test_manifest_schema_and_archive_digest(self):
        candidate = self.latest("candidate", "1.0.2")
        with patch.object(mio, "setup") as setup:
            self.assertEqual(mio.verify_latest("fake.exe", candidate)["version"], "1.0.2")
            self.assertEqual(setup.call_args.args[2], "verify")
            (candidate / "update.zip").write_bytes(b"1.0.3")
            with self.assertRaisesRegex(mio.ReleaseError, "摘要"):
                mio.verify_latest("fake.exe", candidate)
            (candidate / "extra.log").touch()
            with self.assertRaisesRegex(mio.ReleaseError, "只允许"):
                mio.verify_latest("fake.exe", candidate)
        with patch.object(mio, "setup", side_effect=mio.ReleaseError("签名错误")):
            (candidate / "extra.log").unlink()
            with self.assertRaisesRegex(mio.ReleaseError, "签名错误"):
                mio.verify_latest("fake.exe", candidate)

    @unittest.skipUnless(mio.os.name == "nt", "Windows directory rename")
    def test_promote_failure_then_retain_and_increment(self):
        channel = self.root / "channel"
        channel.mkdir()
        candidate, newer = self.latest("one", "1.0.0"), self.latest("two", "1.0.1")
        verifier = self.root / "verifier.exe"
        verifier.write_bytes(b"not executable")
        args = SimpleNamespace(source=candidate, channel=channel, verifier=verifier, verifier_sha256="0" * 64,
                               confirm_version="1.0.0")
        current = channel / "latest"
        with patch.object(mio, "setup"), patch.object(mio, "pe"), patch("builtins.print"):
            with self.assertRaisesRegex(mio.ReleaseError, "核验程序摘要"):
                mio.promote(args)
            self.assertFalse(current.exists())
            args.verifier_sha256 = mio.sha(verifier)
            args.confirm_version = "1.0.1"
            with self.assertRaisesRegex(mio.ReleaseError, "确认版本"):
                mio.promote(args)
            args.confirm_version = "1.0.0"
            mio.promote(args)
            self.assertEqual(mio.file_inventory(current), mio.file_inventory(candidate))
            args.source, args.confirm_version = newer, "1.0.1"
            original = mio.publish_new

            def reject_switch(stage, dest):
                if dest == current and stage.parent.name.startswith(".mio-promote-"):
                    raise OSError("fixture")
                original(stage, dest)

            with patch.object(mio, "publish_new", side_effect=reject_switch), self.assertRaises(OSError):
                mio.promote(args)
            self.assertEqual(mio.file_inventory(current), mio.file_inventory(candidate))
            saved = channel / "history/1.0.0"
            saved.mkdir()
            with self.assertRaisesRegex(mio.ReleaseError, "拒绝覆盖"):
                mio.promote(args)
            self.assertEqual(mio.file_inventory(current), mio.file_inventory(candidate))
            saved.rmdir()
            mio.promote(args)
            self.assertEqual(mio.file_inventory(saved), mio.file_inventory(candidate))
            self.assertEqual(mio.file_inventory(current), mio.file_inventory(newer))
            with self.assertRaisesRegex(mio.ReleaseError, "只递增末位"):
                mio.promote(args)
            self.assertEqual({p.name for p in channel.iterdir()}, {"latest", "history"})


if __name__ == "__main__":
    unittest.main(verbosity=2)
