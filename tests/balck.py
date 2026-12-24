# contrôle indépendant du résultat
import xml.etree.ElementTree as ET,glob,collections
from call import *
def rd(b):
  M=glob.glob(f'/tmp/{b}/mpmissions/*chernarusplus/')[0];T={};E={}
  for ce in [None]+ET.parse(M+'cfgeconomycore.xml').getroot().findall('ce'):
    fs=[('types','db/types.xml'),('events','db/events.xml')] if ce is None else [(f.get('type'),ce.get('folder')+'/'+f.get('name')) for f in ce.findall('file')]
    for t,f in fs:
      if t=='types':
        for x in ET.parse(M+f).getroot().findall('type'): T[x.get('name').lower()]=(int(x.findtext('nominal') or 0),int(x.findtext('min') or 0),x.findtext('lifetime'),tuple(u.get('name') for u in x.findall('usage')),tuple(u.get('name') for u in x.findall('value')))
      if t=='events':
        for x in ET.parse(M+f).getroot().findall('event'):
          if x.get('name').startswith('Vehicle'): E[x.get('name')]=(int(x.findtext('nominal')),int(x.findtext('max')),{c.get('type').lower():(int(c.get('min')),int(c.get('max'))) for c in x.find('children')})
  return T,E
a,ea=rd('orig');b,eb=rd('srv')
print('objets perdus',set(a)-set(b),'| changés',sum(a[k]!=b[k] for k in a),'| autre chose que la quantité',[k for k in a if a[k][2:]!=b[k][2:]][:5],'| augmentés',[k for k in a if b[k][0]>a[k][0]],'| tombés à 0',[k for k in a if a[k][0]>0 and b[k][0]==0],'| min>nominal',[k for k in b if a[k]!=b[k] and b[k][1]>b[k][0]])
print('voulu avant/après',sum(x[0] for x in a.values()),sum(x[0] for x in b.values()))
print('roues touchées',[k for k in a if a[k]!=b[k] and 'wheel' in k])
print('véhicules voulus',sum(x[0] for x in ea.values()),sum(x[0] for x in eb.values()))
for k in ea:
  if ea[k]!=eb[k]:
    n,m,c=eb[k];print(k,'places',ea[k][0],'->',n,'max',m,'versions',len(ea[k][2]),'->',len(c),'somme des max',sum(x[1] for x in c.values()),'OK' if sum(x[1] for x in c.values())>=n else 'TROP BAS')
