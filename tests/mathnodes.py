"""Offline synthetic SVG node regression. Run with installed Playwright browsers.

python3 tests/mathnodes.py chromium
python3 tests/mathnodes.py webkit
Use AKASHA_TEST_BROWSER to provide a browser executable.
Only the production formatter and SVG functions are loaded, no application
startup code, real materials, service, credentials or network access.
"""
import argparse
import base64
import os
from pathlib import Path
import re
from xml.etree import ElementTree as ET

from playwright.sync_api import sync_playwright


SRC = Path(__file__).resolve().parents[1] / "ui"
KATEX = SRC / "vendor" / "katex"


def embed_font(match):
    data = (KATEX / match[1]).read_bytes()
    return "url(data:font/woff2;base64," + base64.b64encode(data).decode("ascii") + ")"


def test(engine):
    if not __debug__:
        raise RuntimeError("Use Python without optimization to keep test assertions enabled.")
    js = (SRC / "app.js").read_text(encoding="utf-8")
    css = (KATEX / "katex.min.css").read_text(encoding="utf-8")
    css = re.sub(r"url\((fonts/[\w.-]+\.woff2)\)", embed_font, css)
    css += "\n" + (SRC / "style.css").read_text(encoding="utf-8")
    code = js[js.index("const svgLabel ="):js.index("function transform()")]
    code += js[js.index("const esc ="):js.index("const clip =")]
    code += js[js.index("const branchNames ="):js.index("const $rail =")]
    code += js[js.index("const mathText ="):js.index("async function api(")]
    code += "\nconst icons={},closedBranches=new Set(); window.draw=mindSvg;"
    with sync_playwright() as p:
        browser = getattr(p, engine).launch(headless=True, executable_path=os.getenv("AKASHA_TEST_BROWSER"))
        page = browser.new_page(viewport={"width": 1200, "height": 720})
        requests = []

        def deny(route):
            requests.append(route.request.url)
            route.abort()

        page.route("**/*", deny)
        page.set_content('<!doctype html><meta charset="utf-8"><style>' + css + '</style><body><main></main></body>')
        page.add_script_tag(content=(KATEX / "katex.min.js").read_text(encoding="utf-8"))
        page.add_script_tag(content=(SRC / "mathtext.js").read_text(encoding="utf-8"))
        page.add_script_tag(content=code)
        examples = ["x₁ ∈ ℝᵈ", "γ(f) < ∞", "∇f(0)", "θᵢ ≤ α", "𝑥ᵢ ∈ ℬₚ", "∥f∥₁ ≤ 1", "A ⊆ B"]
        data = {"title": "xᵢ ∈ ℝᵈ", "branches": [{"label": x, "items": [{"title": x}]} for x in examples]}
        for mode in ("app", "html", "svg"):
            svg = page.evaluate("([d,k])=>draw(d,false,false,k==='app',k!=='svg')", [data, mode])
            if mode == "svg":
                assert "foreignObject" not in svg and "<text" in svg
                assert "x₁" in svg and "γ" in svg
                ET.fromstring(svg)
                continue
            page.evaluate("(s)=>document.querySelector('main').innerHTML=s", svg)
            page.evaluate("() => document.fonts.ready")
            assert page.locator("foreignObject .katex").count() == 15
            assert page.locator(".math-check").count() == 0
            assert page.locator("foreignObject").evaluate_all(
                "(a)=>a.every(x=>x.getBoundingClientRect().width>0&&x.getBoundingClientRect().height>0)"
            )
            # No native scroll target belongs inside a scaled node.
            # Inside a scaled SVG WebKit may clip the left edge of such spans.
            assert page.locator("foreignObject .katex").evaluate_all(
                "(a)=>a.every(x=>getComputedStyle(x).overflow==='visible')"
            )
            page.evaluate("""() => {
              window.selected=null;
              document.querySelector('main').onclick=e =>
                  window.selected=e.target.closest('[data-do]')?.getAttribute('data-do')
            }""")
            page.locator('[data-do="branch:3:0"]').click()
            assert page.evaluate("window.selected") == "branch:3:0"
        assert not requests
        print("PASS", engine, browser.version, "15 KaTeX map labels, active hit boxes, XML fallback, no external requests")
        browser.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("engine", choices=("chromium", "webkit"))
    test(parser.parse_args().engine)
