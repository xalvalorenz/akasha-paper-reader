#!/usr/bin/env python3
"""python3 tests/offline.py [chromium] [webkit] (setup in tests/e2e.md).
Optional comparison: --baseline-140 /path/to/extracted/1.4.0/AkashaSource

Exercise the real UI, embedded PDF.js and Go library. Intercept the account
API *before* it reaches Go. No OAuth, external API or native Keychain is used.
"""
import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright
from e2e import ROOT, fake_pdf


TIMEOUT = 90_000  # A cold launch can include PDF.js worker startup and a full reindex.
DENIED = "钥匙串未获授权，已停止。本机阅读可用。"
CANCELLED = "已取消钥匙串访问，本机阅读可用。"
SENTINEL = b"SYNTHETIC VAULT PLACEHOLDER"
PROFILE = dict(active="mock", accounts=[dict(id="mock", label="离线模拟用户", signedIn=True, authorized=True)],
               models=[dict(id="offline", label="模拟目录")])
LOCAL = {"init", "load", "import", "settings", "note", "source", "references", "math-index"}
# Aggregate of all 319 regular files under the published AkashaSource folder.
BASELINE_SHA = "d1428aae7b179156c5fdaf4f48c6dcbeed2e420806ce941e99008fd283daa94a"


def baseline_root(value):
    root = Path(value)
    if not root.is_dir() or root.is_symlink():
        raise argparse.ArgumentTypeError("Expected an extracted AkashaSource 1.4.0 directory")
    digest = hashlib.sha256()
    for path in sorted(root.rglob("*")):
        if path.is_symlink():
            raise argparse.ArgumentTypeError("Use an unmodified 1.4.0 source tree without links")
        if path.is_dir() or path.name == ".DS_Store":
            continue
        if not path.is_file():
            raise argparse.ArgumentTypeError("Expected regular files only")
        digest.update(path.relative_to(root).as_posix().encode() + b"\0" + hashlib.sha256(path.read_bytes()).digest())
    if digest.hexdigest() != BASELINE_SHA:
        raise argparse.ArgumentTypeError("Expected a fresh, complete AkashaSource tree from Akasha-Source-1.4.0.zip")
    return root.resolve()


class Guard:
    def __init__(self, origin, baseline):
        self.origin = origin
        self.baseline = baseline
        self.errors = []
        self.calls = []
        self.local = []
        self.reply = DENIED
        self.pending = None

    def intercept(self, route):
        dest = urlsplit(route.request.url)
        if dest.scheme in {"blob", "data"}:
            return route.continue_()
        if dest.scheme != "http" or dest.netloc != self.origin:
            self.errors.append("non-local request")
            return route.abort()
        if dest.path != "/api":
            return route.continue_()
        data = route.request.post_data_json
        action = data["action"]
        if action in LOCAL:
            self.local.append(action)
            return route.continue_()
        self.calls.append(action)
        if action not in ("account-status", "account-login") or set(data) - {"action", "withModels", "profile"}:
            self.errors.append("unexpected action or material")
            return route.abort()
        expected = None if self.baseline else self.reply != "local"
        if action == "account-status" and data.get("withModels") is not expected:
            self.errors.append("unexpected model query mode")
        if self.reply == "hold":
            self.pending = route
            return
        if self.reply == "success":
            return route.fulfill(json=PROFILE)
        if self.reply == "local":
            return route.fulfill(json={k: PROFILE[k] for k in ("active", "accounts")})
        return route.fulfill(status=400, json={"error": self.reply})

    def check(self, page, *expected):
        # Observe delayed activity, including multiple old 250 ms timer intervals.
        page.wait_for_timeout(850)
        assert not self.errors, self.errors
        assert self.calls == list(expected), self.calls


