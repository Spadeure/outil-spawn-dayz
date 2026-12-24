# Essai de la mise à jour : bonne, puis fichier abîmé.
import json,hashlib,os,subprocess,threading,http.server,functools,time
from playwright.sync_api import sync_playwright as P
W='/tmp/up/www';A='/tmp/up/app/outil'
class Q(http.server.SimpleHTTPRequestHandler):
  def log_message(s,*a):pass
srv=http.server.ThreadingHTTPServer(('127.0.0.1',8099),functools.partial(Q,directory=W));threading.Thread(target=srv.serve_forever,daemon=True).start()
b=open(W+'/OutilSpawnDayZ.exe','rb').read()
def pub(d):json.dump({'tag_name':'v0.6.0','body':"- Premier changement\n- Deuxième changement",'assets':[{'name':'OutilSpawnDayZ.exe','browser_download_url':'http://127.0.0.1:8099/OutilSpawnDayZ.exe','digest':'sha256:'+d,'size':len(b)}]},open(W+'/latest.json','w'))
e={**os.environ,'STRYX_DIR':'/tmp/up/cfg','no_proxy':'127.0.0.1','NO_PROXY':'127.0.0.1'}
out=open('/tmp/up/out','w+');h=lambda:hashlib.sha256(open(A,'rb').read()).hexdigest();h0=h()
pub('0'*64);p=subprocess.Popen([A],stdout=out,env=e);time.sleep(1);u=open('/tmp/up/out').read().split()[0]
with P() as pw:
  br=pw.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-proxy-server']);g=br.new_page(viewport={'width':1180,'height':900});er=[];g.on('pageerror',lambda x:er.append(str(x)))
  g.goto(u);g.wait_for_selector('#maj:not([hidden])');g.screenshot(path='/tmp/m1.png');g.click('#mb1');g.wait_for_timeout(1500);print('abime :',g.inner_text('#mt'),h()==h0,p.poll())
  pub(hashlib.sha256(b).hexdigest());g.click('#mb1');g.wait_for_timeout(700);print('page :',g.inner_text('body')[:60]);time.sleep(5)
  l=open('/tmp/up/out').read().split();print('ancien fini :',p.poll(),'| remplacé :',h()==hashlib.sha256(b).hexdigest(),'| reste :',os.listdir('/tmp/up/app'),'| urls',len(l))
  g=br.new_page(viewport={'width':1180,'height':900});g.goto(l[-1]);g.wait_for_timeout(800);print('bandeau après :',g.is_visible('#maj'),g.evaluate("document.getElementById('vm').textContent"),er);br.close()
subprocess.run(['pkill','-f','/tmp/up/app/outil'])
