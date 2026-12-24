from playwright.sync_api import sync_playwright as P
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1100,'height':1000});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(4000)
  g.click('[data-t=it]');g.fill('#q','matador');g.wait_for_timeout(900);g.screenshot(path='/tmp/w1.png')
  g.click('[data-t=iss]');g.wait_for_timeout(300);l=g.locator('#view summary');print([x for x in l.all_inner_texts()])
  d=g.locator('details.iss',has_text='historical').first;d.locator('summary').first.click();d.scroll_into_view_if_needed();g.screenshot(path='/tmp/w2.png')
  d=g.locator('details.iss',has_text='Mauvais noms').first;d.locator('summary').first.click();d.locator('[data-fix]').click();g.click('#dy');g.wait_for_timeout(4000);print(g.inner_text('#msg'));print([x for x in g.locator('#view summary').all_inner_texts() if 'noms' in x],er);b.close()
