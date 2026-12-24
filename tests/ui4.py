from playwright.sync_api import sync_playwright as P
U=open('/tmp/url').read().strip()
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader','--ignore-gpu-blocklist']);g=b.new_page(viewport={'width':1180,'height':1000});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=60000);g.wait_for_timeout(2000)
  g.click('[data-t=mods]');g.wait_for_timeout(200);g.screenshot(path='/tmp/s1.png')
  g.click('[data-m="2443122116"]');g.wait_for_selector('#mg');g.screenshot(path='/tmp/s2.png')
  g.click('[data-see="SNAFU_M60"]');g.wait_for_timeout(3500);g.screenshot(path='/tmp/s3.png')
  g.locator('[data-i="HoloOptic"]').first.click() if g.locator('[data-i="HoloOptic"]').count() else print('pas holo');g.wait_for_timeout(1500)
  g.click('#ps');g.click('#dy');g.wait_for_selector('#msg:not([hidden])',timeout=30000);print(g.inner_text('#msg'))
  g.click('[data-t=mods]');g.click('[data-m="2536888090"]');g.wait_for_selector('#mg');g.click('[data-v=pret]');g.click('#mg');g.wait_for_selector('#dlg[open]');print(g.inner_text('#dp'));g.click('#dy');g.wait_for_timeout(2500);print(g.inner_text('#msg'))
  g.click('[data-t=at]');g.select_option('#wf','vehicule');g.fill('#wq','red');g.wait_for_timeout(700);g.click('[data-o="AZLK_2141RF_red"]');g.wait_for_timeout(3500);g.screenshot(path='/tmp/s4.png')
  g.set_viewport_size({'width':620,'height':900});print('debordement',g.evaluate('document.documentElement.scrollWidth-innerWidth'));print(er);b.close()
