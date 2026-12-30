"""Windows test entry point. Use pythonw.exe so the launcher itself has no console."""
import ctypes as c
from ctypes import wintypes as w
from contextlib import ExitStack
import msvcrt
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import uuid


SCRIPT = Path(__file__).resolve()
ROOT = SCRIPT.parents[1]
NODE = ROOT / ".local/node26/node.exe"
PREFIX = "RoamBlocksTest_"
TIMEOUT = 124
BLOCKED = 125

# Windows SDK 10.0.26100.0, um/WinUser.h, processthreadsapi.h, winnt.h and jobapi2.h.
# subprocess.STARTUPINFO does not expose lpDesktop. Keep the Win32 calls here.
KERNEL = c.WinDLL("kernel32", use_last_error=True)
USER = c.WinDLL("user32", use_last_error=True)
HANDLE, DWORD, BOOL, STRING, PTR = w.HANDLE, w.DWORD, w.BOOL, w.LPCWSTR, c.c_void_p


def api(dll, name, result, *params):
    function = getattr(dll, name)
    function.restype, function.argtypes = result, params
    return function


def checked(value):
    if not value:
        raise c.WinError(c.get_last_error())
    return value


class Startup(c.Structure):
    _fields_ = [
        ("size", DWORD), ("reserved", STRING), ("desktop", STRING), ("title", STRING),
        ("geometry", DWORD * 7), ("flags", DWORD), ("show", w.WORD),
        ("length", w.WORD), ("reserved2", PTR), ("streams", HANDLE * 3),
    ]


class Process(c.Structure):
    _fields_ = [("process", HANDLE), ("thread", HANDLE), ("pid", DWORD), ("tid", DWORD)]


class Limits(c.Structure):
    # JOBOBJECT_EXTENDED_LIMIT_INFORMATION on 64-bit Windows. Only LimitFlags is set.
    _fields_ = [("times", c.c_int64 * 2), ("flags", DWORD), ("unused", c.c_byte * 124)]


class Accounting(c.Structure):
    _fields_ = [("times", c.c_int64 * 4), ("faults", DWORD), ("total", DWORD),
                ("active", DWORD), ("terminated", DWORD)]


close = api(KERNEL, "CloseHandle", BOOL, HANDLE)
close_desktop = api(USER, "CloseDesktop", BOOL, HANDLE)
set_job = api(KERNEL, "SetInformationJobObject", BOOL, HANDLE, c.c_int, PTR, DWORD)
query_job = api(KERNEL, "QueryInformationJobObject", BOOL, HANDLE, c.c_int, PTR, DWORD, PTR)
wait = api(KERNEL, "WaitForSingleObject", DWORD, HANDLE, DWORD)


def name(handle):
    buffer = c.create_unicode_buffer(256)
    info = api(USER, "GetUserObjectInformationW", BOOL, HANDLE, c.c_int, PTR, DWORD, PTR)
    checked(info(checked(handle), 2, buffer, c.sizeof(buffer), None))  # UOI_NAME
    return buffer.value


def current_desktop():
    tid = api(KERNEL, "GetCurrentThreadId", DWORD)()
    return name(api(USER, "GetThreadDesktop", HANDLE, DWORD)(tid))


def check_inactive(desktop):
    active = checked(api(USER, "OpenInputDesktop", HANDLE, DWORD, BOOL, DWORD)(0, False, 1))
    try:
        if name(active).casefold() == desktop.casefold():
            raise RuntimeError("Test desktop is active")
    finally:
        checked(close_desktop(active))


