# Passe une vieille version (0.6.0, 0.6.1) à la nouvelle, avec réglages, sauvegardes et fichiers stryx_ présents.
import json,hashlib,os,subprocess,threading,http.server,functools,time,sys,glob,urllib.request as u
W=open('/tmp/mig').read().strip();S='/tmp/srv/mpmissions'
class Q(http.server.SimpleHTTPRequestHandler):
  def log_message(s,*a):pass
threading.Thread(target=http.server.ThreadingHTTPServer(('127.0.0.1',8099),functools.partial(Q,directory=W+'/www')).serve_forever,daemon=True).start()
b=open(W+'/www/OutilSpawnDayZ-0.7.0.exe','rb').read()
json.dump({'version':'0.7.0','nouveautes':'- Nouveau nom','fichier':'OutilSpawnDayZ-0.7.0.exe','sha256':hashlib.sha256(b).hexdigest(),'taille':len(b)},open(W+'/www/version.json','w'))
op=u.build_opener(u.ProxyHandler({}))
def call(U,o,**k):
  B,t=U.split('/?t=');j=json.loads(op.open(u.Request(B+'/api/'+o,json.dumps(k).encode(),{'X-Token':t}),timeout=120).read());return j['ok'] if 'ok' in j else j
sh=lambda c:subprocess.run(c,shell=True,capture_output=True,text=True).stdout.strip()
for v in ('0.6.0','0.6.1'):
  print('=====',v);subprocess.run(['bash','-c','cd /home/claude/fakesrv; . ./real2.sh'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=60) if 0 else None
  A=W+'/'+v+'/pc/StryxDoctor.exe';C=W+'/'+v+'/cfg';out=W+'/'+v+'/out'
  sh('rm -rf /tmp/srv/mpmissions; cp -a /tmp/orig/mpmissions /tmp/srv/')
  p=subprocess.Popen([A],stdout=open(out,'w'),env={**os.environ,'STRYX_DIR':C,'LOOT_DIR':C,'NO_PROXY':'127.0.0.1','no_proxy':'127.0.0.1'});time.sleep(1);U=open(out).read().split()[0]
  call(U,'connect',Host='127.0.0.1',Port=2022,User='spad.a1b2c3d4',Pass='test');call(U,'mods')
  call(U,'verify');r=call(U,'fixall');print('ancienne :',r.get('msg') or r)
  if v=='0.6.0':
    y=call(U,'piecesave',Piece=dict(Name='SNAFU_M60',State='garder',Slots=[],Nominal=7,Usage=['Military'],Value=['Tier4']));print('  atelier :',y.get('msg') or y)
  made=json.load(open(C+'/StryxDoctor/reglages.json'))['made'];h0=sh(f'cd {C}/StryxDoctor && find . -path ./fenetre -prune -o -type f -print | sort | xargs -d "\\n" sha256sum')
  print('  créés :',[q.split('/')[-1] for l in made.values() for q in l],'| voit :',call(U,'majvoir')['derniere']['version'])
  print('  maj :',call(U,'maj'));time.sleep(4)
  N=open(out).read().split()[-1];print('  ancien fini',p.poll(),'| fichier',os.listdir(W+'/'+v+'/pc'),'| nouvelle',call(N,'majvoir')['actuelle'])
  c=call(N,'config');print('  réglages :',c['host'],c['user'],c['port'],'| dossiers',sorted(os.listdir(C)))
  n=json.load(open(C+'/Lunarkade Loot/reglages.json'));print('  liste reprise :',sorted(sum(n['made'].values(),[]))==sorted(sum(made.values(),[])),[k.split('/cfg/')[1][:30] for k in n['made']],'| ancien intact :',h0==sh(f'cd {C}/StryxDoctor && find . -path ./fenetre -prune -o -type f -print | sort | xargs -d "\\n" sha256sum'))
  r=call(N,'connect',Host='127.0.0.1',Port=2022,User='spad.a1b2c3d4',Pass='test');print('  sauvegardes :',[x['label'] for x in r['backups']],'| dossier atelier :',r['own'])
  call(N,'mods');r=call(N,'verify');r=call(N,'fixall');print('  corriger :',r.get('msg') or r)
  y=call(N,'piecesave',Piece=dict(Name='SNAFU_M60',State='garder',Slots=[],Nominal=9,Usage=['Military'],Value=['Tier4']));print('  atelier :',y.get('msg') or y)
  print('  dossiers _ce créés :',sh(f'cd {S}/*; ls -d stryx_* lunarkade_* 2>/dev/null').split(),sh(f'cd {S}/*; ls stryx_ce lunarkade_ce 2>/dev/null').split())
  o=[x for x in y['backups'] if 'origine' in x['label']];r=call(N,'restore',ID=o[0]['id']);print('  restaurer :',r.get('msg') or r)
  print('  serveur identique à l\'origine :',sh('diff -r /tmp/orig/mpmissions /tmp/srv/mpmissions')=='')
  sh('pkill -x StryxDoctor.exe')
