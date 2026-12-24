# contrôle indépendant : relit le .wrp et les .p3d, et mesure chaque point ajouté
import struct,re,math,sys,glob
import xml.etree.ElementTree as ET
A='/tmp/orig/mpmissions/dayzOffline.chernarusplus/cfgeventspawns.xml';B=A.replace('orig','srv')
def pos(f): return {e.get('name'):[(float(p.get('x')),float(p.get('z'))) for p in e.findall('pos')] for e in ET.parse(f).getroot()}
a,b=pos(A),pos(B);new={}
for k,v in b.items():
    n=[p for p in v if p not in a.get(k,[])]
    if n: new[k]=n
    o=[p for p in a.get(k,[]) if p not in v]
    if o: print('retirés',k,len(o))
for k in a: assert k in b,k
# modèles
bb={}
for f in glob.glob('/mnt/user-data/uploads/Addons/*.pbo'):
    if 'worlds' in f: continue
    h=open(f,'rb');d=h.read(8<<20);o=0;E=[];pre=''
    while 1:
        e=d.index(b'\0',o);n=d[o:e].decode('latin1');o=e+1;m,_,_,_,sz=struct.unpack('<5I',d[o:o+20]);o+=20
        if m==0x56657273 and n=='':
            while 1:
                e=d.index(b'\0',o);k=d[o:e];o=e+1
                if not k:break
                e=d.index(b'\0',o);v=d[o:e].decode('latin1');o=e+1
                if k==b'prefix':pre=v
            continue
        if n=='':break
        E.append((n,sz))
    for n,sz in E:
        if n.lower().endswith('.p3d'):
            h.seek(o);q=h.read(400)
            if q[:4]==b'ODOL':
                nl=struct.unpack('<I',q[8:12])[0]
                if nl<60: bb[(pre+'\\'+n).lower()]=struct.unpack('<3f',q[12+4*nl+60:12+4*nl+72])
        o+=sz
w=open('/home/claude/wrp/w.wrp','rb').read()
# liste des modèles : plus longue suite de chemins .p3d
i=re.search(rb'(dz\\[^\0]{3,120}\.p3d\0){200}',w,re.I).start()
while w[i-5:i-1].lower()==b'.p3d': i=w.rindex(b'\0',0,i-1)+1
N=[];o=i
while 1:
    e=w.index(b'\0',o);s=w[o:e]
    if not s.lower().endswith(b'.p3d'):break
    N.append(s.decode('latin1').lower());o=e+1
# les objets : enregistrements de 64 octets, on cale sur la suite la plus longue
import numpy as np
best=None
size=len(w)
tail=np.frombuffer(w,dtype=np.uint8)
def rec(off,n): return np.frombuffer(w,dtype=np.dtype([('id','<u4'),('m','<u4'),('t','<f4',12),('e','<u4',2)]),count=n,offset=off)
cnt=struct.unpack('<I',w[i-4:i])[0];print('modèles',cnt,len(N),'tailles',len(bb))
for al in range(64):
    n=(size-al)//64;r=rec(al,n);ok=(r['m']<cnt)&(r['t'][:,9]>-500)&(r['t'][:,9]<16000)&(r['t'][:,11]>-500)&(r['t'][:,11]<16000)&(np.abs(np.hypot(np.hypot(r['t'][:,0],r['t'][:,1]),r['t'][:,2])-1)<1.2)
    k=int(ok.sum()) if len(np.unique(r["m"][ok]))>1500 else 0
    if best is None or k>best[0]: best=(k,al,ok)
k,al,ok=best;r=rec(al,(size-al)//64)[ok];print('objets',k)
T=r['t'];M=r['m'];X=T[:,9];Z=T[:,11]
big=re.compile(r'clutter|decal|\\roads\\(parts|panels|sidewalks|decals)|_grass|footprint')
skip=np.array([bool(big.search(n)) for n in N]);H=np.array([bb.get(n,(-1,0,0)) for n in N])
low=[]
for ev,ps in sorted(new.items()):
    worst=99;wn="rien à 60 m"
    for (x,z) in ps:
        c=np.where((np.abs(X-x)<60)&(np.abs(Z-z)<60)&~skip[M])[0]
        dm=99;nm=''
        for j in c:
            h=H[M[j]];n=N[M[j]];d=math.hypot(X[j]-x,Z[j]-z)
            if h[0]>=0 and not('plants' in n and 'fallen' not in n):
                if h[1]<.1: continue
                R=T[j][:9].reshape(3,3);best=99   # distance au nuage de points de la base de la boîte
                for u in np.linspace(-1,1,21):
                    for v in np.linspace(-1,1,21):
                        p=R[0]*h[0]*u+R[2]*h[2]*v
                        best=min(best,math.hypot(X[j]+p[0]-x,Z[j]+p[2]-z))
                d=best
            if d<dm: dm,nm=d,n
        if dm<worst: worst,wn=dm,nm
    print(f'{ev:42} {len(ps):3} points | obstacle le plus proche, au pire : {worst:.1f} m ({wn})')
allp=[(k,p) for k,v in b.items() for p in v]
for k,v in new.items():
    m=min(math.dist(p,q) for p in v for (kk,q) in allp if not(kk==k and q==p)); print(k,'distance mini à un autre point :',round(m),'m')
print('--- essai sur des points connus')
for (x,z) in [(4905.3,7563.1),(14022.3,14791.8),(13892.7,2880.6),(5002.5,8213.3)]+new['VehicleTractor'][:3]+new['VehicleDayzexpansionbundle_Helicos'][:3]:
    d=np.hypot(X-x,Z-z);q=np.where(~skip[M])[0];j=q[np.argsort(d[q])[:3]];print(x,z,[(round(float(d[i]),1),N[M[i]]) for i in j])
