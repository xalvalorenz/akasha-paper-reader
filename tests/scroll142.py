"""Offline 18 × 10 inline KaTeX scroll probe, using the embedded rich() and fonts.

python3 tests/scroll142.py
python3 tests/scroll142.py --baseline /path/to/1.4.1/AkashaSource --output /tmp/scroll-qa
The optional baseline is verified before any of its JavaScript is used. The
second render changes only inline overflow in the 1.4.1 CSS. No server, user
settings, account, PDF or network needed. Written files are synthetic only.
"""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re

from playwright.sync_api import sync_playwright


ROOT = Path(__file__).resolve().parents[1]
UI_141 = "07643464cf7fa7a4674c7f8e6a4e8015e2fb0e7775a946a081fe26e8e826e3a9"
SIZES = [12, 13, 14, 15, 16, 17, 18, 20, 22, 24]
TEX = ["x", "a", "f", r"\rho", r"\alpha", "x_i", r"\rho^2", "x_i^2",
       "y_i^{(1)}", r"p\in\mathbb{N}", r"f \in C(X)", r"\Vert f\Vert_{\mathcal{B}_{p}}",
       r"\frac{a}{b}", r"\int_0^t f(x) dx", r"\hat{x}", r"\sqrt{x}",
       r"\vec{a}", r"\sum_{i=1}^n x_i^2"]


def original(path):
    base = Path(path)
    ui = base / "ui"
    if not ui.is_dir() or ui.is_symlink():
        raise argparse.ArgumentTypeError("Expected an extracted 1.4.1 AkashaSource directory")
    digest = hashlib.sha256()
    for entry in sorted(ui.rglob("*")):
        if entry.is_symlink():
            raise argparse.ArgumentTypeError("Use a clean baseline, without symlinks")
        if entry.is_dir() or entry.name == ".DS_Store":
            continue
        if not entry.is_file():
            raise argparse.ArgumentTypeError("Expected regular files only")
        name = entry.relative_to(base).as_posix().encode()
        digest.update(name + b"\0" + hashlib.sha256(entry.read_bytes()).digest())
    if digest.hexdigest() != UI_141:
        raise argparse.ArgumentTypeError("Expected the unmodified 1.4.1 UI files")
    return ui


def setup(page, ui, variant):
    vendor = ui / "vendor" / "katex"

    def font(match):
        binary = (vendor / match[1]).read_bytes()
        return "url(data:font/woff2;base64," + base64.b64encode(binary).decode("ascii") + ")"

    css = (vendor / "katex.min.css").read_text(encoding="utf-8")
    css = re.sub(r"url\((fonts/[\w.-]+\.woff2)\)", font, css)
    css += "\n" + (ui / "style.css").read_text(encoding="utf-8")
    css += "\n" + (ui / "formula.css").read_text(encoding="utf-8")
    css += "\nbody{display:block;overflow:auto;padding:12px}"
    if variant == "only-visible":
        css += "\n.katex:not(.katex-display .katex){overflow:visible}"
    js = (ui / "app.js").read_text(encoding="utf-8")
    code = js[js.index("const esc ="):js.index("const clip =")]
    code += js[js.index("const mathText ="):js.index("async function api(")]
    code += "\nwindow.renderInline=rich;"
    page.set_content('<!doctype html><meta charset="utf-8"><style>' + css + '</style><div id="test"></div>')
    page.add_script_tag(content=(vendor / "katex.min.js").read_text(encoding="utf-8"))
    page.add_script_tag(content=(ui / "mathtext.js").read_text(encoding="utf-8"))
    page.add_script_tag(content=code)
    page.evaluate("""async ([tex, sizes]) => {
      const row = tex.map(t=>"设 $"+t+"$，").join("");
      document.querySelector('#test').innerHTML = sizes.map(size =>
          '<p style="font-size:'+size+'px">'+renderInline(row)+'</p>').join('');
      document.body.getBoundingClientRect();
      await document.fonts.ready;
      await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
    }""", [TEX, SIZES])
    assert page.locator("#test .katex").count() == len(TEX) * len(SIZES)
    assert page.locator("#test .katex-mathml").count() == len(TEX) * len(SIZES)
    assert page.locator(".math-check").count() == 0


