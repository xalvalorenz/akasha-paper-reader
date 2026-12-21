#!/usr/bin/env python3
"""Offline regression checks for Akasha's embedded UI and real local service.

Dependencies and scope are documented in e2e.md. The test uses synthetic pages
and isolated storage. All account and inference calls are intercepted in the
browser, before the Go handler can start OAuth or reach any upstream provider.
"""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
from urllib.parse import urlsplit
import zipfile
import xml.etree.ElementTree as ET

from playwright.sync_api import expect, sync_playwright


ROOT = Path(__file__).resolve().parents[1]
PROOF = "Proof. Substitution gives 2 + 2 = 4. This is the only proof line on this page."
PRIVATE = "只存在私人笔记里的文字 A-303"
OTHER = "SYNTHETIC-ONLY-PAGE-ONE"
TARGET = "Synthetic Example Source"
TARGET_DATA = b"An additional private mock text that must stay offline."
TARGET_ID = hashlib.sha256(TARGET_DATA).hexdigest()[:32]
REAL_MENTION = "See " + TARGET + "."
PROMPT_Q = "这个等式如何得到？"
TIMEOUT = 12000


def fake_long_pdf():
    """32 generated pages, with a theorem marker on exactly eight of them."""
    objects = [b"<< /Type /Catalog /Pages 2 0 R >>",
               b"<< /Type /Pages /Kids [" + b" ".join(f"{4 + i * 2} 0 R".encode()
                                                      for i in range(32)) + b"] /Count 32 >>",
               b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"]
    for i in range(32):
        heading = "Proof." if i % 4 == 0 else "Section."
        line = f"{heading} Example {i + 1:02}. Entirely synthetic words for a local offline check."
        content = f"BT /F1 12 Tf 42 298 Td ({line}) Tj ET".encode()
        objects.extend([("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 480 350] "
                         "/Resources << /Font << /F1 3 0 R >> >> "
                         f"/Contents {5 + 2 * i} 0 R >>").encode(),
                        f"<< /Length {len(content)} >>\nstream\n".encode() + content + b"\nendstream"])
    return pdf_bytes(objects)


def fake_pdf():
    """Create a three-page PDF with selectable text, then an image-only page."""
    objects = []

    def add(value):
        objects.append(value.encode("ascii") if isinstance(value, str) else value)

    def stream(content, props=""):
        header = f"<< {props} /Length {len(content)} >>\nstream\n".encode()
        add(header + content + b"\nendstream")

    add("<< /Type /Catalog /Pages 2 0 R >>")
    add("<< /Type /Pages /Kids [4 0 R 6 0 R 8 0 R] /Count 3 >>")
    add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
    for i, content in enumerate([
        f"BT /F1 12 Tf 56 660 Td (Table 1. Figure 1. {REAL_MENTION} {OTHER}) Tj ET",
        f"BT /F1 11 Tf 56 660 Td ({PROOF}) Tj ET",
        "q 120 0 0 120 60 560 cm /Im1 Do Q",
    ]):
        add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] "
            "/Resources << /Font << /F1 3 0 R >> /XObject << /Im1 10 0 R >> >> "
            f"/Contents {5 + i * 2} 0 R >>")
        stream(content.encode())
    stream(bytes([0, 255, 255, 0]),
           "/Type /XObject /Subtype /Image /Width 2 /Height 2 "
           "/ColorSpace /DeviceGray /BitsPerComponent 8")
    return pdf_bytes(objects)


