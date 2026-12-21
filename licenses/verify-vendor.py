"""Offline file-integrity check. Supply optional local upstream tarballs to compare originals."""
from pathlib import Path
import base64
import hashlib
import json
import sys
import tarfile

BASE = Path(__file__).resolve().parent
ROOT = BASE.parent
if len(sys.argv) > 2:
    raise SystemExit("Run with no arguments, or supply a local archive directory.")

def check(ok, msg):
    if not ok:
        raise SystemExit("FAIL  " + msg)

files = {p.relative_to(ROOT).as_posix() for p in (ROOT / 'ui/vendor').rglob('*') if p.is_file()}
files.update(['Go-LICENSE', 'ui/icons.js', 'licenses/core-js-LICENSE.txt', 'licenses/sources.json'])
expected = {}
for row in (BASE / 'vendor-sha256.txt').read_text().splitlines():
    digest, path = row.split('  ', 1)
    check(path not in expected, path)
    expected[path] = digest
check(files == expected.keys(), 'unexpected or missing files: ' + str(files.symmetric_difference(expected)))
for path in sorted(files):
    p = ROOT / path
    check(not p.is_symlink() and hashlib.sha256(p.read_bytes()).hexdigest() == expected[path], path)
print(f'OK  {len(files)} local files verified.')
if len(sys.argv) == 1:
    raise SystemExit(0)
sources = json.loads((BASE / 'sources.json').read_text())
for name, meta in sources.items():
    archive = Path(sys.argv[1]) / meta['url'].split('/')[-1]
    blob = archive.read_bytes()
    if 'integrity' in meta:
        check('sha512-' + base64.b64encode(hashlib.sha512(blob).digest()).decode() == meta['integrity'], name)
    else:
        check(hashlib.sha256(blob).hexdigest() == meta['sha256'], name)
    targets = {}
    for path in files:
        if name == 'pdfjs-dist' and path.startswith('ui/vendor/pdfjs/'):
            rel = path[len('ui/vendor/pdfjs/'):]
            if rel == 'NOTICE.txt' or rel.startswith(('standard_fonts/LiberationSans-', 'standard_fonts/LICENSE_LIBERATION')):
                continue
            targets[path] = 'package/' + ('legacy/build/' if rel.endswith('.mjs') else '') + rel
        elif name == 'liberation-fonts-ttf' and path.startswith(('ui/vendor/pdfjs/standard_fonts/LiberationSans-', 'ui/vendor/pdfjs/standard_fonts/LICENSE_LIBERATION')):
            targets[path] = 'liberation-fonts-ttf-' + meta['version'] + '/' + Path(path).name.replace('LICENSE_LIBERATION','LICENSE')
        elif name == 'katex' and path.startswith('ui/vendor/katex/') and not path.endswith('/OFL.txt'):
            rel = path[len('ui/vendor/katex/'):]
            targets[path] = 'package/' + ('' if rel == 'LICENSE' else 'dist/') + rel
        elif name == 'lucide-static' and path == 'ui/vendor/lucide-LICENSE':
            targets[path] = 'package/LICENSE'
        elif name == 'core-js' and path == 'licenses/core-js-LICENSE.txt':
            targets[path] = 'package/LICENSE'
    with tarfile.open(archive, 'r:gz') as tar:
        for path, inner in targets.items():
            member = tar.getmember(inner)
            check(member.isfile() and tar.extractfile(member).read() == (ROOT / path).read_bytes(), path)
    print(f'OK  {name} archive and {len(targets)} unmodified files verified.')
