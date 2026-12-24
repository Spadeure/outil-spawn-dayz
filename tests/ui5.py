from playwright.sync_api import sync_playwright as P
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1180,'height':1150});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=15000);g.wait_for_timeout(2500)
  g.click('[data-t=ck]');g.wait_for_timeout(200);g.screenshot(path='/tmp/c0.png');g.click('#cg');g.wait_for_selector('[data-g]',timeout=60000);g.wait_for_timeout(400);g.screenshot(path='/tmp/c1.png')
  for n in ('snafu_ce','expansion_ce'): g.locator('[data-g]',has_text=n).first.locator('summary').first.click()
  g.wait_for_timeout(300);g.screenshot(path='/tmp/c2.png',full_page=True)
  g.locator('[data-g]',has_text='snafu_ce').first.locator('select').select_option('present');g.wait_for_timeout(200)
  g.set_viewport_size({'width':620,'height':900});print('debordement',g.evaluate('document.documentElement.scrollWidth-innerWidth'),er);b.close()
