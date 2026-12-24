# carte neuve d'après les réglages actuels : les lieux pleins laissent des objets dehors, au hasard
import glob,random,struct,collections,xml.etree.ElementTree as ET,shutil,os
def make(M,BAD,seed):
  random.seed(seed);T={};E={}
  L=[('types','db/types.xml'),('events','db/events.xml')]+[(f.get('type'),ce.get('folder')+'/'+f.get('name')) for ce in ET.parse(M+'cfgeconomycore.xml').getroot().findall('ce') for f in ce.findall('file')]
  for t,f in L:
    if t=='types':
      for x in ET.parse(M+f).getroot().findall('type'): T[x.get('name').lower()]=(x.get('name'),int(x.findtext('nominal') or 0),[u.get('name') for u in x.findall('usage')],(x.find('category').get('name') if x.find('category') is not None else ''))
    if t=='events':
      for x in ET.parse(M+f).getroot().findall('event'):
        if x.get('name').startswith('Vehicle') and x.findtext('active')!='0': E[x.get('name')]=(int(x.findtext('nominal')),[(c.get('type'),int(c.get('max'))) for c in x.find('children')])
  cap={'Military':1852,'Police':477,'Prison':80};left=dict(cap);R=[]
  units=[k for k,(n,q,u,c) in T.items() if k not in BAD and c!='lootdispatch' for _ in range(q)];random.shuffle(units)
  for k in units:
    n,q,u,c=T[k]
    if not u: continue
    free=[x for x in u if x not in left or left[x]>0]
    if free:
      x=random.choice(free);R.append(n)
      if x in left: left[x]-=1
  V=[]
  for n,(q,ch) in E.items():
    cnt=collections.Counter()
    for _ in range(q):
      o=[c for c,m in ch if cnt[c]<max(m,1)]
      if o: c=random.choice(o);cnt[c]+=1;V.append(c)
  d=M+'storage_1/data';shutil.rmtree(d,ignore_errors=True);os.makedirs(d);random.shuffle(R)
  def h(s):
    x=0
    for q in s.lower().encode():x=(x*37+q)&0xffffffff
    return x
  def wr(f,tag,l):
    o=bytearray(struct.pack('<IIIIII',0x27,130,1,0,1,0)+struct.pack('<H',len(tag))+tag.encode()+struct.pack('<I',len(l)))
    for n in l:
      b=struct.pack('<II',0,h(n))+struct.pack('<3f',random.uniform(500,14000),100.,random.uniform(500,14000))+b'\0'*70
      o+=struct.pack('<I',len(o)+4+len(b))+b
    open(d+'/'+f,'wb').write(o+b'\0'*4)
  for i in range(12):wr(f'dynamic_{i:03}.bin','STORAGE_DYNAMIC',R[i::12])
  wr('vehicles.bin','STORAGE_VEHICLES',V);print('   carte neuve :',len(R),'objets,',len(V),'véhicules, places militaires restantes',left)