def in_test_desktop():
    desktop = current_desktop()
    if not desktop.startswith(PREFIX):
        return False
    check_inactive(desktop)
    # The calling tool can have its own job. Query the one paired with this desktop explicitly.
    job = checked(api(KERNEL, "OpenJobObjectW", HANDLE, DWORD, BOOL, STRING)(4, False, desktop + "_job"))
    try:
        member, flags = BOOL(), DWORD()
        process = api(KERNEL, "GetCurrentProcess", HANDLE)()
        checked(api(KERNEL, "IsProcessInJob", BOOL, HANDLE, HANDLE, PTR)(process, job, c.byref(member)))
        checked(query_job(job, 4, c.byref(flags), c.sizeof(flags), None))
        if not member.value or not flags.value & 0x40 or api(KERNEL, "GetConsoleWindow", HANDLE)():
            raise RuntimeError("Missing desktop restriction or unexpected console")
    finally:
        close(job)
    return True


def start(command, desktop, job, timeout, stdout, stderr):
    # Assign the suspended process before any code can create windows or children.
    startup = Startup(size=c.sizeof(Startup), desktop=desktop, show=subprocess.SW_HIDE,
                      flags=subprocess.STARTF_USESHOWWINDOW | subprocess.STARTF_USESTDHANDLES)
    child = Process()
    create = api(KERNEL, "CreateProcessW", BOOL, STRING, w.LPWSTR, PTR, PTR, BOOL, DWORD,
                 PTR, STRING, PTR, PTR)
    command_line = c.create_unicode_buffer(subprocess.list2cmdline(command))
    with ExitStack() as streams:
        null_in = streams.enter_context(open(os.devnull, "rb"))
        null_out = streams.enter_context(open(os.devnull, "wb"))
        for index, stream in enumerate((null_in, stdout or null_out, stderr or null_out)):
            fd = os.dup(stream.fileno())
            streams.callback(os.close, fd)
            os.set_inheritable(fd, True)
            startup.streams[index] = msvcrt.get_osfhandle(fd)
        checked(create(str(command[0]), command_line, None, None, True,
                       subprocess.CREATE_NO_WINDOW | 4, None, None, c.byref(startup), c.byref(child)))
    try:
        try:
            checked(api(KERNEL, "AssignProcessToJobObject", BOOL, HANDLE, HANDLE)(job, child.process))
        except OSError:
            checked(api(KERNEL, "TerminateProcess", BOOL, HANDLE, DWORD)(child.process, BLOCKED))
            raise
        if api(KERNEL, "ResumeThread", DWORD, HANDLE)(child.thread) != 1:
            raise RuntimeError("Could not resume the isolated process")
        result = wait(child.process, timeout)
        if result == 258:
            return TIMEOUT
        code = DWORD()
        if result != 0:
            raise c.WinError(c.get_last_error())
        checked(api(KERNEL, "GetExitCodeProcess", BOOL, HANDLE, PTR)(child.process, c.byref(code)))
        return code.value
    finally:
        close(child.thread)
        close(child.process)


def cleanup(job):
    checked(api(KERNEL, "TerminateJobObject", BOOL, HANDLE, DWORD)(job, TIMEOUT))
    counts = Accounting()
    deadline = time.monotonic() + 3
    while True:
        checked(query_job(job, 1, c.byref(counts), c.sizeof(counts), None))
        if not counts.active:
            return
        if time.monotonic() >= deadline:
            raise RuntimeError("Test processes still running")
        time.sleep(0.025)


