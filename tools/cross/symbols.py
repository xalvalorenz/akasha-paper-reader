import struct,sys
def symbols(path):
 b=open(path,'rb').read()
 pos=32
 for _ in range(struct.unpack_from('<I',b,16)[0]):
  c,size=struct.unpack_from('<II',b,pos)
  if c==2:
   sym,n,strings,lenstr=struct.unpack_from('<IIII',b,pos+8)
   for j in range(n):
    name,typ,section,desc,off=struct.unpack_from('<IBBHQ',b,sym+16*j)
    if typ & 0x0e==0:
     yield b[strings+name:].split(b'\0',1)[0].decode()
  pos+=size
if __name__=='__main__':print('\n'.join(sorted(set(s for path in sys.argv[1:] for s in symbols(path)))))
