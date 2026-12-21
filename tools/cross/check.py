from pathlib import Path
from hashlib import sha256
from struct import unpack_from
from plistlib import loads
import sys
if not __debug__ or len(sys.argv) != 2:
    sys.exit("Usage: python3 check.py PATH_TO_APP (without -O)")
app=Path(sys.argv[1])
c=app/'Contents'
for helper,exe in [(False,c/'MacOS'/'Akasha'),(True,c/'Helpers'/'AkashaService')]:
 fat=exe.read_bytes()
 info=(c/'Info.plist').read_bytes()
 res=(c/'_CodeSignature'/'CodeResources').read_bytes()
 assert exe.stat().st_mode&0o111 and (helper or loads(info)['CFBundleExecutable']==exe.name)
 assert loads(res)['files2']['Resources/Akasha.icns']['hash2']==sha256((c/'Resources/Akasha.icns').read_bytes()).digest()
 assert unpack_from('>II',fat)==(0xcafebabe,2)
 for ix,cpu in enumerate([0x1000007,0x100000c]):
  arch,sub,off,size,align=unpack_from('>IIIII',fat,8+20*ix)
  assert cpu==arch and off%(1<<align)==0
  t=fat[off:off+size]
  assert len(t)==size and unpack_from('<I',t,4)[0]==cpu
  p=32
  codesig=None
  for i in range(unpack_from('<I',t,16)[0]):
   cmd,n=unpack_from('<II',t,p)
   if cmd==0x1d:codesig=unpack_from('<II',t,p+8)
   p+=n
  st,ln=codesig
  blob=t[st:st+ln]
  magic,length,n=unpack_from('>III',blob)
  assert magic==0xfade0cc0 and length<=len(blob)
  slots={}
  for j in range(n):
   which,pos=unpack_from('>II',blob,12+8*j)
   length=unpack_from('>I',blob,pos+4)[0]
   slots[which]=blob[pos:pos+length]
  cd=slots[0]
  magic,length,version,flags,offset,ident,special,pages,limit,hashlen,hashType,platform,pagebits=unpack_from('>9I4B',cd)
  assert magic==0xfade0c02 and flags&2 and (hashlen,hashType)==(32,2) and limit==st
  assert helper or cd[ident:].split(b'\0')[0].decode()==loads(info)['CFBundleIdentifier']
  for i,data in ([] if helper else [(1,info),(2,slots[2]),(3,res)]):
   assert cd[offset-32*i:offset-32*(i-1)]==sha256(data).digest()
  blocksize=1<<pagebits
  assert pages==(limit+blocksize-1)//blocksize
  for i in range(pages):
   chunk=t[i*blocksize:min((i+1)*blocksize,limit)]
   assert cd[offset+32*i:offset+32*(i+1)]==sha256(chunk).digest(),i
  print('Verified',exe.name,hex(cpu),'ad hoc code signature,',pages,'code pages')