def pdf_bytes(objects):
    data = bytearray(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
    offsets = [0]
    for i, obj in enumerate(objects, 1):
        offsets.append(len(data))
        data.extend(f"{i} 0 obj\n".encode() + obj + b"\nendobj\n")
    pos = len(data)
    data.extend(f"xref\n0 {len(offsets)}\n0000000000 65535 f \n".encode())
    for n in offsets[1:]:
        data.extend(f"{n:010} 00000 n \n".encode())
    data.extend(f"trailer\n<< /Size {len(offsets)} /Root 1 0 R >>\nstartxref\n{pos}\n%%EOF\n".encode())
    return bytes(data)


def analysis():
    ids = ["origin", "idea", "method", "proof", "result", "future", "related"]
    branches = [
        dict(id=key, label=f"本地测试 {key}", items=[
            dict(title="没有更多材料", body="教学模拟，不做判断。", source="", page=0, basis="待核对")
        ]) for key in ids
    ]
    branches[3]["items"] = [
        dict(title="代入", body="示例计算 $2+2=4$。", source="Proof", page=2, basis="原文", quote=PROOF),
        dict(title="不存在的引文", body="伪造页码用来验证降级。", source="?", page=99, basis="原文"),
    ]
    return dict(title="合成算术样本", authors="", year="", shortTitle="合成算术",
                summary="仅供离线测试。", tags=["模拟"], branches=branches,
                links=[dict(id=TARGET_ID, page=1, quote=REAL_MENTION, kind="引用", reason="见合成样本首页"),
                       dict(id="tensor", page=2, quote="This is not present.", kind="引用", reason="反例")])


class Stub:
    """Deny real external browser requests and mock just the account endpoints."""
    def __init__(self):
        self.logged_in = False
        self.signin = "ok"
        self.scenario = "ok"
        self.pause = None
        self.commits = 0
        self.math_writes = []
        self.math_return = None
        self.allowed = set()
        self.blocked = []
        self.calls = []
        self.reads = []

    def __call__(self, route):
        u = urlsplit(route.request.url)
        if u.scheme in {"blob", "data"}:
            return route.continue_()
        if u.scheme != "http" or u.netloc not in self.allowed:
            self.blocked.append(u.hostname)
            return route.abort()
        if u.path != "/api":
            return route.continue_()
        req = route.request.post_data_json
        action = req["action"]
        if action == "math-propose":
            self.math_writes.append(req)
            return route.continue_()
        if action == "apply" and req.get("mode") == "plan":
            self.commits += 1
            if self.scenario == "stale":
                # A deliberately stale revision must be rejected by the real local service.
                req["revision"] -= 1
                return route.continue_(post_data=json.dumps(req))
        if not action.startswith(("plan-", "account-")):
            return route.continue_()
        self.calls.append(action)
        empty = dict(active="", accounts=[])
        profile = dict(active="test-profile", accounts=[
            dict(id="test-profile", label="仅用于测试的账号", signedIn=True, authorized=self.signin == "ok")
        ])
        if req.get("withModels") and self.signin == "ok":
            profile["models"] = [{"id":"mock", "label":"离线模型"}]
        if action == "account-login":
            if self.signin == "deny":
                return route.fulfill(status=400, json={"error": "已拒绝授权（模拟）"})
            self.logged_in = True
            return route.fulfill(json=dict(profile, first=True))
        if action == "account-logout":
            self.logged_in = False
            return route.fulfill(json=dict(empty, revoked=False))
        if action == "account-status":
            return route.fulfill(json=profile if self.logged_in else empty)
        if action == "plan-models":
            return route.fulfill(json={"models": [{"id": "mock", "label": "离线模型"}]})
        if action == "plan-read":
            self.reads.append(req)
            if self.scenario == "math":
                return route.fulfill(json={"text": self.math_return})
            if self.scenario == "quota":
                return route.fulfill(status=400, json={"error": "用量限制（模拟）", "category": "usage_limit"})
            if self.scenario == "mismatch":
                return route.fulfill(status=400, json={
                    "error": "HTTP 200 返回 JSON，未收到事件流（模拟）",
                    "diagnostic": "stage=responses HTTP 200 type=json result=non_stream",
                    "category": "non_stream", "details": "RAW-RESPONSE-NEVER-DISPLAY"})
            if self.scenario == "limited":
                return route.fulfill(status=400, json={
                    "error": "HTTP 429 表示请求受到限制，未提供可识别的具体限制类型",
                    "diagnostic": "stage=responses HTTP 429 type=json result=limited",
                    "category": "limited"})
            if self.scenario == "malformed":
                return route.fulfill(status=502, content_type="text/html", body="<h1>RAW-SECRET-HTML</h1>")
            if self.scenario == "incomplete":
                return route.fulfill(json={"text": '{"title":"FAKE-MAP-BODY", "branches":['})
            if self.scenario == "pause":
                # Keep this route unresolved until the browser aborts it.
                self.pause = route
                return
            result = "离线模拟回答" if PROMPT_Q in req["prompt"] else json.dumps(analysis(), ensure_ascii=False)
            return route.fulfill(json={"text": result})
        self.blocked.append(action)
        return route.abort()


def exercise(page, root, binary):
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.set_default_timeout(TIMEOUT)
    stub = Stub()
    page.context.route("**/*", stub)
    env = dict(os.environ, HOME=str(root), XDG_CONFIG_HOME=str(root), AKASHA_HOME=str(root / "library"))
    cmd = [str(binary), "--native"]
    proc = None

    def start():
        nonlocal proc
        proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stdin=subprocess.PIPE, env=env)
        url = proc.stdout.readline().decode().strip()
        assert url.startswith("http://127.0.0.1:")
        stub.allowed = {urlsplit(url).netloc}
        page.goto(url)
        page.locator("#mindsvg").wait_for()

    def stop():
        if proc and proc.poll() is None:
            proc.stdin.close()
            try:
                assert proc.wait(timeout=10) == 0
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise

    def control(action):
        return page.locator(f'[data-do="{action}"]:visible').first

    def click(action):
        control(action).click()

    def match(selector, text):
        expect(page.locator(selector)).to_contain_text(text, timeout=TIMEOUT)

    def upload(name, data, message="提取检查"):
        click("import")
        mime = "application/pdf" if name.endswith(".pdf") else "text/plain"
        page.locator("#picker").set_input_files(dict(name=name, mimeType=mime, buffer=data))
        click("confirm-import")
        match("#modal", message)
        expect(page.locator("#busy")).to_be_empty()
        click("close")

    def save(kind, ext):
        click("export")
        with page.expect_download() as download:
            click(kind)
        target = root / ("out." + ext)
        download.value.save_as(target)
        assert target.stat().st_size > 25
        page.locator("#modal").wait_for(state="hidden")
        return target

    def submit(ask=False):
        click("submit-plan:ask" if ask else "submit-plan")
        expect(control("approve-send")).to_be_visible()
        preview = page.input_value("#modal textarea")
        assert PRIVATE not in preview and TARGET_DATA.decode() not in preview
        click("approve-send")
        return preview

    doc = fake_pdf()
    sample = json.dumps(analysis(), ensure_ascii=False).encode()
    try:
        start()
        lock = subprocess.run(cmd, capture_output=True, timeout=10, env=env)
        assert lock.stdout.strip() == b"LOCKED"
        match("#engineStatus", "手动收发")
        click("guide")
        match("#modal", "第一次读论文")
        expect(page.locator("#modal [data-do^='study:']")).to_have_count(7)
        click("lesson")
        match("#drawer #itm-3-2","原句命中")
        match("#drawer #itm-3-2","不确定性")
        click("close-drawer")
        click("branch:3")
        match("#drawer .mtitle", "定理与证明")
        click("close-drawer")
        click("network")
        page.locator(".netgraph svg").wait_for()
        click("sky")
        match("#modal", "Skydive")
        click("close")
        upload(TARGET + ".txt", TARGET_DATA)
        upload("example.pdf", doc)
        click("check-source")
        match("#modal .pdfcheck", "2/3 页有文字")
        match("#modal .pdfcheck", "疑似扫描")
        match("#modal .pdfcheck", "公式线索 1 页")
        match("#modal .pdfcheck", "表格线索 1 页")
        match("#modal .pdfcheck", "图号线索 1 页")
        click("close")
        click("run")
        assert "定理与证明" in page.input_value("#prompt")
        page.locator("#plusfile").uncheck()
        prompt = page.input_value("#prompt")
        assert "页号 1" in prompt and OTHER in prompt and PROOF in prompt
        click("close")
        click("tab:source")
        canvas = page.locator("#reader canvas[width]")
        canvas.wait_for()
        assert int(canvas.get_attribute("width")) > 320
        # The first page has black glyphs on a white background. Wait until
        # drawing really happened, rather than checking only canvas dimensions.
        for _ in range(80):
            if canvas.evaluate("""c => {
                const p = c.getContext('2d').getImageData(0, 0, c.width, c.height / 3).data;
                for (let i = 0; i < p.length; i += 4) if (p[i] < 100 && p[i+3] > 240) return true;
                return false;
            }"""):
                break
            page.wait_for_timeout(100)
        else:
            raise AssertionError("Page 1 did not draw any dark pixels")
        click("next")
        expect(page.locator("#pg")).to_have_value("2")
        click("raw")
        match("#reader", PROOF)
        click("next")
        expect(page.locator("#pg")).to_have_value("3")
        match("#reader", "没有提取到文字")
        click("prev")
        click("memo")
        click("pin-page")
        assert "[[位置:2]]" in page.input_value("#memo")
        click("close-drawer")
        click("prev")
        click("memo")
        click("jump-note:2")
        expect(page.locator("#pg")).to_have_value("2")
        print("PASS page marker saved and linked to original", flush=True)
        click("askpage")
        page.fill("#question", "为什么这样定义？")
        click("ask")
        assert "为什么这样定义" in page.input_value("#prompt")
        page.fill("#rawjson", "这里是手动回答 $x^2$")
        click("apply")
        click("apply")
        match("#content", "这里是手动回答")
        click("memo")
        page.fill("#memo", PRIVATE)
        click("close-drawer")
        click("manual:result")
        page.fill("#rawjson", "nope")
        click("apply")
        match(".err", "JSON")
        page.fill("#rawjson", '{"title":"X","summary":"Y","branches":[]}')
        click("apply")
        match(".err", "七个")
        page.locator("#jsonfile").set_input_files(dict(name="result.json", mimeType="application/json", buffer=sample))
        match("#rawInfo", "result.json")
        click("apply")
        match("#confirmation", "7 个分支")
        click("apply")
        match(".intro .badge", "手动精读")
        click("fold-one:3")
        expect(control("branch:3:0")).not_to_be_visible()
        click("fold-one:3")
        expect(control("branch:3:0")).to_be_visible()
        click("branch:3")
        match("#drawer #itm-3-0", "原句命中")
        match("#drawer #itm-3-1", "待核验")
        click("edit:3:0")
        page.fill("#edit-title", "代入测试")
        page.fill("#edit-quote", PROOF)
        page.fill("#edit-page", "2")
        page.fill("#edit-assumption", "使用整数加法")
        page.fill("#edit-reason", "按加法定义")
        page.fill("#edit-uncertainty", "需要复算")
        click("save-entry")
        match("#drawer #itm-3-0", "代入测试")
        match("#drawer #itm-3-0", "需要复算")
        click("locate:3:0")
        expect(page.locator("#pg")).to_have_value("2")
        match("#reader mark", PROOF)
        click("close-drawer")
        click("tab:map")
        click("branch:3")
        click("page:2:3:0")
        expect(page.locator("#pg")).to_have_value("2")
        click("close-drawer")
        click("tab:map")
        print("PASS guide, PDF checks, rendering, proof links, folding, edits, manual Q&A and JSON", flush=True)

        for op, ext in [("html", "html"), ("svg", "svg"), ("md", "md"), ("json", "json"),
                        ("original", "pdf"), ("backup", "zip")]:
            target = save(op, ext)
            b = target.read_bytes()
            if ext == "pdf":
                assert b == doc
            if ext == "json":
                result = json.loads(b)
                assert len(result["branches"]) == 7
                edited = result["branches"][3]["items"][0]
                assert edited["title"] == "代入测试" and edited["quote"] == PROOF
                assert edited["assumption"] == "使用整数加法" and edited["reason"] == "按加法定义"
                assert edited["uncertainty"] == "需要复算"
                misplaced = result["branches"][3]["items"][1]
                assert misplaced["basis"] == "待核对" and misplaced["page"] == 0
            if ext == "md":
                assert PRIVATE in b.decode() and "手动回答" in b.decode()
            if ext == "html":
                assert PRIVATE not in b.decode() and "katex" in b.decode() and "代入" in b.decode()
                reader = page.context.new_page()
                try:
                    reader.set_content(b.decode())
                    expect(reader.locator('#mindsvg a[href="#it3-0"]')).to_have_count(1)
                    expect(reader.locator("#it3-0")).to_contain_text("代入测试")
                finally:
                    reader.close()
            if ext == "svg":
                assert ET.fromstring(b).tag.endswith("svg") and "代入" in b.decode()
            if ext == "zip":
                with zipfile.ZipFile(target) as z:
                    assert z.testzip() is None
                    assert all(x.startswith("Papers/") and "vault" not in x for x in z.namelist())
                    key = hashlib.sha256(doc).hexdigest()[:32]
                    assert z.read(f"Papers/{key}.source") == doc
                    assert json.loads(z.read(f"Papers/{key}.json"))["note"] == PRIVATE
        print("PASS six exports, original bytes, page validation, backup boundary", flush=True)
        click("evidence-table")
        assert page.locator("#ev-list input:checked").count() == 2
        click("build-table")
        match("#modal .matrix", "代入测试")
        match("#modal .matrix", "原句命中")
        match("#modal", "2 篇")
        with page.expect_download() as dl:
            click("table-export")
        dl.value.save_as(root / "table.md")
        table = (root / "table.md").read_text(encoding="utf-8")
        assert PROOF in table and "按加法定义" in table and PRIVATE not in table
        if page.locator("#modal").is_visible():
            click("close")
        click("network")
        match("#listing", "原文提及题名")
        match("#listing", "未核验建议")
        expect(page.locator('#listing [data-do^="cite-page:"]')).to_have_count(1)
        click("cite-page:" + hashlib.sha256(doc).hexdigest()[:32] + ":" + TARGET_ID)
        match("#reader mark", REAL_MENTION)
        print("PASS evidence matrix, Markdown, citation vs. suggestion and back link", flush=True)
        stop()
        start()
        match(".intro .badge", "手动精读")
        click("memo")
        assert page.input_value("#memo") == PRIVATE
        click("close-drawer")
        click("branch:3")
        match("#drawer #itm-3-0", "代入测试")
        click("close-drawer")
        upload("example.pdf", doc, "已在库")
        upload("bad.pdf", b"broken", "bad.pdf")
        assert not stub.reads and "account-login" not in stub.calls
        print("PASS restart, data persistence, duplicate and invalid PDF", flush=True)

        click("account")
        match("#acctBox", "尚未读取账号")
        assert not stub.calls
        click("acct-local")
        match("#acctBox", "当前没有")
        stub.signin = "deny"
        click("acct-login")
        match("#acctBox", "已拒绝授权")
        stub.signin = "basic"
        click("acct-login")
        match("#acctBox", "尚未授权")
        assert "plan-models" not in stub.calls and not stub.reads
        stub.signin = "ok"
        click("acct-login")
        page.locator(".acctWelcome").wait_for()
        click("acct-got")
        page.select_option("#model", "mock")
        click("save-settings")
        match("#engineStatus", "套餐已授权")
        click("run")
        page.fill("#from", "2")
        page.fill("#to", "2")
        page.select_option("#img", "none")
        page.uncheck("#refs")
        click("submit-plan")
        expect(control("approve-send")).to_be_visible()
        click("close")
        assert not stub.reads
        stored = root / "library" / "Papers" / (hashlib.sha256(doc).hexdigest()[:32] + ".json")
        original = stored.read_bytes()
        for n, scenario in enumerate(("incomplete", "cancel", "stale", "ok"), start=1):
            stub.scenario = scenario
            click("run")
            page.fill("#from", "2")
            page.fill("#to", "2")
            page.select_option("#img", "none")
            page.uncheck("#refs")
            preview = submit()
            if scenario == "incomplete":
                match("#modal", "未通过七分支")
                assert "FAKE-MAP-BODY" not in page.inner_text("#modal")
                click("close")
                click("manual:result")
                assert not page.input_value("#rawjson")
                click("close")
            else:
                match("#modal", "核对后再写入")
                match("#modal", "只分析第 2–2 页")
                assert stored.read_bytes() == original
                if scenario == "cancel":
                    click("close")
                    assert stub.commits == 0
                else:
                    click("commit-plan")
                    if scenario == "stale":
                        match("#modal .err", "本机校验或写入未确认")
                        click("close")
                    else:
                        match(".intro .badge", "套餐精读")
                        assert stub.commits == 2
                        assert "仅分析第 2–2" in json.loads(stored.read_bytes())["data"]["summary"]
            if scenario != "ok":
                assert stored.read_bytes() == original
                match(".intro .badge", "手动精读")
            assert len(stub.reads) == n
        print("PASS invalid map, discard, stale revision and explicit local apply", flush=True)
        read = stub.reads[-1]
        assert read["confirmed"] is True and read["prompt"] == preview
        assert read["profile"] == "test-profile" and read["model"] == "mock"
        assert PROOF in read["prompt"] and OTHER not in read["prompt"]
        assert not read.get("images") and PRIVATE not in read["prompt"] and "手动回答" not in read["prompt"]
        click("tab:chat")
        page.fill("#question", PROMPT_Q)
        click("ask")
        preview = submit(ask=True)
        match("#content", "离线模拟回答")
        assert len(stub.reads) == 5 and stub.reads[-1]["confirmed"] is True
        assert preview == stub.reads[-1]["prompt"]
        assert PRIVATE not in preview and "这里是手动回答" not in preview
        print("PASS mock denial, missing permission, login, cancel, approved scope, follow-up", flush=True)
        # Review one page independently of the seven-branch model workflow.
        # Preserve a user correction as an extra privacy and overwrite canary.
        click("formulas")
        page.select_option("#mathPage", "2")
        expect(page.locator(".eqcard")).to_have_count(1)
        page.locator("[data-eq-edit]").click()
        correction = r"2+2=4\quad\text{LOCAL-EDIT-518}"
        page.fill("#editTex", correction)
        click("eq-save")
        match(".eqcard", "用户修订")
        before = stored.read_bytes()
        current = json.loads(before)
        index = next(k for k, item in enumerate(current["math"]) if item["page"] == 2)
        assert current["math"][index]["edit"] == correction
        assert current["note"] == PRIVATE
        assert len(current["data"]["branches"]) == 7
        assert not current["math"][index].get("proposal")
        number_sent = len(stub.reads)

        def math_preview():
            click("eq-assist")
            expect(page.locator("#maFrom")).to_have_value("2")
            expect(page.locator("#maTo")).to_have_value("2")
            page.locator("#maPreview").click()
            match("#modal", "仅用于测试的账号")
            match("#modal", "离线模型")
            match("#modal", "第 2 页，共 1 张")
            text = page.input_value("#maPrompt")
            payload = json.loads(text.splitlines()[-1])
            assert len(payload["pages"]) == 1
            item = payload["pages"][0]
            assert item["page"] == 2 and item["text"] == PROOF
            assert len(item["targets"]) == 1 and item["targets"][0]["index"] == index
            for secret in [PRIVATE, OTHER, TARGET_DATA.decode(), "LOCAL-EDIT-518",
                           "手动回答", PROMPT_Q, "离线模拟回答"]:
                assert secret not in text
            assert len(stub.reads) == number_sent and not stub.math_writes
            return text

        math_preview()
        click("close")
        assert len(stub.reads) == number_sent and stored.read_bytes() == before
        result = dict(index=index, page=2, tex="2+2=4", uncertain=False)
        for scenario in ["bad", "pause", "discard", "save"]:
            stub.scenario = "pause" if scenario == "pause" else "math"
            stub.math_return = ('{"formulas":[{"tex":"RAW-BAD-RETURN"'
                                if scenario == "bad" else json.dumps({"formulas": [result]}))
            preview = math_preview()
            page.locator("#maSend").click()
            number_sent += 1
            if scenario == "bad":
                match("#modal", "公式复核未完成")
                assert "RAW-BAD-RETURN" not in page.inner_text("#modal")
                expect(page.locator("#maSave")).to_have_count(0)
                click("close")
            elif scenario == "pause":
                for _ in range(160):
                    if stub.pause is not None:
                        break
                    page.wait_for_timeout(50)
                assert stub.pause is not None
                click("stop")
                match("#modal", "无法确认远端是否已处理")
                stub.pause.abort()
                stub.pause = None
                click("close")
                match("#engineStatus", "暂停")
                click("account")
                click("acct-refresh")
                match("#acctBox", "已重新获取模型列表")
                click("save-settings")
                match("#engineStatus", "套餐已授权")
                click("formulas")
                page.select_option("#mathPage", "2")
            else:
                match("#modal", "核对公式建议")
                expect(page.locator("#modal .katex")).to_have_count(1)
                assert not stub.math_writes and stored.read_bytes() == before
                if scenario == "discard":
                    click("close")
                else:
                    page.locator("#maSave").click()
                    match(".eqalt", "图文模型建议 · 待核验")
                    expect(page.locator(".eqalt .katex")).to_have_count(1)
            if scenario != "save":
                assert not stub.math_writes and stored.read_bytes() == before
            assert len(stub.reads) == number_sent
            call = stub.reads[-1]
            assert call["confirmed"] is True and call["prompt"] == preview
            assert call["profile"] == "test-profile" and call["model"] == "mock"
            assert len(call["images"]) == 1
            image = base64.b64decode(call["images"][0], validate=True)
            assert image.startswith(b"\xff\xd8\xff") and image.endswith(b"\xff\xd9")
        assert len(stub.math_writes) == 1 and stub.math_writes[0]["confirmed"] is True
        after = json.loads(stored.read_bytes())
        current["math"][index]["proposal"] = result["tex"]
        current["revision"] += 1
        assert after == current
        assert stored.with_suffix(".source").read_bytes() == doc
        assert stub.commits == 2
        print("PASS one-page text and JPEG review, preview, privacy, stop, discard, confirmed suggestion only", flush=True)
        stub.scenario = "ok"

        for ext, txt in [("tex", r"\title{Study A} $x$"), ("txt", "Synthetic text"), ("md", "# TitleB")]:
            upload("input." + ext, txt.encode())
            assert len(stub.reads) == number_sent

        long_doc = fake_long_pdf()
        upload("synthetic-32.pdf", long_doc)
        stored = root / "library" / "Papers" / (hashlib.sha256(long_doc).hexdigest()[:32] + ".json")
        original = stored.read_bytes()
        for n, scenario in enumerate(("mismatch", "malformed", "limited", "pause", "quota"), start=number_sent+1):
            stub.scenario = scenario
            click("run")
            if scenario == "mismatch":
                page.select_option("#img", "math")
            preview = submit()
            if scenario == "pause":
                for _ in range(160):
                    if stub.pause is not None:
                        break
                    page.wait_for_timeout(50)
                assert stub.pause is not None
                click("stop")
                match("#modal", "已停止精读")
                match("#modal", "无法确认远端处理状态")
                # Release the pending test route after the page itself has cancelled.
                stub.pause.abort()
                stub.pause = None
            elif scenario == "limited":
                match("#modal .read-diagnostic", "stage=responses HTTP 429 type=json result=limited")
                match("#modal", "未提供可识别的具体限制类型")
            elif scenario == "quota":
                match("#modal", "用量限制")
                match("#modal", "管理用量")
            elif scenario == "mismatch":
                match("#modal .read-diagnostic", "stage=responses HTTP 200 type=json result=non_stream")
                assert len(stub.reads[-1]["images"]) == 8
                assert all(f"Example {k:02}" in preview for k in range(1, 33))
                assert PRIVATE not in preview
            else:
                match("#modal", "本机服务未返回可读的结果")
            assert stored.read_bytes() == original
            assert len(stub.reads) == n
            shown = page.inner_text("#modal")
            for sensitive in ["RAW-RESPONSE", "RAW-SECRET", "Entirely synthetic words", PRIVATE]:
                assert sensitive not in shown
            if scenario != "quota":
                assert "用量" not in shown and "额度" not in shown and "超额" not in shown
            click("close")
            match("#engineStatus", "暂停")
            calls = len(stub.calls)
            click("account")
            match("#acctBox .acctIssue", "刷新不会重发论文")
            assert len(stub.calls) == calls
            issue = page.inner_text("#acctBox .acctIssue")
            assert "stage=responses" not in issue
            if scenario != "quota":
                assert "用量" not in issue and "额度" not in issue and "超额" not in issue
                click("acct-refresh")
                match("#acctBox", "已重新获取模型列表")
                click("save-settings")
                match("#engineStatus", "套餐已授权")
            assert len(stub.reads) == n
            assert stored.read_bytes() == original
        print("PASS 32 synthetic pages, eight images, safe errors, cancellation and no auto-retry", flush=True)
        click("acct-logout")
        match("#acctBox", "未能确认")
        page.select_option("#engine", "manual")
        click("save-settings")
        match("#engineStatus", "手动收发")
        assert len(stub.reads) == number_sent + 5
        assert not stub.blocked and not errors, (stub.blocked, errors)
        print("PASS TeX/TXT/MD import without submission, mock limit and logout, no off-origin requests", flush=True)
    finally:
        stop()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engines", nargs="*", help="chromium and/or webkit. By default run both.")
    engines = parser.parse_args().engines or ["chromium", "webkit"]
    if set(engines) - {"chromium", "webkit"} or not __debug__:
        parser.error("Use chromium and/or webkit and do not run Python with -O.")
    with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
        base = Path(temp)
        binary = base / "service"
        subprocess.run(["go", "build", "-buildvcs=false", "-o", str(binary), "."], cwd=ROOT,
                       env=dict(os.environ, GOWORK="off", GOTOOLCHAIN="local", GOPROXY="off"), check=True)
        for engine in engines:
            with tempfile.TemporaryDirectory(dir=base) as scratch:
                browser = getattr(pw, engine).launch(executable_path=os.getenv("AKASHA_" + engine.upper()) or None)
                try:
                    print(f"TEST {engine} {browser.version}", flush=True)
                    context = browser.new_context(viewport=dict(width=1280, height=800),
                                                  accept_downloads=True, service_workers="block")
                    page = context.new_page()
                    exercise(page, Path(scratch), binary)
                finally:
                    browser.close()


if __name__ == "__main__":
    main()
