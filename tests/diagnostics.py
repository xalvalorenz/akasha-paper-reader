"""Synthetic/offline PDF.js regression test. No paper or ChatGPT account needed.

From AkashaSource, install Playwright for Python and its desired browser,
then run python3 tests/diagnostics.py chromium or python3 tests/diagnostics.py webkit.
The optional AKASHA_TEST_BROWSER environment variable overrides executable_path.
"""
import base64
import os
from pathlib import Path
import sys
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread

from playwright.sync_api import sync_playwright


def synthetic_pdf(mode="mixed"):
    # Minimal valid PDF with no external references. Original physical page
    # sequence: long text, image-only, blank, math + table marker + vector rule.
    def stream(content, extra=b''):
        return (b'<< ' + extra + b' /Length %d >>\nstream\n' % len(content) +
                content + b'\nendstream')

    contents = [
        b'BT /F1 8 Tf 16 220 Td (This is a generated example of an ordinary paragraph with enough text.) Tj ET',
        b'q 276 0 0 276 10 10 cm /Im1 Do Q',
        b'',
        b'BT /F1 14 Tf 30 250 Td (Table 1. Fig. 2. x = 3) Tj ET 35 230 m 260 230 l S',
    ]
    if mode == "image":
        contents = [contents[1]]
    elif mode == "empty":
        contents = [contents[2]]
    kids = b" ".join(b"%d 0 R" % (5 + 2 * i) for i in range(len(contents)))
    obj = [
        b'<< /Type /Catalog /Pages 2 0 R >>',
        b'<< /Type /Pages /Count %d /Kids [%s] >>' % (len(contents), kids),
        b'<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
        stream(bytes(range(64)), b'/Type /XObject /Subtype /Image /Width 8 /Height 8 '
               b'/ColorSpace /DeviceGray /BitsPerComponent 8'),
    ]
    for content in contents:
        obj.append(b'<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] '
                   b'/Resources << /Font << /F1 3 0 R >> /XObject << /Im1 4 0 R >> >> '
                   b'/Contents %d 0 R >>' % (len(obj) + 2))
        obj.append(stream(content))
    pdf = b'%PDF-1.4\n'
    xref = b'xref\n0 %d\n0000000000 65535 f \n' % (len(obj) + 1)
    for i, item in enumerate(obj, 1):
        xref += b'%010d 00000 n \n' % len(pdf)
        pdf += b'%d 0 obj\n' % i + item + b'\nendobj\n'
    return pdf + xref + (b'trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n'
                         % (len(obj) + 1, len(pdf)))


class LocalUI(SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(Path(__file__).resolve().parents[1] / 'ui'), **kwargs)

    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path == '/':
            self.send_response(200)
            self.send_header('Content-Type', 'text/html')
            self.end_headers()
            self.wfile.write(b'<!doctype html><title>Offline test</title><body></body>')
        else:
            super().do_GET()

    def guess_type(self, path):
        return 'text/javascript' if path.endswith('.mjs') else super().guess_type(path)


def run(engine, origin):
    external = []
    with sync_playwright() as pw:
        browser = getattr(pw, engine).launch(executable_path=os.getenv('AKASHA_TEST_BROWSER'))
        page = browser.new_page()

        def allow_local(route):
            if route.request.url.startswith(origin):
                return route.continue_()
            external.append(route.request.url)
            return route.abort()

        page.route('**/*', allow_local)
        page.goto(origin)
        result = page.evaluate("""async encoded => {
            const {extractPDF, drawPage} = await import('/pdf.js');
            const {diagnose, diagnosticsHTML, markedText} = await import('/diagnostics.js');
            const decode = data => Uint8Array.from(atob(data), c=>c.charCodeAt(0));
            const bytes = decode(encoded.mixed);
            const file = new File([bytes],'synthetic.pdf',{type:'application/pdf'});
            const p = {...await extractPDF(file),name:file.name};
            const canvas = document.createElement('canvas');
            await drawPage(bytes, 2, canvas, 400);
            document.body.innerHTML = diagnosticsHTML(p);
            const d = diagnose(p);
            const image = diagnose(await extractPDF(new File([decode(encoded.image)], "pic.pdf")));
            const empty = diagnose(await extractPDF(new File([decode(encoded.empty)], "empty.pdf")));
            return {d, visuals:p.visuals, pages:p.pages, rendered:canvas.width,
                jump:document.querySelector('[data-do="diag-page:2"]')?.textContent,
                unknown:diagnose({pages:p.pages}).unknown,
                imageOnly:image.isImageOnly,
                blank:empty.isImageOnly,
                suspect:diagnose({pages:['�','\\uE010','normal']}).suspicious,
                nonPDF:diagnosticsHTML({name:'input.txt',pages:['123']}),
                ink:markedText('<x> a \\nb & c','ab'),
                distinct:markedText('x²','x2')};
        }""", {k: base64.b64encode(synthetic_pdf(k)).decode() for k in ("mixed", "image", "empty")})
        browser.close()
    assert not external, external
    assert result['visuals'] == [0, 1, 0, 2], result
    assert result['pages'][1:3] == ['', ''] and result['rendered'] >= 400, result
    assert result['imageOnly'] and not result['blank'] and not result['d']['isImageOnly'], result
    assert result['jump'] == '第 2 页' and result['unknown'] == 4 and result['suspect'] == 2, result
    assert result['nonPDF'] == '' and result['distinct'] == 'x²', result
    assert result['ink'] == '&lt;x&gt; <mark>a <br>b</mark> &amp; c', result
    for key in ('math', 'table', 'figure', 'raster', 'vector', 'sparse'):
        assert result['d'][key] == 1, result
    assert result['d']['withText'] == 2, result
    print('PASS', engine, 'synthetic PDF, physical page sequence, visual flags, sparse text,'
          ' encoding warnings, safe quote highlight, no external requests')


if __name__ == '__main__':
    with ThreadingHTTPServer(('127.0.0.1', 0), LocalUI) as server:
        worker = Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            run(sys.argv[1] if len(sys.argv) > 1 else 'chromium', 'http://127.0.0.1:%d/' % server.server_port)
        finally:
            server.shutdown()
            worker.join()
