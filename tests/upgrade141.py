#!/usr/bin/env python3
"""Exercise 1.4.0 -> 1.4.1 without fabricating an old record.

python3 tests/upgrade141.py chromium /tmp/Akasha-Source-1.4.0.zip /tmp/1906.08039v2.pdf
python3 tests/upgrade141.py webkit   /tmp/Akasha-Source-1.4.0.zip /tmp/1906.08039v2.pdf

Inputs are local and pinned. Both Go services use the same disposable library.
No macOS shell, real account, private PDF, or existing library is involved.
"""
import argparse
import hashlib
import io
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile

from playwright.sync_api import expect, sync_playwright

from public_papers import (
    A, MAXIMUM, NOTE, OLD_MAX, ROOT, SOURCE, TIMEOUT,
    Reader, check_limits, compact, fixture, maximum_row, passed,
)

BASELINE = "87c7c3b7272a09b9d5d3ddaca13630b90d189c6034b15a7e87b07dd1a7a9605c"


def build(root, archive):
    if not archive.is_file() or archive.stat().st_size != 3779490:
        raise ValueError("Expected Akasha-Source-1.4.0.zip")
    data = archive.read_bytes()
    if hashlib.sha256(data).hexdigest() != BASELINE:
        raise ValueError("Old source SHA-256 mismatch")
    with zipfile.ZipFile(io.BytesIO(data)) as old:
        old.extractall(root / "old")
    binaries = [root / "service140", root / "service141"]
    for cwd, binary in zip([root / "old" / "AkashaSource", ROOT], binaries):
        subprocess.run(["go", "build", "-buildvcs=false", "-o", str(binary), "."], cwd=cwd,
                       check=True, env=dict(os.environ, GOWORK="off", GOTOOLCHAIN="local", GOPROXY="off"))
    return binaries


def exercise(reader, source, new_service):
    page = reader.page
    reader.start()
    imported = reader.upload(source, A)
    assert imported["mathVersion"] == 1
    assert any(f["page"] == 1 and "∗" in f["raw"] for f in imported["math"])
    assert maximum_row(imported)["tex"] == OLD_MAX
    reader.click("memo")
    page.fill("#memo", NOTE)
    reader.click("close-drawer")
    reader.formula()
    card = page.locator("article.eqcard").filter(has_text="norm (3) becomes")
    expect(card).to_have_count(1)
    expect(card).to_have_attribute("data-tex", OLD_MAX)
    revised = MAXIMUM.replace(r"\max_", r"\max\limits_")
    card.locator("[data-eq-edit]").click()
    page.locator("#editTex").fill(revised)
    reader.click("eq-save")
    page.locator("#modal").wait_for(state="hidden")
    expect(card).to_have_attribute("data-tex", revised)
    reader.restart()
    reader.formula()
    expect(card).to_have_attribute("data-tex", revised)
    old = reader.record()
    assert maximum_row(old)["edit"] == revised and old["note"] == NOTE
    passed("baseline 1.4.0 reproduced author marker and split max, UI edit survived service restart")

    # No intermediate JSON writes. Only replace the process serving the UI.
    reader.stop()
    reader.binary = new_service
    reader.start()
    reader.formula()
    row = maximum_row(reader.record())
    assert row["previousTex"] == OLD_MAX and row["edit"] == revised and compact(row["tex"]) == MAXIMUM
    assert row["confidence"] == "low" and not row.get("unresolved")
    for key in ("page", "box", "raw", "number", "context"):
        assert row.get(key) == maximum_row(old).get(key), key
    updated = reader.record()
    assert updated["mathVersion"] == 2 and updated["revision"] == old["revision"] + 1
    assert not any(f["page"] == 1 for f in updated["math"])
    for key in old.keys() - {"math", "mathVersion", "revision", "mathClipped"}:
        assert old[key] == updated[key], key
    assert (reader.papers / (A + ".source")).read_bytes() == source
    expect(card).to_have_attribute("data-tex", revised)
    expect(card.locator(".eqhead")).to_contain_text("用户修订")
    card.locator(".math-history summary").click()
    expect(card.locator("[data-previous-tex]")).to_be_visible()
    expect(card.locator("[data-previous-tex]")).to_have_text(OLD_MAX)
    expect(card.locator("[data-local-tex]")).to_have_text(row["tex"])
    card.locator("[data-eq-edit]").click()
    expect(page.locator("#editTex")).to_have_value(revised)
    expect(page.locator("#modal [data-previous-tex]")).to_have_text(OLD_MAX)
    reader.click("close")
    check_limits(card)
    passed("same library in 1.4.1, old and new candidates, edit and anchor retained, author markers filtered")

    reader.restart()
    reader.formula()
    assert updated == reader.record(), "Second start reindexed or changed paper"
    expect(card).to_have_attribute("data-tex", revised)
    check_limits(card)
    md = reader.export("md")
    assert NOTE in md
    section = md.split("### PDF 第 4 页", 1)[1].split("### PDF 第 ", 1)[0]
    for tex in (revised, row["tex"], OLD_MAX):
        assert "\n$$\n" + tex + "\n$$" in section
    html = reader.export("html")
    assert NOTE not in html
    offline = page.context.new_page()
    try:
        offline.set_content(html, timeout=TIMEOUT)
        exported = offline.locator("#formulas [data-tex]").filter(has_text="norm (3) becomes")
        expect(exported).to_have_attribute("data-tex", revised)
        expect(exported).to_contain_text("用户修订")
        expect(exported.locator("[data-previous-tex]")).to_have_text(OLD_MAX)
        expect(exported.locator("[data-local-tex]")).to_have_text(row["tex"])
        check_limits(exported)
        assert not offline.locator("script").count()
    finally:
        offline.close()
    assert not reader.failures, reader.failures
    passed("1.4.1 restart, Markdown and offline HTML exports, no account or off-origin requests")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", choices=("chromium", "webkit"))
    parser.add_argument("archive", type=Path)
    parser.add_argument("source", type=Path)
    args = parser.parse_args()
    if not __debug__:
        parser.error("Run without -O to keep assertions active")
    data = fixture(args.source, SOURCE)
    with tempfile.TemporaryDirectory() as d, sync_playwright() as pw:
        root = Path(d)
        old, new = build(root, args.archive)
        browser = getattr(pw, args.engine).launch(executable_path=os.getenv("AKASHA_" + args.engine.upper()) or None)
        try:
            print("TEST", args.engine, browser.version, "upgrade 1.4.0 to 1.4.1", flush=True)
            context = browser.new_context(service_workers="block", viewport={"width": 1440, "height": 940},
                                          accept_downloads=True)
            reader = Reader(context.new_page(), root, old)
            try:
                exercise(reader, data, new)
            finally:
                reader.stop()
        finally:
            browser.close()


if __name__ == "__main__":
    main()
