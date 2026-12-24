# corriger -> redémarrer -> revérifier, plusieurs fois : rien ne doit revenir
import glob,re,time,os,sys
from call import *
import xml.etree.ElementTree as ET
M=glob.glob('/tmp/srv/mpmissions/*chernarusplus/')[0];SRC=open('/home/claude/exp3/journal_serveur.txt',errors='replace').read().split('\n')
BAD={m[1].lower() for l in SRC for m in [re.search(r"'([^']+)' will be ignored",l) or re.search(r"Type '([^']+)'",l)] if m}
def names():
  o=set()
  for p in [M+'db/types.xml']+[M+ce.get('folder')+'/'+f.get('name') for ce in ET.parse(M+'cfgeconomycore.xml').getroot().findall('ce') for f in ce.findall('file') if f.get('type')=='types']:
    o|={t.get('name').lower() for t in ET.parse(p).getroot().findall('type')}
  return o
def restart(i):
  n=names();out=[]
  for l in SRC:
    m=re.search(r"'([^']+)' will be ignored",l) or re.search(r"Type '([^']+)'",l)
    if m and 'ignored' in l and m[1].lower() not in n: continue
    out.append(l)
  p=f'/tmp/srv/profiles/DayZServer_2026-12-24_1{i}-00-00.RPT';open(p,'w').write('\n'.join(out));t=time.time()+5;os.utime(p,(t,t));make(M,BAD,i)
from world import make
def show(k,r,m):
  print(f'\n=== tour {k}');[print('  ',i['sev'],'|',i['title'],'|',str((i.get('items') or [])[:2])[:150]) for i in r['report']['issues']];print('   mods à compléter',{x['name']:(x['missing'],x['naked'],x['vehOut']) for x in m['mods'] if x['missing'] or x['naked'] or x['vehOut']})
conn();O=dict(rarity='normal',state='use',vehicles=4,author=True,mag=50,optic=20);seen={}
for k in range(4):
  m=api('mods',On=k>0);r=api('verify');show(k,r,m)
  if k==3: break
  for _ in range(25):
    l=[i for i in r['report']['issues'] if i.get('fixText') and i['title'] not in seen.setdefault(k,[])]
    if not l: break
    seen[k].append(l[0]['title']);q=api('fix',ID=l[0]['id'],N=(l[0].get('ask') or {}).get('def',0));r=q if 'report' in q else api('verify')
    if 'report' not in q: print('   ECHEC',l[0]['title'],q)
  for x in api('mods')['mods']:
    N=[q['name'] for q in api('mod',ID=x['id'])['items'] if not q['aside'] and not q['alt'] and (not q['decl'] or q['naked'])]
    if N: print('   ajout mod',x['name'],len(N),str(api('modfix',ID=x['id'],Opts=O,Names=N).get('msg'))[:90])
  restart(k);api('pend') if False else None;api('rescan')
