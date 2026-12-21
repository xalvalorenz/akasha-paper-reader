from symbols import symbols
from pathlib import Path
import re
root=Path('build3')
d={}
for s in sorted(set(symbols('build3/arm.o'))|set(symbols('build3/x86.o'))):
 if s.startswith('_OBJC_'):
  obj=s.split('$')[-1][1:]
  group='objc' if obj=='NSObject' else 'WebKit' if obj.startswith('WK') else 'AppKit' if obj in ['NSAlert','NSApplication','NSWindow','NSMenu','NSMenuItem','NSWorkspace','NSWorkspaceOpenConfiguration','NSOpenPanel','NSSavePanel'] else 'Foundation'
 elif s=='___CFConstantStringClassReference':group='CoreFoundation'
 elif s.startswith(('_kSec','_Sec')):group='Security'
 elif 'objc' in s:group='objc'
 else:continue
 d.setdefault(group,[]).append(s)
for lib,syms in d.items():
 name=f'/System/Library/Frameworks/{lib}.framework/Versions/{"C" if lib in ["AppKit","Foundation"] else "A"}/{lib}' if lib!='objc' else '/usr/lib/libobjc.A.dylib'
 if lib=='objc': syms.extend(['_objc_retainAutorelease','_objc_retainAutoreleaseReturnValue','_objc_autorelease','_objc_retainBlock'])
 (root/'sdk'/f'lib{lib}.tbd').write_text("""--- !tapi-tbd
tbd-version: 4
targets: [ x86_64-macos, arm64-macos ]
install-name: '%s'
exports:
  - targets: [ x86_64-macos, arm64-macos ]
    symbols: [ %s ]
...
"""%(name,', '.join("'"+s+"'" for s in syms)))
