# export du 24/12 15:45 : objets cassés, objets techniques, véhicules en trop
import glob,re,os,zipfile,time,xml.etree.ElementTree as ET
from call import *
M=glob.glob('/tmp/srv/mpmissions/*chernarusplus/')[0];Y=glob.glob('/home/claude/exp2/fichiers/mpmissions/*/')[0]
conn();api('mods',On=True);r=api('verify')
b=api('backup');print('sauvegarde',str(b.get('msg'))[:80])
d=[os.path.dirname(p) for p in glob.glob('/tmp/cfgd/**/*.zip',recursive=True)][0]
base='mpmissions/dayzOffline.chernarusplus/'
for k in (1,2,3):
  with zipfile.ZipFile(f'{d}/2026-12-23_1{k}-00-00.000.zip','w',strict_timestamps=False) as z:
    for p in glob.glob(Y+'**/*.xml',recursive=True): z.write(p,base+p[len(Y):])
    z.comment=f"{int(time.time())-90000+k}|5|Avant : Véhicules : trop de couleurs, {k} modèles n'apparaissent pas".encode()
r=api('verify')
for i in r['report']['issues']: print(i['sev'],'|',i['title'],'|',i.get('items'))
for w in ('Ménage','Véhicules ajoutés'):
  l=[i for i in r['report']['issues'] if i['title'].startswith(w)]
  if not l: print('ABSENT',w);continue
  r=api('fix',ID=l[0]['id'],N=0);print(w,'->',r.get('msg'));r=api('verify')
print('reste',[i['title'] for i in r['report']['issues']],sum(v['nominal'] for v in r['report']['vehicles']))
for p in glob.glob(M+'**/*.xml',recursive=True):
  try: ET.parse(p)
  except Exception as e: print('illisible',p[len(M):],e)
for n in ('TWP_JasonMask','LargeWallet_custom','Mass_MoppNBCGloves','ExpansionUAZCargo_Cover','ExpansionQuestSeaChest','BF_DoorBarricade','LargeWallet_custom','SmallWalletBlack_custom','TWP_Covid19Head_Green','TWP_PumpkinHead'):
  print(n,[re.sub(r'\s+',' ',x)[:130] for p in glob.glob(M+'**/*types.xml',recursive=True) for x in re.findall(r'<type name="%s">.*?</type>'%n,open(p).read(),re.S)])
print('mods',{x['name']:(x['missing'],x['naked']) for x in api('mods')['mods'] if x['missing'] or x['naked']})
