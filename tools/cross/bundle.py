from pathlib import Path
from struct import pack,unpack_from
import plistlib,os,shutil
build=Path('build3')
app=build/'虚空终端.app'
if app.exists():shutil.rmtree(app)
c=app/'Contents'
(c/'MacOS').mkdir(parents=True,exist_ok=True)
(c/'Helpers').mkdir(exist_ok=True)
(c/'Resources').mkdir(exist_ok=True)
shutil.copyfile('Akasha/native/Akasha.icns',c/'Resources/Akasha.icns')
shutil.copyfile('Akasha/native/Info.plist',c/'Info.plist')
import subprocess
subprocess.run(['bash','Akasha/native/copy-notices.sh',str(c/'Resources')],check=True)
for exe,arches in [(c/'MacOS'/'Akasha',['x86','arm']),(c/'Helpers'/'AkashaService',['service-amd64','service-arm64'])]:
 data=bytearray(16384)
 data[0:8]=pack('>II',0xcafebabe,2)
 for i,arch in enumerate(arches):
  buf=(build/arch).read_bytes()
  assert buf[:4]==b'\xcf\xfa\xed\xfe'
  cpu,sub=unpack_from('<II',buf,4)
  data+=b'\0'*(-len(data)%16384)
  data[8+i*20:28+i*20]=pack('>IIIII',cpu,sub,len(data),len(buf),14)
  data+=buf
 exe.write_bytes(data);exe.chmod(0o755)
