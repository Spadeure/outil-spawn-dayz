# Fabrique une sauvegarde de carte au format DayZ. usage : mkbin.py <mission> [mode]  (mode : bon, casse)
import re,glob,struct,sys,os,random
m=sys.argv[1];mode=sys.argv[2] if len(sys.argv)>2 else 'bon';random.seed(1)
h=lambda s:__import__('functools').reduce(lambda x,c:(x*37+c)&0xffffffff,s.lower().encode(),0)
def rec(start,fl,name,pos,inner=()):
    b=struct.pack('<II',fl,h(name))+(struct.pack('<I',h('VehicleX')) if fl&0x20 else b'')+struct.pack('<3f',*pos)+b'\0'*90
    for slot,n in inner:
        at=start+4+len(b);e=struct.pack('<H',len(slot))+slot.encode();b+=e+struct.pack('<III',at+len(e)+60,0,h(n))+b'\0'*48
    return struct.pack('<I',start+4+len(b))+b
def wr(p,tag,rs,ver=0x27):
    o=struct.pack('<IIIIII',ver,130,1,0,1,0)+struct.pack('<H',len(tag))+tag.encode()+struct.pack('<I',len(rs))
    for r in rs:o+=rec(len(o),*r)
    if mode=='casse':o=o[:len(o)//2]
    open(p,'wb').write(o+b'\0'*4)
T={}
core=open(m+'/cfgeconomycore.xml').read()
fs=[m+'/db/types.xml']+[f'{m}/{d}/{f}' for d,b in re.findall(r'<ce folder="([^"]+)">(.*?)</ce>',core,re.S) for f,t in re.findall(r'name="([^"]+)" type="(\w+)"',b) if t=='types']
for f in fs:
    for n,b in re.findall(r'<type\s+name="([^"]+)">(.*?)</type>',open(f,errors='replace').read(),re.S):
        x=re.search(r'<nominal>\s*(\d+)',b);T[n]=(int(x[1]) if x else 0,f)
os.makedirs(m+'/storage_1/data',exist_ok=True);p=lambda:(random.uniform(1000,14000),200.,random.uniform(1000,14000));R=[];exp={}
for n,(k,f) in T.items():
    if k<=0 or 'snafu' in f and n.lower().startswith('snafu_m'):continue   # une famille absente exprès
    exp[n]=k;R+=[(0,n,p(),[('weaponOptics','ACOGOptic')] if n=='M4A1' else ())]*k
random.shuffle(R)
for i in range(12):wr(f'{m}/storage_1/data/dynamic_{i:03}.bin','STORAGE_DYNAMIC',R[i::12])
wr(m+'/storage_1/data/vehicles.bin','STORAGE_VEHICLES',[(0x60,'OffroadHatchback',p(),[('wheel','HatchbackWheel')]*4)]*3+[(0x60,'ExpansionTractor',p())]*2)
print(len(R),exp.get('M4A1'),exp.get('ACOGOptic'),sum(1 for n,(k,f) in T.items() if k>0 and n not in exp))