# Scrollbar visibility varies by platform. A real scroll offset, including an
# overlay scrollbar's range, matters more than scrollWidth - clientWidth.
# An ordinary inline element has clientWidth=0 by design. Exclude it from the
# gutter calculation and probe both KaTeX and every formatter-owned wrapper.
PROBE = """() => [...document.querySelectorAll('#test p')].flatMap(p=>
  [...p.querySelectorAll('.katex')].map((k,index)=>{
    const nodes=[];
    for (let el=k;el && el!==p;el=el.parentElement) {
      const style=getComputedStyle(el), rect=el.getBoundingClientRect();
      const metric={selector:el.className, display:style.display, overflow:style.overflow,
                    width:rect.width, height:rect.height, gutterX:0, gutterY:0};
      if(!['inline','contents'].includes(style.display)) {
        const border=prop=>parseFloat(style['border'+prop+'Width'])||0;
        metric.gutterX=Math.max(0,el.offsetHeight-el.clientHeight-border('Top')-border('Bottom'));
        metric.gutterY=Math.max(0,el.offsetWidth-el.clientWidth-border('Left')-border('Right'));
      }
      const left=el.scrollLeft,top=el.scrollTop;
      el.scrollLeft=10000; el.scrollTop=10000;
      metric.dx=el.scrollLeft-left; metric.dy=el.scrollTop-top;
      el.scrollLeft=left; el.scrollTop=top;
      nodes.push(metric);
    }
    return {index,size:parseInt(p.style.fontSize),nodes};
  }))"""


def run(browser, engine, ui, variant, out):
    context = browser.new_context(viewport={"width": 920, "height": 830}, service_workers="block")
    page = context.new_page()
    failures = []

    def deny(route):
        failures.append("external request")
        route.abort()

    page.route("**/*", deny)
    page.on("pageerror", lambda _: failures.append("page exception"))
    try:
        setup(page, ui, variant)
        # Capture the unmodified, settled frame before probing any offsets.
        if out:
            page.screenshot(path=out / f"{engine}-{variant}.png")
        rows = page.evaluate(PROBE)
        assert not failures, failures
        assert [(row["size"], row["index"]) for row in rows] == [
            (size, i) for size in SIZES for i in range(len(TEX))]
        for row in rows:
            row["tex"] = TEX[row["index"]]
            assert row["nodes"][0]["height"] > 0 and row["nodes"][0]["width"] > 0
        moved = [r for r in rows if any(n["dx"] or n["dy"] for n in r["nodes"])]
        gutters = [r for r in rows if any(max(n["gutterX"], n["gutterY"]) > 1 for n in r["nodes"])]
        report = dict(engine=engine, version=browser.version, variant=variant, count=len(rows),
                      movable=len(moved), gutters=len(gutters), samples=rows)
        if out:
            (out / f"{engine}-{variant}.json").write_text(
                json.dumps(report, indent=2, ensure_ascii=False), encoding="utf-8")
        print(engine, browser.version, variant, f"movable={len(moved)}/{len(rows)}",
              f"gutters={len(gutters)}/{len(rows)}", flush=True)
        if variant == "original":
            assert moved, "Old layout did not reproduce scrollable inline math in this environment"
        else:
            assert not moved, moved[:2]
            assert not gutters, gutters[:2]
    finally:
        context.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--baseline", type=original, help="Optional extracted 1.4.1 AkashaSource directory")
    parser.add_argument("--output", type=Path, help="Write only synthetic PNG screenshots and JSON metrics")
    parser.add_argument("engines", nargs="*")
    args = parser.parse_args()
    engines = args.engines or ["chromium", "webkit"]
    if not __debug__ or set(engines) - {"chromium", "webkit"}:
        parser.error("Use chromium and/or webkit without Python optimization")
    if args.output:
        args.output.mkdir(parents=True, exist_ok=True)
    with sync_playwright() as pw:
        for engine in engines:
            options = {"ignore_default_args": ["--hide-scrollbars"]} if engine == "chromium" else {}
            browser = getattr(pw, engine).launch(
                executable_path=os.getenv("AKASHA_" + engine.upper()) or None, **options)
            try:
                if args.baseline:
                    for variant in ("original", "only-visible"):
                        run(browser, engine, args.baseline, variant, args.output)
                run(browser, engine, ROOT / "ui", "current", args.output)
            finally:
                browser.close()


if __name__ == "__main__":
    main()
