from call import *
def sh(r):
  c=r['check']
  for g in c['groups'] if c else []: print('  ',g['folder'],g['sev'],'att',g['want'],'pres',g['present'],'plein',g['full'],'cale',g['stuck'],'abs',g['absent'],'ref',g['refused'],'old',g['old'])
  for i in r['report']['issues']: print('  *',i['sev'],'AUTO' if i['auto'] else '','DEL' if i['del'] else '',i['title'],'|',i['fixText'],'|',(i['why'] if i['map'] else '')[:330])
conn();r=api('verify')
if 'error' in r: print(r)
print(r['check']['err'],r['check']['warn']);sh(r)
print('\nTOUT CORRIGER');r=api('fixall');print(r.get('msg') or r);sh(r)
