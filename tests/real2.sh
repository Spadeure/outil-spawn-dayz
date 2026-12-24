# Rejoue un export récent, avec une carte reconstruite d'après carte.json. usage : . ./real2.sh <dossier de l'export>
X=${1:-/home/claude/exp2}; rm -rf /tmp/srv; mkdir -p /tmp/srv/profiles; cp -r $X/fichiers/mpmissions /tmp/srv/
printf 'class DayZ {\n template="dayzOffline.chernarusplus";\n};\n' > /tmp/srv/serverDZ.cfg; truncate -s 4974178304 /tmp/srv/core.379
U=/mnt/user-data/uploads; ln -s $U/Addons /tmp/srv/addons; for m in $(ls $U/221100); do ln -s $U/221100/$m /tmp/srv/@$m; done
find /tmp/srv/mpmissions -exec touch -d '1 day ago' {} +
cp $X/journal_serveur.txt /tmp/srv/profiles/DayZServer_2026-12-24_00-23-24.RPT
python3 -I - $X/carte.json /tmp/srv/mpmissions/dayzOffline.chernarusplus <<'P'
import json,struct,sys,os,random
c=json.load(open(sys.argv[1]));d=sys.argv[2]+'/storage_1/data';os.makedirs(d);random.seed(2)
def h(s):
    x=0
    for q in s.lower().encode():x=(x*37+q)&0xffffffff
    return x
R=[i['name'] for g in c['groups'] for i in g['items'] for _ in range(i['n'])];random.shuffle(R)
rep=json.load(open(os.path.dirname(sys.argv[1])+'/rapport.json'));M={v['label']:v['models'] for v in rep['vehicles']}
V=[M[v['name']][k%len(M[v['name']])] for g in c['groups'] for v in g['vehicles'] for k in range(v['n'])]
def wr(f,tag,l):
    o=struct.pack('<IIIIII',0x27,130,1,0,1,0)+struct.pack('<H',len(tag))+tag.encode()+struct.pack('<I',len(l))
    for n in l:
        b=struct.pack('<II',0,h(n))+struct.pack('<3f',random.uniform(500,14000),100.,random.uniform(500,14000))+b'\0'*70
        o+=struct.pack('<I',len(o)+4+len(b))+b
    open(d+'/'+f,'wb').write(o+b'\0'*4)
for i in range(12):wr(f'dynamic_{i:03}.bin','STORAGE_DYNAMIC',R[i::12])
wr('vehicles.bin','STORAGE_VEHICLES',V)
P
pkill -x fakesrv; pkill -x doctor; sleep .3; rm -rf /tmp/cfgd /tmp/orig; cp -a --sparse=always /tmp/srv /tmp/orig
/tmp/fakesrv /tmp/srv & sleep .4
STRYX_DIR=/tmp/cfgd /tmp/doctor > /tmp/url & sleep .6
