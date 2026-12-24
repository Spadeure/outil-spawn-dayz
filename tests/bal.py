from call import *
import sys
conn();api('mods');r=api('verify')
def show(r,n=14):
  for i in r['report']['issues']:
    if 'copies' in i['title'] or 'couleurs' in i['title'] or 'Plus de place' in i['title'] or 'emplacements' in i['title']:
      print('\n#',i['title'],'| auto',i['auto'],'\n ',i['why'],'\n ',i['how'],'\n ',i['fixText'],'\n ',i.get('ask'));print('   ','\n    '.join((i['items'] or [])[:n]))
show(r)
for w,n in (('copies',3),('couleurs',10)):
  l=[i for i in r['report']['issues'] if w in i['title']]
  if l: r=api('fix',ID=l[0]['id'],N=n);print('\n=> ',r.get('msg') or r)
print('\nAPRES');show(r,3)
