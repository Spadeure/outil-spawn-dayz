from call import *
import time
conn();t=time.time();r=api('verify');print(r.get('error') or round(time.time()-t,1));c=r['check'];print(c['err'],c['warn'],{k:v for k,v in c['world'].items() if k!='files'},c['world'].get('files',[{}])[0])
for g in c['groups']: print(g['folder'],g['sev'],g['declared'],'att',g['want'],'pres',g['present'],'abs',g['absent'],'ref',g['refused'],'off',g['off'],[(l['file'],l['want'],l['got']) for l in g['loads']],[(v['name'],v['n'],v['nominal'],v['state']) for v in g['vehicles'] if v['n']],g['files'])
I={i['name']:i for g in c['groups'] for i in g['items']};print(I['M4A1'],I['ACOGOptic'],[i['name'] for i in I.values() if i['state']=='absent'][:12])
