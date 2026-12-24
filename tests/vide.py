# serveur sans aucun problème : tous les onglets doivent s'ouvrir
import os,glob
from playwright.sync_api import sync_playwright as P
from call import *
if os.path.exists('/tmp/srv/core.379'): os.remove('/tmp/srv/core.379')
conn();api('mods',On=True);r=api('verify');print('problèmes',r['report']['issues'])
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1180,'height':900});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(5000)
  bad=lambda:[x.inner_text() for x in g.locator('#msg').all() if 'Cannot' in x.inner_text() or 'null' in x.inner_text()]
  for t in ('mods','at','veh','iss','it','ck','em','de','log','bak'):
    g.click(f'[data-t={t}]');g.wait_for_timeout(600 if t!='em' else 9000);print(t,len(g.inner_text('#view')),bad())
  g.click('[data-t=mods]')
  for k in range(g.locator('[data-m]').count()):
    g.locator('[data-m]').nth(k).click();g.wait_for_timeout(500);t=g.inner_text('#view h2');e=bad();g.click('#mb');g.wait_for_timeout(200)
    if e: print(t,e)
  g.click('[data-t=ck]');g.click('#cg');g.wait_for_timeout(9000);g.click('[data-t=iss]');print(g.inner_text('#view')[:90],bad(),er);b.close()
