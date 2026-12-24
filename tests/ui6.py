from playwright.sync_api import sync_playwright as P
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1180,'height':1500});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(2500)
  g.click('[data-t=ck]');g.click('#cg');g.wait_for_selector('[data-g]',timeout=60000);g.wait_for_timeout(400);g.screenshot(path='/tmp/d1.png')
  g.click('[data-t=iss]');g.wait_for_timeout(200);g.screenshot(path='/tmp/d2.png')
  g.locator('summary',has_text='plantage').first.click();g.click('[data-del]');print(g.inner_text('#dlg'));g.click('#dy');g.wait_for_timeout(2500);print(g.inner_text('#msg'))
  g.click('[data-t=ck]');g.locator('#view summary').first.click();g.locator('[data-fix]').first.click();g.click('#dy');g.wait_for_timeout(3500);print(g.inner_text('#msg'));g.screenshot(path='/tmp/d3.png');print(er);b.close()
