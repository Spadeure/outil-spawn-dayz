from call import *
import time,sys
def T(n,f):
  t=time.time();r=f();print(f'{n:28s}{time.time()-t:7.1f} s',flush=True);return r
T('connexion + analyse',lambda:api('connect',Host='127.0.0.1',Port=int(sys.argv[1]),User='spad.a1b2c3d4',Pass='test'))
r=T('mods (1re lecture)',lambda:api('mods'));print(len(r['mods']),'mods')
T('refaire analyse',lambda:api('scan'));T('mods apres analyse',lambda:api('mods'));T('relire les mods (cache)',lambda:api('mods',On=True))
i=r['mods'][0]['id'];T('ouvrir un mod',lambda:api('mod',ID=i));T('recherche atelier',lambda:api('find3d',Q='',Filter='arme'))
