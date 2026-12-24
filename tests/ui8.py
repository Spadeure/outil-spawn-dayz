from playwright.sync_api import sync_playwright as P
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1100,'height':1100});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(2500)
  g.click('[data-t=ck]');g.click('#cg');g.wait_for_selector('[data-g]',timeout=60000);g.wait_for_timeout(400)
  d=g.locator('[data-g]',has_text='expansion_ce').first;d.locator('summary').click();l=d.locator('.it',has_text='Hélicoptères (mod Expansion Licensed)').first;l.scroll_into_view_if_needed();print(l.inner_text());g.screenshot(path='/tmp/h1.png')
  l.locator('[data-fix]').click();print(g.inner_text('#dlg'));g.click('#dy');g.wait_for_timeout(9000);print(g.inner_text('#msg'))
  g.click('[data-t=ck]');d=g.locator('[data-g]',has_text='expansion_ce').first;d.locator('summary').click();print(d.locator('.it',has_text='Hélicoptères (mod Expansion Licensed)').first.inner_text(),er);b.close()
