import json,urllib.request as u
U=open('/tmp/url').read().strip();B,t=U.split('/?t=')
op=u.build_opener(u.ProxyHandler({}))
def api(o,**b):
  j=json.loads(op.open(u.Request(B+'/api/'+o,json.dumps(b).encode(),{'X-Token':t})).read());return j['ok'] if 'ok' in j else j
def conn(): return api('connect',Host='127.0.0.1',Port=2022,User='spad.a1b2c3d4',Pass='test')
def show(s):
  if 'report' not in s: print(s);return
  for v in s['report']['vehicles']: print(' ',v['verdict'],v['label'],v['nominal'],v['pos'],v['reasons'])
  for i in s['report']['issues']: print('  *',i['sev'],'AUTO' if i['auto'] else '',i['title'],'|',i['fixText'],'| l.',i['line'])
  print(s.get('msg'))
