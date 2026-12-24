from call import *
import os,glob,xml.etree.ElementTree as T
M='/tmp/srv/mpmissions/dayzOffline.chernarusplus/'
s=conn();r=api('mods')
print(str(api('find3d',Q='JUICEPACK',Filter=''))[:400])
d=api('mod',ID='1870481515');print([(i['name'],i['kind'],i['aside']) for i in d['items'] if 'JUICE' in i['name']][:3])
for m in r['mods']:
  d=api('mod',ID=m['id']);print('##',m['name'],m['folder'],'manquants:',[(i['name'],i['kind']) for i in d['items'] if not i['decl'] and not i['aside']][:30]);print('   vehicules:',[(i['name'],i['kind'],i['event']) for i in d['items'] if i['kind'] in('vehicule','helico','bateau') and not i['event']][:30]);print('   cote:',[(i['name'],i['aside']) for i in d['items'] if '3D' in i['aside']][:6])
O=dict(rarity='normal',state='pret',vehicles=20,mag=60,optic=30,author=True)
for i in ('2443122116','2202288946','2933663272','2116157322','1870481515'):
  p=api('modplan',ID=i,Opts=O);print('PLAN',i,p)
  x=api('modfix',ID=i,Opts=O);print(x.get('msg') or x)
r=api('mods');print([(m['name'],m['missing'],m['naked'],m['vehOut']) for m in r['mods']])
P=api('piece',Q='SNAFU_AK5C');print('reglage lu',P['from'],[(a['label'],a['chance'],sum(i['w']>0 for i in a['items'])) for a in P['slots']],P['nominal'],P['usage'],P['value'])
for a in P['slots']:
  if a['label']=='Viseur':
    a['chance']=100
    for i in a['items']: i['w']=1 if i['name']=='HoloOptic' else 0
  if a['label']=='Chargeur': a['chance']=0
P['nominal']=7;x=api('piecesave',Piece=P);print(x.get('msg') or x)
P=api('piece',Q='SNAFU_AK5C');print('relu',P['from'],[(a['label'],a['chance'],[i['name'] for i in a['items'] if i['w']>0][:3]) for a in P['slots']],P['nominal'])
os.system('cd /tmp/srv/mpmissions/*chern*; diff -rq /tmp/orig/mpmissions/dayzOffline.chernarusplus .; diff /tmp/orig/mpmissions/dayzOffline.chernarusplus/cfgeconomycore.xml cfgeconomycore.xml; cat stryx_ce/*; for f in $(find . -newer /tmp/url -name "*.xml"); do xmllint --noout $f && echo ok $f; done')
s=api('scan');print([(i['sev'],i['title']) for i in s['report']['issues']][:14])
b=s['backups'];x=api('restore',ID=b[-1]['id']);print(x.get('msg') or x)
