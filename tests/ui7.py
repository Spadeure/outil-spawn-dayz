from playwright.sync_api import sync_playwright as P
import glob,re,time
U=open('/tmp/url').read().strip()
F=glob.glob('/tmp/srv/mpmissions/*/cfgeventspawns.xml')[0]
with P() as p:
  b=p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=b.new_page(viewport={'width':1180,'height':1300});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else 0)
  g.goto(U);g.fill('#host','127.0.0.1');g.fill('#user','spad.a1b2c3d4');g.fill('#pass','test');g.click('#f .go');g.wait_for_selector('#app:not([hidden])',timeout=30000);g.wait_for_timeout(2500)
  g.click('[data-t=ck]');g.click('#cg');g.wait_for_selector('[data-g]',timeout=60000)
  t=time.time();g.click('[data-t=em]');g.wait_for_selector('#cm',timeout=90000);print('carte en',round(time.time()-t,1));g.wait_for_timeout(400)
  g.select_option('#ge','VehicleDayzexpansionlicensed_Helicos');g.fill('#gn','12');g.click('#gf');g.wait_for_timeout(1200);print(g.inner_text('#ct'),'|',g.inner_text('#gi'));g.screenshot(path='/tmp/e1.png')
  bx=g.locator('#cm').bounding_box();q=min(bx['width'],bx['height']);X=lambda x:bx['x']+(bx['width']-q)/2+x/15360*q;Y=lambda z:bx['y']+q-z/15360*q
  for x,z in((13500,2000),(7000,7000),(4600,10200)):
    g.mouse.click(X(x),Y(z));g.wait_for_timeout(300);print((x,z),g.inner_text('#ct'))
  g.click('#zp');g.click('#zp');g.click('#zp');g.wait_for_timeout(300);g.screenshot(path='/tmp/e2.png')
  n0=len(re.findall('<pos ',open(F).read()));g.click('#gs');g.click('#dy');g.wait_for_timeout(3000);print(g.inner_text('#msg'),len(re.findall('<pos ',open(F).read()))-n0)
  g.wait_for_selector('#cm');g.wait_for_timeout(800);g.set_viewport_size({'width':620,'height':900});g.wait_for_timeout(300);print('debordement',g.evaluate('document.documentElement.scrollWidth-innerWidth'),er);b.close()
