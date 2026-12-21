#!/usr/bin/env python3
"""Synthetic layout regression with real UI downloads. No accounts or papers.

python3 tests/inline142.py chromium --baseline /path/to/1.4.1/AkashaSource
python3 tests/inline142.py webkit --screenshots /tmp/inline142
Use the matching Playwright engine and the test setup described in e2e.md.
The optional old tree is checked before it is built. It is measured, then
the same run is required to pass with the current code.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import expect, sync_playwright
from offline import ROOT, TIMEOUT, session, upload

BASELINE_SHA = "f192b45200894c75e5a9ce43fd33dd45259d8dc10685f384f12e5b9b4ec0ae07"
SHORT = [r"x", r"x_i^2", r"\rho", r"\alpha_i", r"\beta^2",
         r"\gamma_j^3", r"u_{i_k}^{2^m}", r"H^1", r"\mathbb{R}^d", r"1"]
LINE = "正文起点，" + "、".join("$" + t + "$" for t in SHORT) + "，正文终点。"
# Each is a single unbreakable run, without binary operators or whitespace.
INLINE = "A" + 136 * "w" + "Z"
DISPLAY = "P" + 140 * "v" + "Q"
HEADING = "H" + 106 * "m" + "T"
LONG = [INLINE, DISPLAY, HEADING]
SENTINELS = ["正文起点", "正文终点", "行内起点", "行内终点", "独立起点", "独立终点", "推理开头", "推理结尾"]
PRIVATE = "SYNTHETIC-NOTE-NOT-IN-HTML"
QUOTE = "这是用于本地排版回归的合成材料。"


def baseline_root(value):
    root = Path(value)
    if not root.is_dir() or root.is_symlink():
        raise argparse.ArgumentTypeError("Use the unmodified AkashaSource directory from 1.4.1")
    h = hashlib.sha256()
    for path in sorted(root.rglob("*")):
        if path.is_symlink() or not (path.is_dir() or path.is_file()):
            raise argparse.ArgumentTypeError("Unexpected files in baseline")
        if path.is_file() and path.name != ".DS_Store":
            h.update(path.relative_to(root).as_posix().encode() + b"\0" + hashlib.sha256(path.read_bytes()).digest())
    if h.hexdigest() != BASELINE_SHA:
        raise argparse.ArgumentTypeError("Expected the exact source files from Akasha-Source-1.4.1.zip")
    return root.resolve()


def fixture():
    ids = ("origin", "idea", "method", "proof", "result", "future", "related")
    base = dict(page=1, source=r"引用 $x_i^2$", quote=QUOTE, basis="原文")
    branches = [
        dict(id=k, label=r"条件 $\rho$", items=[dict(base, title="测试", body=LINE)]) for k in ids
    ]
    branches[3]["items"] = [
        dict(base, title=r"短式 $x_i^2$", body=LINE, step=r"令 $x$ 固定", assumption=r"条件 $\rho$",
             reason="推理开头，" + LINE + "推理结尾", uncertainty=r"复核 $\alpha_i$"),
        dict(base, title="长标题 $" + HEADING + "$", body="行内起点 $" + INLINE + "$ 行内终点。"),
        dict(base, title="独立公式", body="独立起点 $$" + DISPLAY + "$$ 独立终点。"),
    ]
    return dict(title="离线排版验证", shortTitle=r"测试 $x$", summary=LINE, branches=branches)


def seed(page, click):
    # The guard in offline.session blocks account, inference and off-site calls.
    # Permit only the additional local commit of this synthetic JSON.
    def apply_only(route):
        data = route.request.post_data_json
        if (route.request.url == page.url.partition("#")[0].rstrip("/") + "/api" and
                data.get("action") == "apply" and data.get("mode") == "manual"):
            return route.continue_()
        return route.fallback()

    page.route("**/api", apply_only)
    upload(page, click, "synthetic.txt", "text/plain", (QUOTE * 8).encode())
    click("manual:result")
    page.fill("#rawjson", json.dumps(fixture(), ensure_ascii=False))
    click("apply")
    expect(page.locator("#confirmation")).to_contain_text("7 个分支")
    click("apply")
    expect(page.locator(".intro .badge")).to_contain_text("手动精读")
    click("memo")
    page.fill("#memo", PRIVATE)
    click("close-drawer")


# A scrollbar painted by macOS is not observable here. Measure scroll range
# and CSS, and test actual glyph positions at both limits, with loaded fonts.
MEASURE = r"""async (root, [short, long, words]) => {
    const tick=()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
    root.getBoundingClientRect();
    await document.fonts.ready;
    await tick();
    const summary={short:0,selfAuto:0,xCount:0,yCount:0,maxX:0,maxY:0,
                   bars:0,moved:0,gutter:0,long:[],missing:[],bad:[],words:[]};
    const all=[...root.querySelectorAll(".katex")];
    // KaTeX struts describe vertical formula bounds even when a visible
    // superscript is positioned outside the prose's normal line box.
    for (const k of all) {
        const struts=[...k.querySelectorAll(".katex-html .base > .strut")];
        for (let n=k; n && n!==root && !n.matches("article,td"); n=n.parentElement) {
            if (getComputedStyle(n).overflowY==="visible" || !n.clientHeight) continue;
            const top=n.getBoundingClientRect().top+n.clientTop;
            const bottom=top+n.clientHeight;
            if (struts.some(s=>{
                const rect=s.getBoundingClientRect();
                return rect.height>0 && (rect.top<top-1.5 || rect.bottom>bottom+1.5);
            })) summary.bad.push("vertical clip in "+n.tagName);
        }
    }
    const tex=k=>k.querySelector("annotation[encoding='application/x-tex']")?.textContent.trim();
    const getStyle=n=>getComputedStyle(n);
    const scrollX=n=>/^(auto|scroll)$/.test(getStyle(n).overflowX);
    const scrollY=n=>/^(auto|scroll)$/.test(getStyle(n).overflowY);
    const xDiff=n=>Math.max(0,n.scrollWidth-n.clientWidth);
    const yDiff=n=>Math.max(0,n.scrollHeight-n.clientHeight);
    const visible=n=>n.getBoundingClientRect().width>0 && n.getBoundingClientRect().height>0;
    for (const k of all) {
        const source=tex(k);
        if (!short.includes(source)) continue;
        summary.short++;
        if (!visible(k)) summary.missing.push("empty short "+source);
        const x=xDiff(k), y=yDiff(k);
        if (scrollX(k)||scrollY(k)) {
            summary.selfAuto++;
            if (k.offsetWidth-k.clientWidth>1 || k.offsetHeight-k.clientHeight>1) summary.gutter++;
            k.scrollLeft=20; k.scrollTop=20;
            if (k.scrollLeft || k.scrollTop) summary.moved++;
            k.scrollLeft=0; k.scrollTop=0;
        }
        if (x&&scrollX(k)) summary.xCount++;
        if (y&&scrollY(k)) summary.yCount++;
        if (scrollX(k)) summary.maxX=Math.max(summary.maxX,x);
        if (scrollY(k)) summary.maxY=Math.max(summary.maxY,y);
        // No extra range on a new inline wrapper either. A panel's vertical
        // scrollbar and the table's own horizontal scrollbar are deliberate.
        for (let el=k;el && el.matches("span,p,h3,b,dd,small");el=el.parentElement) {
            if ((scrollX(el)&&xDiff(el)) || (scrollY(el)&&yDiff(el))) {
                summary.bars++;
                break;
            }
        }
    }
    for (const t of short) if (!all.some(k=>tex(k)===t)) summary.missing.push(t);
    // Non-math context must remain visible outside the formula scrollers.
    const walker=document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n; n=walker.nextNode();) {
        if (n.parentElement.closest(".katex")) continue;
        for (const word of words) {
            const i=n.data.indexOf(word);
            if (i===-1) continue;
            const range=document.createRange();
            range.setStart(n,i); range.setEnd(n,i+word.length);
            const r=range.getBoundingClientRect();
            const column=n.parentElement.closest("td,article") || root;
            const bounds=column.getBoundingClientRect();
            if ([...range.getClientRects()].some(line=>line.left<bounds.left-1.5 || line.right>bounds.right+1.5)
                || n.parentElement.closest(".math-scroll,.katex-display")) {
                summary.bad.push("surrounding prose exceeds column or inside formula "+word);
            }
            if (r.width>0 && r.height>0) summary.words.push(word);
        }
    }
    const side=(k,end)=>{
        const html=k.querySelector(".katex-html");
        const w=document.createTreeWalker(html,NodeFilter.SHOW_TEXT);
        const text=[];
        for (let n; n=w.nextNode();) if (n.data.trim()) text.push(n);
        const target=text[end?text.length-1:0], off=end?target.length-1:0;
        const range=document.createRange();
        range.setStart(target,off); range.setEnd(target,off+1);
        return {r:range.getBoundingClientRect(),char:target.data[off]};
    };
    for (const t of long) {
        const k=all.find(x=>tex(x)===t);
        if (!k) {summary.missing.push("long "+t[0]);continue}
        const entry={kind:t[0], range:0, moved:0, start:false, end:false};
        const hidden=[];
        let scroller;
        for (let n=k; n && n!==root; n=n.parentElement) {
            if (getStyle(n).overflowX!=="visible" && n.clientWidth>0) hidden.push(n);
            if (!scroller && scrollX(n) && xDiff(n)>1) scroller=n;
        }
        // Clipping the article and making the entire reading pane overflow
        // does not count as a usable formula. Use both the clipping ancestors
        // and the actual content column as bounds.
        const column=k.closest("td, .prose, h3, dd")||root;
        const fits=end=>{
            const {r,char}=side(k,end);
            if (char!==t[end?t.length-1:0] || r.width<1 || r.height<1) return false;
            const item=k.closest("article");
            const bounds=[...hidden,column];
            if (item) bounds.push(item);
            return bounds.every(n=>{
                const b=n.getBoundingClientRect();
                const x=b.left+n.clientLeft;
                return r.left>=x-1.5 && r.right<=x+n.clientWidth+1.5;
            });
        };
        if (scroller) {
            entry.host=scroller.className||scroller.tagName;
            scroller.focus({preventScroll:true});
            entry.focusable=scroller.tabIndex>=0 && document.activeElement===scroller;
            entry.range=xDiff(scroller);
            scroller.scrollLeft=0;
            await tick();
            entry.start=fits(false);
            scroller.scrollLeft=scroller.scrollWidth;
            await tick();
            entry.moved=Math.round(scroller.scrollLeft);
            entry.end=fits(true);
            scroller.scrollLeft=0;
        } else {
            entry.start=fits(false); entry.end=fits(true);
            entry.wrap=side(k,true).r.top>side(k,false).r.top+2;
        }
        summary.long.push(entry);
    }
    return summary;
}"""


def capture(root, name, old, shots):
    tag = "" if old else "-after"
    engine = root.page.context.browser.browser_type.name
    def save(locator, label):
        locator.screenshot(path=shots / f"{engine}-{label}{tag}.png")
    if "evidence" in name:
        save(root.locator("tbody tr").filter(has_text="短式").first, name)
    else:
        save(root.locator("#it3-0" if name.startswith("offline") else "#itm-3-0"), name)
    if name == "map-detail":
        article = root.locator("#itm-3-1")
        save(article, "long-start")
        article.locator(".math-scroll,.katex").evaluate_all("els=>els.forEach(e=>e.scrollLeft=e.scrollWidth)")
        save(article, "long-end")


def check(page, selector, name, old, shots):
    root = page.locator(selector)
    root.wait_for()
    data = root.evaluate(MEASURE, [SHORT, LONG, SENTINELS])
    print("MEASURE", name, "short", data["short"], "selfAuto", data["selfAuto"],
          "x/y overflow count", data["xCount"], data["yCount"],
          "max px", data["maxX"], data["maxY"], "wrapper or self range", data["bars"],
          "movable", data["moved"], "gutter", data["gutter"],
          "long", [(x["kind"], x["moved"], x["start"], x["end"]) for x in data["long"]], flush=True)
    assert data["short"] >= len(SHORT) and not data["missing"], (name, data)
    assert not (set(SENTINELS) - set(data["words"])), (name, data)
    if not old:
        assert not data["bad"], (name, data)
        assert data["selfAuto"] == data["bars"] == data["moved"] == data["gutter"] == 0, (name, data)
        for case in data["long"]:
            assert case["start"] and case["end"], (name, case)
            if case["range"]:
                assert case["focusable"], (name, case)
            assert (case["moved"] > 10 and abs(case["moved"]-case["range"]) <= 2) or case.get("wrap"), (name, case)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"), name
    if not old and name in ("map-detail", "offline-map-detail", "offline-evidence-table"):
        # Use an actual trusted Playwright arrow event on a focusable formula.
        inline = root.locator(".math-scroll").filter(has_text=INLINE).first
        inline.scroll_into_view_if_needed()
        inline.evaluate("e=>e.scrollLeft=0")
        inline.press("ArrowRight")
        page.wait_for_function("e=>e.scrollLeft>0", arg=inline.element_handle(), timeout=5000)
        print("KEY", name, "ArrowRight moved the focused formula", flush=True)
        inline.evaluate("e=>e.scrollLeft=0")
    if shots:
        capture(root, name, old, shots)


def downloaded(page, click, op, dest):
    with page.expect_download() as dl:
        click(op)
    dl.value.save_as(dest)
    html = dest.read_text(encoding="utf-8")
    assert PRIVATE not in html and "<script" not in html.lower()
    # Parse the actual exported bytes with scripts disabled by the export CSP.
    exported = page.context.new_page()
    exported.set_default_timeout(TIMEOUT)
    requests = []
    url = dest.resolve().as_uri()
    def local_only(route):
        if route.request.url == url and route.request.is_navigation_request():
            return route.continue_()
        requests.append(1)
        return route.abort()
    exported.route("**/*", local_only)
    exported.goto(url)
    exported.evaluate("document.fonts.ready")
    assert "default-src 'none'" in html and "data:font" in html
    assert exported.evaluate("document.fonts.check('16px KaTeX_Main')")
    assert not requests and exported.locator("script").count() == 0
    return exported, requests


def exercise(browser, binary, root, old, shots):
    with session(binary, browser, root) as (page, guard, click):
        page.set_viewport_size({"width": 1280, "height": 850})
        seed(page, click)
        click("branch:3:1")
        expect(page.locator("#drawer #itm-3-1")).to_contain_text("长标题")
        check(page, "#drawer .dbody", "map-detail", old, shots)
        click("close-drawer")
        click("tab:notes")
        check(page, ".reading #sec3", "notes-and-proof", old, shots)
        click("tab:map")
        click("export")
        exported, requests = downloaded(page, click, "html", root / "notes.html")
        try:
            exported.locator('#mindsvg a[href="#it3-1"]').click()
            expect(exported.locator("#it3-1")).to_be_in_viewport()
            check(exported, "#ch3", "offline-map-detail", old, shots)
            exported.set_viewport_size({"width": 412, "height": 800})
            check(exported, "#ch3", "offline-narrow", old, shots)
            assert not requests
        finally:
            exported.close()
        upload(page, click, "second.txt", "text/plain", ("第二份合成材料，用于表中定位。"*8).encode())
        click("evidence-table")
        click("build-table")
        check(page, "#modal .matrix", "evidence-table", old, shots)
        if not old:
            exported, requests = downloaded(page, click, "table-html", root / "evidence.html")
            try:
                check(exported, ".matrix", "offline-evidence-table", old, shots)
                exported.set_viewport_size({"width": 412, "height": 800})
                check(exported, ".matrix", "offline-evidence-narrow", old, shots)
                assert not requests
            finally:
                exported.close()
        assert not guard.calls and not guard.errors, "network, account or browser error"
        print("PASS", "baseline measured" if old else "inline regression",
              "synthetic, local-only, no account or model requests", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", choices=("chromium", "webkit"))
    parser.add_argument("--baseline", type=baseline_root, help="exact 1.4.1 AkashaSource directory")
    parser.add_argument("--screenshots", type=Path, help="optional directory for synthetic before/after PNGs")
    args = parser.parse_args()
    if not __debug__:
        parser.error("Do not disable assertions.")
    expect.set_options(timeout=TIMEOUT)
    with tempfile.TemporaryDirectory() as output, sync_playwright() as pw:
        options = {"ignore_default_args": ["--hide-scrollbars"]} if args.engine == "chromium" else {}
        browser = getattr(pw, args.engine).launch(executable_path=os.getenv("AKASHA_" + args.engine.upper()) or None,
                                                 **options)
        try:
            for source in [args.baseline, ROOT]:
                if source is None:
                    continue
                old = source == args.baseline
                print("TEST", args.engine, browser.version, "1.4.1" if old else "current", flush=True)
                with tempfile.TemporaryDirectory(dir=output) as temp:
                    path = Path(temp)
                    binary = path / "service"
                    subprocess.run(["go","build","-buildvcs=false","-o",str(binary),"."], cwd=source,
                                   env=dict(os.environ, GOWORK="off", GOFLAGS="", GOENV="off",
                                            GOTOOLCHAIN="local", GOPROXY="off"), check=True)
                    exercise(browser, binary, path, old, args.screenshots)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