@contextmanager
def session(binary, browser, root, baseline=False):
    env = dict(os.environ, HOME=str(root), XDG_CONFIG_HOME=str(root), AKASHA_HOME=str(root / "library"))
    server = subprocess.Popen([str(binary), "--native"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=env)
    context = browser.new_context(service_workers="block")
    try:
        url = server.stdout.readline().decode().strip()
        assert url.startswith("http://127.0.0.1:")
        guard = Guard(urlsplit(url).netloc, baseline)
        context.route("**/*", guard.intercept)
        context.route_web_socket("**/*", lambda ws: (guard.errors.append("websocket"), ws.close()))
        page = context.new_page()
        page.set_default_timeout(TIMEOUT)
        page.on("pageerror", lambda err: guard.errors.append("browser exception"))
        page.goto(url)
        page.locator("#mindsvg").wait_for()
        yield page, guard, lambda action: page.locator(f'[data-do="{action}"]:visible').first.click()
        assert not guard.errors, guard.errors
    finally:
        context.close()
        server.stdin.close()
        try:
            assert server.wait(timeout=10) == 0
        except subprocess.TimeoutExpired:
            server.kill()
            server.wait()
            raise
        assert not server.stdout.read(), "Unexpected native IPC after initial loopback address"


def upload(page, click, name, mime, data):
    click("import")
    page.locator("#picker").set_input_files(dict(name=name, mimeType=mime, buffer=data))
    click("confirm-import")
    expect(page.locator("#modal")).to_contain_text("提取检查", timeout=TIMEOUT)
    click("close")


def exercise(binary, browser, root, baseline=False):
    lib = root / "library"
    papers = lib / "Papers"
    vault = lib / "plan.vault"
    doc = fake_pdf()
    key = hashlib.sha256(doc).hexdigest()[:32]
    record = papers / (key + ".json")

    # Seed a previous plan preference via the actual settings handler. Only
    # this test fixture substitutes the selection, without an account.
    with session(binary, browser, root, baseline) as (page, guard, click):
        upload(page, click, "synthetic.pdf", "application/pdf", doc)
        click("settings")
        page.select_option("#engine", "local")

        def seed(route):
            data = route.request.post_data_json
            if data["action"] != "settings":
                return route.fallback()
            return route.fallback(post_data=json.dumps(dict(data, engine="plan", model="offline")))

        page.route("**/api", seed)
        click("save-settings")
        expect(page.locator("#modal")).to_be_hidden()
        assert "settings" in guard.local
        guard.check(page)
    assert json.loads((papers / "preferences.json").read_text())["engine"] == "plan"
    old = json.loads(record.read_text())
    old["mathVersion"] = 1
    old["note"] = "Local note without account"
    record.write_text(json.dumps(old), encoding="utf-8")
    vault.write_bytes(SENTINEL)
    vault.chmod(0o600)
    stamp = vault.stat().st_mtime_ns

    if baseline:
        for _ in range(2):
            with session(binary, browser, root, True) as (page, guard, click):
                guard.check(page, *(["account-status"] * 2))
                expect(page.locator("#engineStatus")).to_contain_text("请检查账号")
                click("settings")
                guard.check(page, *(["account-status"] * 4))
                page.select_option("#engine", "manual")
                page.select_option("#engine", "plan")
                guard.check(page, *(["account-status"] * 6))
        print("REPRODUCED 1.4.0 mock denial: status calls +2 on boot, +2 in settings, +2 on mode selection, twice", flush=True)
        return

    for n, reason in enumerate((DENIED, CANCELLED)):
        with session(binary, browser, root) as (page, guard, click):
            status = page.locator("#engineStatus")
            expect(status).to_contain_text("本地阅读 · 未连接")
            assert guard.local.count("math-index") == (1 if n == 0 else 0)
            upgraded = json.loads(record.read_text())
            assert upgraded["mathVersion"] == 2 and upgraded["note"] == old["note"]
            assert upgraded["pages"] == old["pages"] and (papers / (key + ".source")).read_bytes() == doc
            click("tab:source")
            page.locator("#reader canvas[width]").wait_for()
            click("settings")
            for engine in ("manual", "local", "plan"):
                page.select_option("#engine", engine)
            click("close")
            click("account")
            expect(page.locator("#acctBox")).to_contain_text("尚未读取账号")
            guard.check(page)
            guard.reply = reason
            click("acct-refresh")
            alert = page.locator('#acctBox [role="alert"]')
            expect(alert).to_contain_text(reason)
            expect(status).to_contain_text("钥匙串已取消" if n else "钥匙串未授权")
            click("close")
            click("account")
            expect(alert).to_contain_text(reason)
            guard.check(page, "account-status")
            click("close")
            click("memo")
            expect(page.locator("#memo")).to_have_value(old["note"])
            click("close-drawer")
            if n == 1:
                upload(page, click, "offline.txt", "text/plain", b"Entirely synthetic offline document.")
                assert "import" in guard.local
                guard.check(page, "account-status")
                click("account")
                guard.reply = "success"
                click("acct-refresh")
                expect(page.locator("#model")).to_have_value("offline")
                expect(alert).to_have_count(0)
                guard.check(page, "account-status", "account-status")
                guard.reply = "local"
                click("acct-local")
                expect(page.locator("#acctBox")).to_contain_text("未联网检查模型")
                expect(page.locator("#acctBox")).to_contain_text("离线模拟用户")
                expect(page.locator("#model")).to_have_count(0)
                guard.check(page, "account-status", "account-status", "account-status")
            else:
                guard.check(page, "account-status")
        assert vault.read_bytes() == SENTINEL and vault.stat().st_mtime_ns == stamp
    print("PASS plan restarts, offline PDF reindex, notes, import, denial / cancellation, explicit retry, local-only status", flush=True)

    with session(binary, browser, root) as (page, guard, click):
        click("account")
        guard.check(page)
        click("acct-login")
        alert = page.locator('#acctBox [role="alert"]')
        expect(alert).to_contain_text(DENIED)
        guard.check(page, "account-login")
        guard.reply = "hold"
        click("acct-login")
        page.locator('[data-do="acct-cancel"]').wait_for()
        for _ in range(50):
            if guard.pending:
                break
            page.wait_for_timeout(50)
        assert guard.pending is not None
        click("acct-cancel")
        expect(alert).to_contain_text("取消")
        guard.pending.abort()
        click("close")
        click("settings")
        guard.check(page, "account-login", "account-login")
    assert vault.read_bytes() == SENTINEL and vault.stat().st_mtime_ns == stamp
    print("PASS mock login failure and aborted login, no status retry or new submission", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engines", nargs="*")
    parser.add_argument("--baseline-140", type=baseline_root, help="verified 1.4.0 AkashaSource directory")
    args = parser.parse_args()
    engines = args.engines or ["chromium", "webkit"]
    if set(engines) - {"chromium", "webkit"} or not __debug__:
        parser.error("Use chromium and/or webkit without Python optimization flags.")
    expect.set_options(timeout=TIMEOUT)
    with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
        builds = []
        for source in (args.baseline_140, ROOT):
            if source is None:
                continue
            binary = Path(temp) / f"service-{len(builds)}"
            subprocess.run(["go", "build", "-buildvcs=false", "-o", str(binary), "."], cwd=source,
                           env=dict(os.environ, GOWORK="off", GOFLAGS="", GOENV="off",
                                    GOTOOLCHAIN="local", GOPROXY="off"), check=True)
            builds.append((binary, source == args.baseline_140))
        for engine in engines:
            browser = getattr(pw, engine).launch(executable_path=os.getenv("AKASHA_" + engine.upper()) or None)
            try:
                print(f"TEST {engine} {browser.version}", flush=True)
                for binary, baseline in builds:
                    with tempfile.TemporaryDirectory(dir=temp) as root:
                        exercise(binary, browser, Path(root), baseline)
            finally:
                browser.close()


if __name__ == "__main__":
    main()
