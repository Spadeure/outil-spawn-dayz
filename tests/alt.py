import re,glob,hashlib
from call import *
conn();m=api('mods');V=lambda m:{x['name']:x['vehOut'] for x in m['mods'] if x['vehOut']}
print('avant',V(m));r=api('verify');i=[i for i in r['report']['issues'] if 'couleurs' in i['title']][0];print(api('fix',ID=i['id'],N=0).get('msg'))
m=api('mods');print('après correction',V(m))
for x in m['mods']:
  d=api('mod',ID=x['id']);a=[q['name'] for q in d['items'] if q['alt']]
  if a: print(x['name'],'couleurs de côté',len(a),a[:5])
# un modèle entier retiré : doit pouvoir être remis dans le groupe existant
for f in glob.glob('/tmp/srv/mpmissions/*/rusforma_ce/*_events.xml'):
  t=open(f).read();n=re.sub(r'[^\n]*type="vino_RF[^\n]*\n','',t);print(f[-45:],'retiré',t!=n);open(f,'w').write(n)
f=glob.glob('/tmp/srv/mpmissions/*/rusforma_ce/stryx_rusforma_motorcycles_events.xml')[0]
conn();m=api('mods',On=True);print('à ajouter',V(m));x=[x for x in m['mods'] if x['vehOut']]
if x:
  N=[q['name'] for q in api('mod',ID=x[0]['id'])['items'] if q['kind']=='vehicule' and not q['event'] and not q['alt']];O=dict(rarity='normal',state='use',vehicles=4,author=True,mag=50,optic=20)
  print(N,api('modplan',ID=x[0]['id'],Opts=O,Names=N));print(api('modfix',ID=x[0]['id'],Opts=O,Names=N).get('msg'));print(re.findall('type="vino[^"]*"',open(f).read()),V(api('mods')))
