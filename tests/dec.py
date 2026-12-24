from playwright.sync_api import sync_playwright as P
import glob
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1180,'height':1000});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(3500)
  g.click('[data-t=ck]');g.click('#cg');g.wait_for_selector('[data-g]',timeout=60000);g.click('[data-t=iss]');g.wait_for_timeout(300)
  d=g.locator('details.iss',has_text='trop de copies').first;d.locator('summary').first.click();d.locator('[data-fix]').click();g.click('#dy');g.wait_for_timeout(9000);print(g.inner_text('#msg'))
  g.click('[data-t=de]');g.wait_for_timeout(300);d=g.locator('details.iss',has_text='lunarkade_ce').first;d.locator('summary').first.click();g.screenshot(path='/tmp/d1.png');print(g.inner_text('#view')[:900])
  c=glob.glob('/tmp/srv/mpmissions/*chernarusplus/cfgeconomycore.xml')[0];t=open(c).read()   # panne volontaire : déclaration effacée
  import re;n=re.sub(r'\s*<ce folder="lunarkade_ce">.*?</ce>','',t,flags=re.S);print('effacé',n!=t);open(c,'w').write(n)
  g.get_by_text("Refaire l'analyse").click();g.wait_for_timeout(8000);g.click('[data-t=de]');print(g.inner_text('#view')[:700]);g.screenshot(path='/tmp/d2.png')
  g.click('[data-t=iss]');d=g.locator('details.iss',has_text='lunarkade_ce').first;print(d.inner_text()[:200]);d.locator('[data-fix]').click() if d.locator('[data-fix]').is_visible() else (d.locator('summary').first.click(),d.locator('[data-fix]').click());g.click('#dy');g.wait_for_timeout(8000);print(g.inner_text('#msg'),er)
  t=open(c).read();n=re.sub(r'\n[^\n]*name="rusforma_vehicles_events.xml"[^\n]*','',t);print('ligne effacée',n!=t);open(c,'w').write(n)
  g.get_by_text("Refaire l'analyse").click();g.wait_for_timeout(8000);g.click('[data-t=de]');print(g.inner_text('#view p.ban'));print(g.locator('details.iss[open]').all_inner_texts()[0][:120]);b.close()