def isolated(command, node, timeout, stdout, stderr):
    # A test can run the candidate checks again. Verify the inherited job instead of nesting jobs.
    if in_test_desktop():
        try:
            return subprocess.run(command, stdin=subprocess.DEVNULL, stdout=stdout, stderr=stderr,
                                  creationflags=subprocess.CREATE_NO_WINDOW, timeout=timeout / 1000).returncode
        except subprocess.TimeoutExpired:
            return TIMEOUT
    if c.sizeof(Limits) != 144 or c.sizeof(HANDLE) != 8:
        raise RuntimeError("64-bit Python is required")
    desktop = PREFIX + uuid.uuid4().hex
    station = name(api(USER, "GetProcessWindowStation", HANDLE)())
    create = api(USER, "CreateDesktopW", HANDLE, STRING, STRING, PTR, DWORD, DWORD, PTR)
    with ExitStack() as resources:
        handle = checked(create(desktop, None, None, 0, 0xC3, None))
        resources.callback(lambda: checked(close_desktop(handle)))
        check_inactive(desktop)
        job = checked(api(KERNEL, "CreateJobObjectW", HANDLE, PTR, STRING)(None, desktop + "_job"))
        resources.callback(close, job)
        limits = Limits(flags=0x2000)  # JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
        ui = DWORD(0x40)  # JOB_OBJECT_UILIMIT_DESKTOP
        checked(set_job(job, 9, c.byref(limits), c.sizeof(limits)))
        checked(set_job(job, 4, c.byref(ui), c.sizeof(ui)))
        resources.callback(cleanup, job)
        target = station + "\\" + desktop
        # Exercise the actual Node -> Python inheritance path before running any test or build.
        probe = """const child = require('node:child_process').spawnSync(
            process.argv[1], process.argv.slice(2), { windowsHide: true, stdio: 'ignore', timeout: 8000 });
            process.exit(child.status === 0 ? 0 : 1);"""
        verify = [node, "-e", probe, sys.executable, "-I", "-S", SCRIPT, "--verify", desktop]
        if start(verify, target, job, 12000, None, None) != 0:
            raise RuntimeError("Could not verify the test desktop and its child processes")
        check_inactive(desktop)
        return start(command, target, job, timeout, stdout, stderr)


def test_command(args):
    os.chdir(ROOT)
    if args[:1] == ["node"]:
        return [NODE, "scripts/test-node.mjs", *args[1:]]
    if args == ["browser"]:
        return [Path(sys.executable).with_name("python.exe"), "-I", "-X", "utf8", "scripts/test-home-update.py"]
    if args == ["page"]:
        os.chdir(ROOT / "plugins/roamblocks-home")
        return [NODE, "--import", "@earendil-works/pi-roam/v1/testing/page", "--test", "--test-timeout=120000",
                "--test-force-exit", "channel-page.test.tsx", "navigation-page.test.tsx"]
    if len(args) == 2 and args[0] == "starter" and args[1] in ("test", "test:page", "check"):
        os.chdir(ROOT / "plugins/roamblocks-starter")
        npm = NODE.parent / "node_modules/npm/bin/npm-cli.js"
        return [NODE, npm, "--offline", "--no-update-notifier", "run", args[1]]
    raise SystemExit("Usage: test-windows.pyw node [files] | browser | page | starter [test|test:page|check]")


def main(args):
    if args[:1] == ["--verify"]:
        return 0 if in_test_desktop() and current_desktop() == args[1] else BLOCKED
    if args[:1] == ["--step"]:
        # Trusted caller supplies the exact executables and a restricted environment. Do not log it.
        _, timeout, node, exe, *params = args
        if not all(Path(path).is_absolute() and Path(path).suffix.lower() == ".exe" for path in (node, exe)):
            return BLOCKED
        return isolated([exe, *params], node, int(timeout), sys.stdout, sys.stderr)
    os.environ["PATH"] = str(NODE.parent) + os.pathsep + os.environ["PATH"]
    command = test_command(args)
    with tempfile.NamedTemporaryFile(dir=ROOT / ".local", prefix="test-", suffix=".log", delete=False) as log:
        if sys.stdout is not None:
            print(log.name, flush=True)
        try:
            timeout = 180_000 if args[0] == "page" or args == ["starter", "test:page"] else 900_000
            code = isolated(command, NODE, timeout, log, log)
        except (OSError, RuntimeError) as error:
            log.write(f"Test launch blocked: {error}\n".encode())
            code = BLOCKED
        log.write(f"\nexit={code}\n".encode())
        return code


if __name__ == "__main__":
    try:
        raise SystemExit(main(sys.argv[1:]))
    except (OSError, RuntimeError, ValueError) as error:
        if sys.stderr is not None:
            print(f"Test launch blocked: {error}", file=sys.stderr)
        raise SystemExit(BLOCKED)
