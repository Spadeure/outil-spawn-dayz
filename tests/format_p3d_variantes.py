import sys,struct,itertools
sys.path.insert(0,'/home/claude/proto')
from pbo import *
def grab(p,n):
  pre,es,_,_=pbo(p);f=open(p,'rb');r=R(f.read(1<<20))
  while 1:
    a=r.z();m=[r.u() for _ in range(5)]
    if m[0]==0x56657273:
      while r.z(): r.z()
      continue
    if a=='':break
  o=r.o
  for a,m,_,s in es:
    if a.lower().endswith('.p3d'):
      f.seek(o);d=f.read(s)
      if n==0: return a,d
      n-=1
    o+=s
def F(b,o,n): return struct.unpack_from('<%df'%n,b,o)
def I(b,o): return struct.unpack_from('<I',b,o)[0]
U='/mnt/user-data/uploads/221100/'
def tryit(d,fl,fo,ix,tail,ex):
  n=I(d,8);r=R(d,12+4*n+48+24+24+36+36+fl+fo+ex)
  s=r.z()
  if any(ord(c)<32 or ord(c)>126 for c in s): return
  if s:
    r.by();k=r.u()
    if k>2000:return
    for _ in range(k): r.z();r.z()
    r.z()
  r.by();k=r.u()
  if k*4>=1024 or k>5000:return
  r.o+=k*4;r.o+=4+12+ix+4+1
  a,b=r.z(),r.z()
  if any(ord(c)<32 or ord(c)>126 for c in a+b): return
  r.by();k=r.u()
  if k>200:return
  for _ in range(k): r.z()
  r.o+=tail
  o0=r.o
  if d[r.o]==1:
    r.by();c=r.u()
    if c>500:return
    ks=[]
    for _ in range(c):
      t=r.u();ks.append(t);r.z();r.z();r.o+=20
      if t>9:return
      r.o+=8 if t<8 else 32 if t==8 else 4
    bl=r.u()
    if bl>60:return
    for _ in range(bl):
      for _ in range(r.u()): r.o+=4*r.u()
    for _ in range(bl):
      for t in ks:
        if r.u()!=0xffffffff and t not in(8,9): r.o+=24
  elif d[r.o]==0:r.by()
  else:return
  st=[r.u() for _ in range(n)];en=[r.u() for _ in range(n)]
  if all(r.o<=x<y<=len(d) for x,y in zip(st,en)): return s,a,b,min(st)-r.o,len(d)-max(en),n
for p in ('1870481515/Addons/dfood.pbo','2155726353/Addons/TTC_SMG.pbo','2202288946/addons/Grenades.pbo'):
  for i in (0,3):
    a,d=grab(U+p,i);print(a,I(d,4),len(d))
    for c in itertools.product((3,4,5),(16,24,32),(10,11,12,13,14),(0,1),(8,9,10,11,12)):
      try:
        x=tryit(d,*c)
        if x: print('  ',c,x)
      except Exception: pass
