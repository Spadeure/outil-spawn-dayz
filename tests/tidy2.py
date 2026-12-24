import glob,re,xml.etree.ElementTree as ET
from call import *
M=glob.glob('/tmp/srv/mpmissions/*chernarusplus/')[0]
def eff():
  T={};S={};E={}
  for k,p in [('types',M+'db/types.xml'),('spawnabletypes',M+'cfgspawnabletypes.xml'),('events',M+'db/events.xml')]+[(f.get('type'),M+ce.get('folder')+'/'+f.get('name')) for ce in ET.parse(M+'cfgeconomycore.xml').getroot().findall('ce') for f in ce.findall('file')]:
    r=ET.parse(p).getroot();Z={'types':T,'spawnabletypes':S,'events':E}.get(k)
    if Z is None: continue
    for x in r:
     if x.get('name'): Z[x.get('name').lower()]=re.sub(rb'\s+',b'',ET.tostring(x)).lower()
  P={e.get('name'):sorted({(p.get('x'),p.get('z')) for p in e.findall('pos')}) for e in ET.parse(M+'cfgeventspawns.xml').getroot()}
  return T,S,E,P
conn();a=eff();api('mods');r=api('verify');l=[i for i in r['report']['issues'] if 'Ménage' in i['title']]
for i in l: print(i['title'],i['items'])
if l:
  print(api('fix',ID=l[0]['id'],N=0).get('msg'));b=eff()
  for n,x,y in zip(('objets','équipements','groupes','emplacements'),a,b): print(n,len(x),'->',len(y),'| disparus',sorted(set(x)-set(y))[:12],'| changés',[k for k in x if k in y and x[k]!=y[k]][:5])
