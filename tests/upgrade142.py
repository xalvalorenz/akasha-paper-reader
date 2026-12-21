#!/usr/bin/env python3
"""Read an actual 1.4.1 library twice with the current service and fresh browsers.

python3 tests/upgrade142.py chromium /path/to/1.4.1/AkashaSource
python3 tests/upgrade142.py webkit   /path/to/1.4.1/AkashaSource

Use tests/e2e.md for prerequisites. No existing library, login or network.
See seed() for the synthetic index input, plan preference and vault marker.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import expect, sync_playwright
from e2e import PROOF, PRIVATE, analysis, pdf_bytes
from inline142 import baseline_root
from offline import ROOT, TIMEOUT, session, upload

REFERENCE = "[15] A. Author. An indexed sample. arXiv:2311.01234, 2023."
TARGET = b"arXiv:2311.01234v4\nAn indexed sample\nA. Author\nAbstract\nSynthetic data for testing."
PREVIOUS = r"2+2=\,4"
CORRECTED = r"2_{\phantom{i}}+2=4"
# Fixed test vector only. AES-256-GCM, key and nonce all zero, AAD is
# the vault header, plaintext b'{}'. No account data or usable credentials.
HEADER = b"AKASHA-VAULT-1\n"
EMPTY_VAULT = HEADER + bytes(12) + bytes.fromhex("b5da380a9bb5a95872047f5cb5a93a546b77")


def synthetic_pdf():
    objects = [b"<< /Type /Catalog /Pages 2 0 R >>",
               b"<< /Type /Pages /Kids [4 0 R 6 0 R 8 0 R] /Count 3 >>",
               b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"]
    for i, lines in enumerate([["Synthetic arithmetic", "Abstract", "An offline example."],
                               [PROOF], ["References", REFERENCE]]):
        text = " 0 -24 Td ".join(f"({line}) Tj" for line in lines)
        stream = f"BT /F1 11 Tf 56 660 Td {text} ET".encode()
        objects.extend([("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] "
                         "/Resources << /Font << /F1 3 0 R >> >> "
                         f"/Contents {5 + 2 * i} 0 R >>").encode(),
                        f"<< /Length {len(stream)} >>\nstream\n".encode() + stream + b"\nendstream"])
    return pdf_bytes(objects)


def paper_id(data):
    return hashlib.sha256(data).hexdigest()[:32]


def graph(page, click, source, target):
    click("network")
    for hub in (source, target):
        page.select_option("#hub", hub)
        route = f'[data-edge="matched"][data-src="{source}"][data-dst="{target}"]'
        expect(page.locator(".netgraph " + route + ' line[marker-end="url(#arrow-matched)"]')).to_have_count(1)
        expect(page.locator(".netgraph [data-edge]")).to_have_count(1)
        card = page.locator(".netdesc " + route)
        expect(card.locator("blockquote")).to_have_text(REFERENCE)
        for fact in ("来源第 3 页", "arXiv 主号一致", "引文未限定版本", "2311.01234v4"):
            expect(card.locator(".edge-facts")).to_contain_text(fact)


def seed(old, browser, root, pdf):
    papers = root / "library" / "Papers"
    src, dst = paper_id(pdf), paper_id(TARGET)
    with session(old, browser, root) as (page, guard, click):
        # Inject just a legacy candidate at import, then let 1.4.1 regenerate
        # the index and populate previousTex itself. No paper JSON is patched.
        def local_fixture(route):
            if route.request.url != page.url.partition("#")[0].rstrip("/") + "/api":
                return route.fallback()
            data = route.request.post_data_json
            action = data["action"]
            if action == "import" and data["name"] == "source.pdf":
                data["mathVersion"] = 1
                next(item for item in data["math"] if item["page"] == 2)["tex"] = PREVIOUS
                return route.fallback(post_data=json.dumps(data))
            if action == "settings":
                return route.fallback(post_data=json.dumps(dict(data, engine="plan", model="offline")))
            if action == "math-edit" or (action == "apply" and data.get("mode") == "manual"):
                return route.continue_()
            return route.fallback()

        page.route("**/api", local_fixture)
        upload(page, click, "target.txt", "text/plain", TARGET)
        upload(page, click, "source.pdf", "application/pdf", pdf)
        result = analysis()
        result["links"] = []  # Only the indexed references can supply a directed edge.
        click("manual:result")
        page.fill("#rawjson", json.dumps(result, ensure_ascii=False))
        click("apply")
        expect(page.locator("#confirmation")).to_contain_text("7 个分支")
        click("apply")
        expect(page.locator(".intro .badge")).to_contain_text("手动精读")
        click("memo")
        page.fill("#memo", PRIVATE)
        click("close-drawer")
        click("formulas")
        page.select_option("#mathPage", "2")
        page.locator("[data-eq-edit]").click()
        page.fill("#editTex", CORRECTED)
        click("eq-save")
        expect(page.locator(".eqcard")).to_contain_text("用户修订")
        click("settings")
        page.select_option("#engine", "local")
        click("save-settings")
        expect(page.locator("#modal")).to_be_hidden()
        graph(page, click, src, dst)
        guard.check(page)
        assert guard.local.count("math-index") == 1
    for key, raw in ((src, pdf), (dst, TARGET)):
        assert (papers / (key + ".source")).read_bytes() == raw
    cfg = json.loads((papers / "preferences.json").read_bytes())
    assert cfg["engine"] == "plan" and cfg["model"] == "offline"
    paper = json.loads((papers / (src + ".json")).read_bytes())
    assert paper["mathVersion"] == 2 and paper["note"] == PRIVATE
    assert [b["id"] for b in paper["data"]["branches"]] == [b["id"] for b in result["branches"]]
    row = next(m for m in paper["math"] if m["page"] == 2)
    assert row["edit"] == CORRECTED and row["previousTex"] == PREVIOUS
    assert row["tex"] and row["tex"] not in (PREVIOUS, CORRECTED)
    vault = root / "library" / "plan.vault"
    with vault.open("xb") as out:
        os.fchmod(out.fileno(), 0o600)
        out.write(EMPTY_VAULT)
    print("PASS 1.4.1 import, local reindex from synthetic index v1, edit, seven branches, note, edge", flush=True)
    return row["tex"]


def snapshot(folder):
    return {p.relative_to(folder): (p.read_bytes(), p.stat().st_mode, p.stat().st_mtime_ns)
            for p in folder.rglob("*") if p.is_file()}


def verify(binary, browser, root, pdf, candidate):
    with session(binary, browser, root) as (page, guard, click):
        expect(page.locator("#engineStatus")).to_contain_text("本地阅读 · 未连接")
        expect(page.locator(".intro .badge")).to_contain_text("手动精读")
        for i in range(7):
            click(f"branch:{i}")
            expect(page.locator(f"#drawer #itm-{i}-0")).to_contain_text("代入" if i == 3 else "没有更多材料")
            click("close-drawer")
        click("memo")
        expect(page.locator("#memo")).to_have_value(PRIVATE)
        click("close-drawer")
        click("formulas")
        page.select_option("#mathPage", "2")
        card = page.locator(".eqcard")
        expect(card).to_have_attribute("data-tex", CORRECTED)
        card.locator(".math-history summary").click()
        expect(card.locator("[data-local-tex]")).to_have_text(candidate)
        expect(card.locator("[data-previous-tex]")).to_have_text(PREVIOUS)
        card.locator("[data-eq-go]").click()
        expect(page.locator("#reader .formula-box")).to_be_visible()
        graph(page, click, paper_id(pdf), paper_id(TARGET))
        page.locator(".netdesc .cite-summary [data-do^='edge-quote:']").click()
        expect(page.locator("#reader mark")).to_contain_text(REFERENCE)
        guard.check(page)
        assert not set(guard.local) - {"init", "load", "source", "references"}, guard.local


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", choices=("chromium", "webkit"))
    parser.add_argument("baseline", type=baseline_root)
    args = parser.parse_args()
    if not __debug__:
        parser.error("Do not disable assertions.")
    expect.set_options(timeout=TIMEOUT)
    with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
        root = Path(temp)
        old, current = root / "old", root / "current"
        for source, path in [(args.baseline, old), (ROOT, current)]:
            subprocess.run(["go", "build", "-buildvcs=false", "-o", str(path), "."], cwd=source,
                           env=dict(os.environ, GOWORK="off", GOFLAGS="", GOENV="off",
                                    GOTOOLCHAIN="local", GOPROXY="off"), check=True)
        browser = getattr(pw, args.engine).launch(executable_path=os.getenv("AKASHA_" + args.engine.upper()) or None)
        try:
            print("TEST", args.engine, browser.version, "1.4.1 -> current", flush=True)
            pdf = synthetic_pdf()
            candidate = seed(old, browser, root, pdf)
            before = snapshot(root / "library")
            for i in (1, 2):
                verify(current, browser, root, pdf, candidate)
                after = snapshot(root / "library")
                changed = [str(k) for k in before.keys() | after.keys() if before.get(k) != after.get(k)]
                assert not changed, changed
                print(f"PASS cold start {i}: notes, branches, formula history + anchor, directed edge + quote,"
                      " library bytes/modes/mtimes including preferences and empty test vault, no account calls", flush=True)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
