from playwright.sync_api import sync_playwright as P
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1100,'height':900});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(3500)
  g.click('[data-t=ck]');g.click('#cg');g.wait_for_selector('[data-g]',timeout=60000);g.click('[data-t=iss]');g.wait_for_timeout(300)
  for w in ('trop de copies','trop de couleurs'):
    d=g.locator('details.iss',has_text=w).first;d.locator('summary').first.click();d.scroll_into_view_if_needed();d.locator('[data-fix]').click();g.wait_for_timeout(200);g.screenshot(path='/tmp/b_%s.png'%w[-4:]);g.click('#dy');g.wait_for_timeout(9000);print(g.inner_text('#msg'))
  print(g.locator('details.iss',has_text='trop de').count(),er);b.close()
