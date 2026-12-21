#!/usr/bin/env python3
"""Read two pre-downloaded public arXiv PDFs through the local app in isolation.

Examples (existing Go + Playwright installation, browser setup in tests/e2e.md):
 python3 tests/public_papers.py chromium /tmp/1906.08039v2.pdf /tmp/1607.01434v4.pdf
 python3 tests/public_papers.py webkit /tmp/1906.08039v2.pdf /tmp/1607.01434v4.pdf

The fixtures are not distributed. Both hashes are pinned to the public versions
downloaded from https://arxiv.org/pdf/{identifier}. This script never fetches
them. It refuses other inputs, account operations and off-origin requests.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright


ROOT = Path(__file__).resolve().parents[1]
SOURCE = "49f42d466e48bf40a52dbf5ab6cee8eddf6f766dbe4887abef6c2a8ebac72ecf"
TARGET = "57e7b33e9137a0c6ae29cabe26dbf39737db327df5fc942d3ad5e83f01bf370d"
A, B = SOURCE[:32], TARGET[:32]
TIMEOUT = 90000
EQ4 = "‖f‖_𝒞B≤2γ(f)+2‖∇f(0)‖_1+2|f(0)|"
NOTE = "LOCAL-NOTE-public-PDF-regression"
# These short expressions were transcribed from physical page 4. The parser
# must keep the LaTeX groups intact. Stripping braces hides baseline errors.
RHO = r"\rho(da,d\omega)=\delta(a-\hat{f}(\omega))dad\omega"
EQ3 = (r"\Vert f\Vert_{\mathcal{B}_{p}}=\inf_{\rho}(\mathbb{E}_{\rho}"
       r"[|a|^{p}(\Vert\mathbf{b}\Vert_{1}+|c|)^{p}])^{1/p},1\le p\le+\infty")
MAXIMUM = (r"\inf_{\rho}\max_{(a,\mathbf{b},c)\in\operatorname{supp}(\rho)}"
           r"|a|(\Vert\mathbf{b}\Vert_{1}+|c|)")
OLD_MAX = (r"\inf_{\rho}\max_{(a,\mathbf{b},c)\in}\operatorname{supp}_{(\rho)}"
           r"|a|(\Vert \mathbf{b}\Vert_{1}+|c|)")
EDGE = f'[data-src="{A}"][data-dst="{B}"]'


def passed(message):
    print(f"PASS {message}", flush=True)


def fixture(path, digest):
    if not path.is_file() or path.stat().st_size > 1024 * 1024:
        raise ValueError("Expected an unmodified public PDF under 1 MiB")
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError("PDF hash mismatch. Verify the exact published version and bytes.")
    return data


def compact(text):
    return re.sub(r"\s+", "", text)


def simplify(tex):
    """Keep math tokens in order. Ignore only LaTeX typesetting variants."""
    tex = re.sub(r"\\(?:left|right|displaystyle|textstyle|,|;|!|:|quad|qquad|\s)", "", tex)
    tex = re.sub(r"\\[lr]?Vert|\\\||‖", "‖", tex)
    tex = re.sub(r"\\[lr]?vert", "|", tex)
    tex = re.sub(r"\\leq?(?![a-z])", "≤", tex)
    tex = tex.replace(r"\gamma", "γ").replace(r"\omega", "ω").replace(r"\nabla", "∇")
    tex = tex.replace(r"\mathcal", "𝒞").replace(r"\mathbb", "𝔹")
    return re.sub(r"[\s{}]", "", tex).rstrip(".,")


def check_prop2(formulas):
    # The test oracle comes from a visual reading of physical page 4, not
    # the formula decoder. This verifies symbols, not the mathematical claim.
    normalized = [simplify(tex) for tex in formulas]
    assert any("f\\inC(X)" in t or "f∈C(X)" in t for t in normalized), "C(X) hypothesis"
    integrals = [t for t in normalized if "γ(f)" in t and r"\int" in t]
    assert any(r"\inf_\hatf" in t and r"\int_𝔹R^d" in t
               and ("‖ω‖_1^2" in t or "‖ω‖^2_1" in t) and
               r"|\hatf(ω)|dω<\infty" in t for t in integrals), "Extension / Fourier moment hypothesis"
    assert EQ4 in normalized, "Inequality (4)"


def check_barron(formulas):
    for expr in (RHO, EQ3, MAXIMUM):
        assert compact(expr) in [compact(t) for t in formulas], expr


def maximum_row(record):
    rows = [f for f in record["math"] if f["page"] == 4 and f.get("context") == "norm (3) becomes"]
    assert len(rows) == 1 and rows[0]["display"]
    return rows[0]


def check_limits(card):
    # Confirm the browser's rendered MathML tree puts the *entire* support
    # under max, distinct from the measure below inf and the factor on its right.
    limits = card.locator(".katex munder").evaluate_all(
        "nodes => nodes.map(n => Array.from(n.children, e => e.textContent))")
    limits = [[compact(t.replace('\u2061', '')) for t in row] for row in limits]
    assert ["inf", "ρ"] in limits and ["max", "(a,b,c)∈supp(ρ)"] in limits, limits


class Reader:
    def __init__(self, page, root, binary):
        self.page, self.root, self.binary = page, root, binary
        self.papers = root / "library" / "Papers"
        self.server, self.origin = None, ""
        self.failures = []
        page.set_default_timeout(TIMEOUT)
        page.on("pageerror", lambda err: self.failures.append("browser exception"))
        page.context.route("**/*", self.route)

    def route(self, route):
        u = urlsplit(route.request.url)
        if u.scheme in {"blob", "data"}:
            return route.continue_()
        if u.scheme != "http" or u.netloc != self.origin:
            self.failures.append("non-local request")
            return route.abort()
        if u.path == "/api":
            action = route.request.post_data_json["action"]
            if action.startswith(("account-", "plan-")):
                self.failures.append("account or inference attempted")
                return route.abort()
        return route.continue_()

    def start(self):
        env = dict(os.environ, HOME=str(self.root), XDG_CONFIG_HOME=str(self.root),
                   AKASHA_HOME=str(self.root / "library"))
        self.server = subprocess.Popen([str(self.binary), "--native"], env=env,
                                       stdout=subprocess.PIPE, stdin=subprocess.PIPE)
        url = self.server.stdout.readline().decode().strip()
        assert url.startswith("http://127.0.0.1:")
        self.origin = urlsplit(url).netloc
        self.page.goto(url)
        self.page.locator("#mindsvg").wait_for()

    def stop(self):
        if self.server and self.server.poll() is None:
            self.server.stdin.close()
            try:
                assert self.server.wait(timeout=10) == 0
                # The first line starts this loopback session. Any additional
                # output could signal an unrequested native key operation.
                assert self.server.stdout.read() == b"", "Unexpected native pipe traffic during offline reading"
            except subprocess.TimeoutExpired:
                self.server.kill()
                self.server.wait()
                raise

    def restart(self):
        self.stop()
        self.start()

    def click(self, op):
        self.page.locator(f'[data-do="{op}"]:visible').first.click()

    def record(self, key=A):
        return json.loads((self.papers / (key + ".json")).read_text(encoding="utf-8"))

    def upload(self, data, key):
        # Neutral names ensure filename matching cannot supply the identifiers.
        self.click("import")
        self.page.locator("#picker").set_input_files(dict(
            name=("source" if key == A else "target") + ".pdf", mimeType="application/pdf", buffer=data))
        self.click("confirm-import")
        expect(self.page.locator("#modal")).to_contain_text("提取检查", timeout=TIMEOUT)
        expect(self.page.locator("#busy")).to_be_empty()
        self.click("close")
        expect(self.page.locator(f'#rail [data-do="open:{key}"].on')).to_be_visible()
        assert (self.papers / (key + ".source")).read_bytes() == data
        rec = self.record(key)
        assert len(rec["pages"]) == 32 and len(rec["data"]["branches"]) == 7
        return rec

    def export(self, ext):
        self.click("export")
        with self.page.expect_download() as file:
            self.click(ext)
        target = self.root / ("out." + ext)
        file.value.save_as(target)
        self.page.locator("#modal").wait_for(state="hidden")
        return target.read_text(encoding="utf-8")

    def graph(self, matched):
        with self.page.expect_response(
            lambda r: urlsplit(r.url).path == "/api" and r.request.post_data_json.get("action") == "references"
        ) as req:
            self.click("network")
        assert req.value.ok
        response = req.value.json()
        refs = response["matches"]
        assert len(refs[A]) == 23
        assert sum(row["status"] == "unmatched" for row in refs[A]) == (22 if matched else 23)
        results = [r for r in refs[A] if r["label"] == "[15]"]
        assert len(results) == 1, "One numbered reference [15] expected"
        entry = results[0]
        assert entry["page"] == 31 and "1607.01434" in entry["arxiv"]
        assert entry["quote"] and compact(entry["quote"]) in compact(self.record()["pages"][30])
        if matched:
            assert entry["status"] == "matched" and entry["basis"] == "arxiv"
            assert entry["targetID"] == B and entry["version"] == "unspecified"
            assert "1607.01434v4" in response["index"][B]["arxiv"]
            assert not any(r.get("targetID") == A for r in refs.get(B, []) or [])
            mentions = [m for m in entry.get("mentions", []) if m["page"] == 4]
            assert any("Theorem6in[15]" in compact(m["quote"]) for m in mentions)
        else:
            assert entry["status"] == "unmatched" and not entry.get("targetID")
            self.page.locator("#refpanel .rf-tools input").fill("1607.01434")
            unmatched = self.article(entry, "unmatched")
            expect(unmatched.locator(".rf-quote")).to_contain_text("1607.01434")
            expect(unmatched.locator(".rf-edge")).to_have_count(0)
        return entry

    def edge_view(self, entry, center):
        hub = self.page.locator("#hub")
        if hub.input_value() != center:
            hub.select_option(center)
        expect(hub).to_have_value(center)
        peer = B if center == A else A
        group = self.page.locator(f'.netgraph g{EDGE}[data-edge="matched"]')
        expect(group).to_have_count(1)
        expect(self.page.locator(f'.netgraph [data-src="{B}"][data-dst="{A}"]')).to_have_count(0)
        expect(self.page.locator(f'.netgraph [data-peer="{peer}"][data-edge="hint"]')).to_have_count(0)
        line = group.locator("line.directed[marker-end]")
        expect(line).to_have_count(1)
        # Check actual arrow geometry when each endpoint takes the center.
        # An edge labelled A→B but drawn from the hub on both views must fail.
        assert line.evaluate("""(l, [a,b]) => {
            const svg=l.ownerSVGElement;
            const id=/^url\\(#([^)]+)\\)$/.exec(l.getAttribute("marker-end"));
            if (!id || !svg.querySelector("marker#" + id[1] + " path") ||
                getComputedStyle(l).strokeDasharray !== 'none' ||
                getComputedStyle(l).visibility !== 'visible' || l.getTotalLength() < 10) return false;
            const node = key => svg.querySelector('g[data-do$=":' + key + '"] rect').getBBox();
            const dist = (r,x,y) => Math.hypot(x-r.x-r.width/2, y-r.y-r.height/2);
            const near = (key,other,x,y) => dist(node(key),x,y)<dist(node(other),x,y);
            return near(a,b,l.x1.baseVal.value,l.y1.baseVal.value)
                && near(b,a,l.x2.baseVal.value,l.y2.baseVal.value);
        }""", [A, B])
        detail = self.page.locator(f'.netdesc article{EDGE}[data-edge="matched"]')
        for label in ("[15]", "arXiv", "1607.01434v4", "引文未限定版本", "第 31 页"):
            expect(detail).to_contain_text(label)
        assert compact(entry["quote"]) in compact(detail.locator("blockquote").inner_text())
        return group, detail

    def directed_graph(self, entry):
        expect(self.page.locator('#refpanel [data-ref-filter="unmatched"]')).to_have_text("未匹配 22")
        for center, op in ((A, "edge"), (B, "quote"), (B, "page")):
            group, detail = self.edge_view(entry, center)
            if op == "edge":
                # A horizontal SVG line has a zero-height geometric bounding
                # box. Hit the center of its visible stroke with a real click.
                self.page.locator(".netgraph svg").first.scroll_into_view_if_needed()
                x, y = group.locator("line.directed").evaluate("""l=>{
                    const r=l.getBoundingClientRect();
                    return [r.x+r.width/2,r.y+r.height/2];
                }""")
                self.page.mouse.click(x, y)
            else:
                detail.locator(f'button[data-do^="edge-{op}:"]').first.click()
            expect(self.page.locator(f'#rail [data-do="open:{A}"].on')).to_be_visible()
            expect(self.page.locator("#pg")).to_have_value("31")
            if op != "page":
                mark = self.page.locator("#reader mark")
                assert compact(mark.inner_text()) == compact(entry["quote"])
                self.click("raw")
            self.canvas(31)
            self.graph(True)
        self.edge_view(entry, A)
        passed("graph arrow A to B in both center views, 22 unmatched, no duplicate hint, page-31 links")

    def article(self, entry, status):
        selected = self.page.locator(
            f'article[data-ref-source="{A}"][data-ref-key="{entry["key"]}"][data-ref-status="{status}"]')
        selected.first.wait_for()
        return selected.first

    def canvas(self, number):
        expect(self.page.locator("#pg")).to_have_value(str(number))
        self.page.wait_for_function("""() => {
            const c=document.querySelector('#reader canvas');
            if (!c || c.width < 320) return false;
            const p=c.getContext('2d').getImageData(0,0,c.width,c.height).data;
            for (let i=0;i<p.length;i+=100) if (p[i]<90 && p[i+3]>240) return true;
            return false;
        }""")

    def backlinks(self, entry):
        for op, number in [("quote", 31), ("mention", 4), ("page", 31), ("mention-page", 4)]:
            article = self.article(entry, "matched")
            expect(article).to_have_attribute("data-ref-target", B)
            expect(article).to_contain_text("1607.01434v4")
            expect(article).to_contain_text("引文未限定版本")
            expect(article.locator(".rf-edge")).to_have_count(1)
            selector = f'[data-ref-act="{op}"]'
            if number == 4:
                selector += '[data-ref-page="4"]'
                article = article.locator(".rf-mention").filter(has_text="Theorem 6")
            article.locator(selector).first.click()
            expect(self.page.locator("#pg")).to_have_value(str(number))
            expect(self.page.locator(f'#rail [data-do="open:{A}"].on')).to_be_visible()
            if op in ("quote", "mention"):
                mark = self.page.locator("#reader mark")
                mark.wait_for()
                if number == 31:
                    assert compact(mark.text_content()) == compact(entry["quote"])
                else:
                    assert "Theorem6in[15]" in compact(mark.text_content())
                self.click("raw")
            self.canvas(number)
            self.graph(True)
        passed("physical pages 31 and 4, exact quote and theorem mention highlights, PDF image backlinks")

    def correct_link(self, entry):
        article = self.article(entry, "matched")
        article.locator('[data-ref-act="correct"]').click()
        article.locator('[data-ref-act="ignore"]').click()
        expect(self.article(entry, "corrected")).to_have_attribute("data-ref-target", "")
        expect(self.page.locator(f".netgraph g{EDGE}")).to_have_count(0)
        self.restart()
        expect(self.page.locator(f'#rail [data-do="open:{A}"].on')).to_be_visible()
        self.click("network")
        changed = self.article(entry, "corrected")
        expect(changed).to_contain_text("已忽略")
        expect(self.page.locator(f".netgraph g{EDGE}")).to_have_count(0)
        changed.locator('[data-ref-act="correct"]').click()
        changed.locator('[data-ref-act="reset"]').click()
        expect(self.article(entry, "matched")).to_have_attribute("data-ref-target", B)
        self.edge_view(entry, A)
        passed("ignore and restore reference after restarting service")

    def formula(self):
        self.click("formulas")
        page_field = self.page.locator("#mathPage")
        page_field.wait_for()
        page_field.evaluate("e=>{e.value='4'; e.dispatchEvent(new Event('change',{bubbles:true}))}")
        card = self.page.locator('[data-eq-number="4"]:visible').first
        card.wait_for()
        return card

    def close_overlay(self):
        if self.page.locator("#modal").is_visible():
            self.click("close")
        if self.page.locator('#drawer [data-do="close-drawer"]').is_visible():
            self.click("close-drawer")

    def migrate_layout(self):
        # Simulate pre-index storage using only this temporary public fixture.
        # The service is stopped while this test changes its disposable copy.
        self.stop()
        old = self.record()
        for name in ("mathVersion", "math", "mathClipped", "localTitle"):
            old.pop(name, None)
        assert old["note"] == NOTE
        path = self.papers / (A + ".json")
        path.write_text(json.dumps(old, ensure_ascii=False), encoding="utf-8")
        self.start()
        expect(self.page.locator(f'#rail [data-do="open:{A}"].on')).to_be_visible()
        self.page.wait_for_function("() => !!document.getElementById('mindsvg')")
        updated = self.record()
        assert updated.get("mathVersion") == 2 and updated.get("math"), "Expected automatic index"
        for name in ("pages", "note", "chat", "data", "mode"):
            assert updated.get(name) == old.get(name), f"Migration changed {name}"
        check_prop2([v["tex"] for v in updated["math"] if v["page"] == 4])
        check_barron([v["tex"] for v in updated["math"] if v["page"] == 4])
        passed("simulated unindexed record rebuilt automatically without changing text, note or analysis")

    def check_proof_views(self, data):
        nodes = data["data"]["branches"][3]["items"]
        pos = next(i for i, x in enumerate(nodes) if x["page"] == 4 and x["title"] == "Proposition 2")
        self.click(f"branch:3:{pos}")
        proof = self.page.locator(f"#drawer #itm-3-{pos}")
        expect(proof).to_contain_text("Proposition 2")
        expect(proof).to_contain_text("不确定性")
        expect(proof).to_contain_text("原句命中")
        tokens = proof.locator(".katex annotation").all_text_contents()
        assert EQ4 in [simplify(t) for t in tokens]
        self.click("close-drawer")
        self.click("evidence-table")
        self.click("build-table")
        row = self.page.locator(".matrix tbody tr").filter(has_text="Proposition 2").first
        row.wait_for()
        tokens = row.locator(".katex annotation").all_text_contents()
        assert EQ4 in [simplify(t) for t in tokens]
        with self.page.expect_download() as download:
            self.click("table-export")
        target = self.root / "evidence.md"
        download.value.save_as(target)
        table = target.read_text(encoding="utf-8")
        assert NOTE not in table
        assert EQ4 in [simplify(t) for t in re.findall(r"\$([^$\n]+)\$", table)]
        if self.page.locator("#modal").is_visible():
            self.click("close")
        passed("equation (4) through map node, proof, two-paper evidence table and table Markdown")

    def check_math(self):
        data = self.record()
        assert data.get("mathVersion") == 2 and data["math"]
        assert "Weinan" in data["pages"][0] and "∗" in data["pages"][0]
        assert not any(v["page"] == 1 for v in data["math"]), "Author and footnote false positives"
        check_barron([v["tex"] for v in data["math"] if v["page"] == 4 and v["display"]])
        maximum = maximum_row(data)
        assert maximum["confidence"] == "low" and maximum["reason"]
        in_prop = [v for v in data["math"] if v["page"] == 4 and v.get("context") == "Proposition 2"]
        check_prop2([v["tex"] for v in in_prop])
        assert any(not v["display"] and "C(X)" in v["tex"] for v in in_prop)
        assert any(v["display"] and v.get("number") == "4" for v in in_prop)
        assert any(v["confidence"] == "low" and v.get("reason") for v in data["math"])
        self.check_proof_views(data)
        card = self.formula()
        tex = card.get_attribute("data-tex")
        expect(card.locator(".katex").first).to_be_visible()
        expect(card).to_contain_text("Proposition 2")
        expect(card).to_contain_text("待核验")
        if any(v["confidence"] == "low" and v["page"] == 4 for v in data["math"]):
            expect(self.page.locator(".eq-doubt").first).to_contain_text("低置信")
        formulas = self.page.locator("[data-tex]").evaluate_all("xs=>xs.map(x=>x.dataset.tex)")
        check_prop2(formulas)
        check_barron(formulas)
        assert simplify(tex) == EQ4
        self.page.locator(".eqreading summary").click()
        rich = self.page.locator(".eqreading .prose")
        rich.locator(".katex").first.wait_for()
        check_prop2(rich.locator('.katex annotation[encoding="application/x-tex"]').all_text_contents())
        self.page.locator(".eqreading summary").click()
        card.locator("[data-eq-go]").first.click()
        self.canvas(4)
        box = self.page.locator(".formula-box:visible").first
        box.wait_for()
        # The source formula extends over x ≈ 217..395 at y ≈ 631 pt on a
        # 612 × 792 pt page. Check geometry independently of the PDF decoder.
        dims = box.evaluate("""e=>{
            const r=e.getBoundingClientRect(), c=document.querySelector('#reader canvas').getBoundingClientRect();
            return [(r.left-c.left)/c.width,(r.right-c.left)/c.width,
                    (r.top-c.top)/c.height,(r.bottom-c.top)/c.height];
        }""")
        x1, x2, y1, y2 = dims
        assert .28 < x1 < .39 and .60 < x2 < .94 and .76 < y1 < .804 and .79 < y2 < .84, dims
        passed("Proposition 2 inline hypothesis, Fourier moment, equation (4) terms and page-4 highlight geometry")
        self.click("tab:map")
        md = self.export("md")
        assert tex in md and "$" in md and NOTE in md
        assert "参考文献匹配" in md and "1607.01434" in md and "31" in md
        md = md.split("### PDF 第 4 页", 1)[1].split("### PDF 第 ", 1)[0]
        mdformulas = re.findall(r"\$\$(.*?)\$\$|(?<!\$)\$([^$\n]+)\$", md, re.DOTALL)
        check_prop2([display or inline for display, inline in mdformulas])
        check_barron([display for display, inline in mdformulas if display])
        html = self.export("html")
        assert NOTE not in html
        offline = self.page.context.new_page()
        try:
            offline.set_content(html, timeout=TIMEOUT)
            blocks = offline.locator('.katex annotation[encoding="application/x-tex"]').all_text_contents()
            check_prop2(blocks)
            check_barron(blocks)
            eq = offline.locator('#formulas [data-eq-number="4"]').filter(has_text="Proposition 2")
            expect(eq.first).to_have_attribute("data-tex", tex)
            expect(offline.locator('#formulas h3[id^="math-p4-"]').first).to_contain_text("第 4 页")
            assert not offline.locator("script").count()
        finally:
            offline.close()
        passed("Markdown formula text, rendered offline HTML, private note boundary")
        self.check_barron_boxes()
        self.edit_maximum()
        # Leave the equation-(4) revert as the final action so check_cross_edit
        # exercises reference editing without an intervening reload.
        self.edit_formula(tex)

    def check_barron_boxes(self):
        # Normalized bounds estimated from physical page 4 in the public PDF.
        # Confirm the actual overlay in CSS pixels relative to the canvas.
        for tex, expected in ((RHO, (.385, .098, .229, .019)),
                              (EQ3, (.294, .191, .407, .031)),
                              (MAXIMUM, (.379, .266, .238, .025))):
            self.formula()
            cards = self.page.locator("#content .eqcard")
            selected = [c for c in cards.all() if compact(c.get_attribute("data-tex")) == compact(tex)]
            assert len(selected) == 1, tex
            item = selected[0]
            expect(item.locator(".eqtex .katex-display")).to_be_visible()
            if tex == MAXIMUM:
                expect(item.locator(".eqhead")).to_contain_text("低置信")
                check_limits(item)
            item.locator("[data-eq-go]").click()
            self.canvas(4)
            relative = self.page.locator(".formula-box:visible").evaluate("""e=>{
                const r=e.getBoundingClientRect();
                const c=document.querySelector('#reader canvas').getBoundingClientRect();
                return [(r.left-c.left)/c.width,(r.top-c.top)/c.height,r.width/c.width,r.height/c.height];
            }""")
            assert all(abs(v-w) < .010 for v, w in zip(relative, expected)), relative
        passed("no author/footnote candidates on page 1, rho, (3) and max display boxes plus MathML limits on page 4")

    def edit_maximum(self):
        self.formula()
        card = self.page.locator(".eqcard").filter(has_text="norm (3) becomes")
        expect(card).to_have_count(1)
        original = card.get_attribute("data-tex")
        assert compact(original) == MAXIMUM
        # Deliberately distinct but mathematically equivalent typesetting.
        revised = original.replace(r"\max_", r"\max\limits_")
        assert revised != original
        card.locator("[data-eq-edit]").click()
        self.page.locator("#editTex").fill(revised)
        self.click("eq-save")
        self.page.locator("#modal").wait_for(state="hidden")
        expect(card).to_have_attribute("data-tex", revised)
        self.restart()
        self.formula()
        expect(card).to_have_attribute("data-tex", revised)
        expect(card.locator(".eqhead")).to_contain_text("用户修订")
        check_limits(card)
        current = self.record()
        row = maximum_row(current)
        assert current["note"] == NOTE and row["tex"] == original and row["edit"] == revised
        card.locator("[data-eq-edit]").click()
        expect(self.page.locator("#editTex")).to_have_value(revised)
        expect(self.page.locator("#modal")).to_contain_text(original)
        self.click("close")
        passed("low-confidence max revision survives service restart with original LaTeX and note")

        # Regression fixture for a user who edited this row with the old
        # parser. Simulate only the fields being migrated, in a stopped,
        # disposable library. This is not a user's library or a full 1.4.0 run.
        self.stop()
        current["mathVersion"] = 1
        row["tex"] = OLD_MAX
        current["math"][:0] = [
            dict(tex=r"E^{\ast 1,2,3}", raw="E ∗1,2,3", display=False,
                 confidence="candidate", reason="旧版", context="Weinan",
                 page=1, box=[.38883, .22089, .05279, .01803]),
            dict(tex=r"\ast", raw="∗", display=False, confidence="candidate", reason="旧版",
                 page=1, box=[.1498, .84048, .00597, .00845]),
        ]
        (self.papers / (A + ".json")).write_text(json.dumps(current, ensure_ascii=False), encoding="utf-8")
        self.start()
        self.formula()
        expect(card).to_have_attribute("data-tex", revised)
        expect(card.locator("code[data-local-tex]")).to_have_text(original)
        expect(card.locator("code[data-previous-tex]")).to_have_text(OLD_MAX)
        updated = self.record()
        assert updated["mathVersion"] == 2
        assert not any(t["page"] == 1 for t in updated["math"])
        row = maximum_row(updated)
        assert row["previousTex"] == OLD_MAX and row["edit"] == revised and row["tex"] == original
        assert row["confidence"] == "low"
        for key in ("pages", "note", "chat", "data", "mode"):
            assert updated.get(key) == current.get(key)
        self.restart()
        self.formula()
        expect(card.locator(".eqhead")).to_contain_text("用户修订")
        assert self.record() == updated, "Second opening silently changed the indexed paper"
        md = self.export("md")
        assert NOTE in md
        section = md.split("### PDF 第 4 页", 1)[1].split("### PDF 第 ", 1)[0]
        assert "用户修订" in section and "\n$$\n" + revised + "\n$$" in section
        assert "升级前候选" in section and OLD_MAX in section and original in section
        html = self.export("html")
        assert NOTE not in html
        offline = self.page.context.new_page()
        try:
            offline.set_content(html, timeout=TIMEOUT)
            exported = offline.locator('#formulas [data-tex]').filter(has_text="norm (3) becomes")
            expect(exported).to_have_attribute("data-tex", revised)
            expect(exported).to_contain_text("用户修订")
            expect(exported.locator("code[data-local-tex]")).to_have_text(original)
            expect(exported.locator("code[data-previous-tex]")).to_have_text(OLD_MAX)
            check_limits(exported)
            assert not offline.locator("script").count()
        finally:
            offline.close()
        passed("simulated v1 index to v2, previous candidate and revision retained, rendered HTML and Markdown after restart")

    def edit_formula(self, tex):
        card = self.formula()
        card.locator("[data-eq-edit]").first.click()
        field = self.page.locator("#editTex")
        expect(field).to_have_value(tex)
        revised = tex + r"\,"
        field.fill(revised)
        self.click("eq-save")
        self.page.locator("#modal").wait_for(state="hidden")
        expect(card).to_have_attribute("data-tex", revised)
        self.close_overlay()
        self.restart()
        card = self.formula()
        expect(card).to_have_attribute("data-tex", revised)
        card.locator("[data-eq-edit]").first.click()
        self.click("eq-revert")
        self.page.locator("#modal").wait_for(state="hidden")
        expect(self.page.locator('[data-eq-number="4"]:visible').first).to_have_attribute("data-tex", tex)
        self.close_overlay()
        passed("formula correction persisted after restart and original candidate restored")

    def check_cross_edit(self):
        # Editing an equation changed the paper revision. Test the next network
        # edit without reopening the paper, so a stale list row cannot pass.
        entry = self.graph(True)
        article = self.article(entry, "matched")
        article.locator('[data-ref-act="correct"]').click()
        article.locator(".rf-target").select_option(B)
        with self.page.expect_response(
            lambda r: urlsplit(r.url).path == "/api" and r.request.post_data_json.get("action") == "ref-edit"
        ) as write:
            article.locator('[data-ref-act="save"]').click()
        assert write.value.ok, "Reference save failed immediately after a formula edit"
        changed = self.article(entry, "corrected")
        expect(changed).to_have_attribute("data-ref-target", B)
        expect(self.page.locator(f'.netgraph g{EDGE}[data-edge="manual"]')).to_have_count(1)
        changed.locator('[data-ref-act="correct"]').click()
        changed.locator('[data-ref-act="reset"]').click()
        self.article(entry, "matched")
        passed("reference revision synchronized after formula edit with no paper reload")


def run(page, root, binary, docs, only):
    reader = Reader(page, root, binary)
    try:
        reader.start()
        record = reader.upload(docs[0], A)
        assert "Proposition2(Theorem6in[15])" in compact(record["pages"][3])
        assert "arXiv:1607.01434," in compact(record["pages"][30])
        reader.click("memo")
        page.fill("#memo", NOTE)
        reader.click("close-drawer")
        if only in {"all", "refs"}:
            entry = reader.graph(False)
            passed("source only, [15] unresolved with exact original page and excerpt")
        other = reader.upload(docs[1], B)
        for name, paper in (("source",record),("target",other)):
            candidates=paper.get("math", [])
            assert candidates and not paper.get("mathClipped",False)
            pages=[compact(s) for s in paper["pages"]]
            for it in candidates:
                assert compact(it["raw"]) in pages[it["page"]-1]
                x,y,w,h=it["box"]
                assert min(x,y)>=0 and w>0 and h>0 and x+w<=1.00001 and y+h<=1.00001
            print("COUNT",name,len(candidates),"low",sum(it["confidence"]=="low" for it in candidates),flush=True)
        assert "arXiv:1607.01434v4" in compact(other["pages"][0])
        assert "Theorem6." in compact(other["pages"][28]) and "(39)" in other["pages"][28]
        reader.click("open:" + A)
        page.locator(f'#rail [data-do="open:{A}"].on').wait_for()
        passed("neutral filenames, two original public PDFs, 32 physical pages each, seven branches")
        if only in {"all", "refs"}:
            match = reader.graph(True)
            assert match["key"] == entry["key"]
            passed("[15] from 1906.08039v2 to 1607.01434v4 by base identifier, citation version unspecified")
            reader.directed_graph(entry)
            reader.backlinks(entry)
            reader.correct_link(entry)
            reader.click("open:" + A)
            page.locator("#mindsvg").wait_for()
        if only in {"all", "math"}:
            reader.check_math()
            if only == "all":
                reader.check_cross_edit()
            reader.migrate_layout()
        for key, data in zip([A, B], docs):
            assert (reader.papers / (key + ".source")).read_bytes() == data
        state = reader.record()
        assert state["note"] == NOTE and state["pages"] == record["pages"]
        assert state["data"] == record["data"]
        assert not reader.failures, reader.failures
        passed("original PDFs, note, page text and seven-branch analysis preserved, no external or account requests")
    finally:
        reader.stop()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", choices=("chromium", "webkit"))
    parser.add_argument("source", type=Path)
    parser.add_argument("target", type=Path)
    parser.add_argument("--only", default="all", choices=("all", "refs", "math", "import"))
    args = parser.parse_args()
    if not __debug__:
        parser.error("Run without -O to keep assertions active")
    docs = (fixture(args.source, SOURCE), fixture(args.target, TARGET))
    with tempfile.TemporaryDirectory() as d, sync_playwright() as pw:
        temp = Path(d)
        binary = temp / "local-service"
        subprocess.run(["go", "build", "-buildvcs=false", "-o", str(binary), "."], cwd=ROOT, check=True,
                       env=dict(os.environ, GOWORK="off", GOTOOLCHAIN="local", GOPROXY="off"))
        browser = getattr(pw, args.engine).launch(executable_path=os.getenv("AKASHA_" + args.engine.upper()) or None)
        try:
            print("TEST", args.engine, browser.version, args.only, flush=True)
            context = browser.new_context(service_workers="block", viewport={"width": 1440, "height": 940},
                                          accept_downloads=True)
            run(context.new_page(), temp, binary, docs, args.only)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
