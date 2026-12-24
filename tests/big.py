# Ajoute à /tmp/srv 16 mods, 480 PBO et 26 000 classes, comme un vrai serveur.
import struct,os,random
random.seed(1)
def pbo(path,prefix,files):
  h=b'\0'+struct.pack('<5I',0x56657273,0,0,0,0)+b'prefix\0'+prefix.encode()+b'\0\0';b=b''
  for n,d in files: h+=n.encode()+b'\0'+struct.pack('<5I',0,0,0,0,len(d));b+=d
  open(path,'wb').write(h+b'\0'+struct.pack('<5I',0,0,0,0,0)+b)
os.system('rm -rf /tmp/srv/@9*')
for m in range(16):
  D=f'/tmp/srv/@90000{m:02d}/addons';os.makedirs(D);open(D+'/../meta.cpp','w').write(f'name = "GrosMod {m}";')
  for p in range(30):
    pre=f'gros{m}_{p}';v='';w='';na='';fs=[]
    for k in range(3):
      n=f'G{m}_{p}_{k}_car';parts=[f'{n}_{x}' for x in('wheel','door1','door2','hood','trunk')]
      v+=f'class {n}: CarScript{{scope=2;model="{pre}\\{n}.p3d";attachments[]={{"CarBattery","SparkPlug",{",".join(chr(34)+q+chr(34) for q in parts)}}};}};'
      for q in parts:
        for c in ('','_red','_blue'): v+=f'class {q}{c}: Inventory_Base{{scope=2;model="{pre}\\{n}.p3d";inventorySlot[]={{"{q}"}};}};'
      fs.append((n+'.p3d',b'x'*2000))
    for k in range(4):
      n=f'G{m}_{p}_{k}_gun';w+=f'class {n}: Rifle_Base{{scope=2;model="{pre}\\{n}.p3d";attachments[]={{"weaponOptics","weaponWrap","weaponFlashlight"}};magazines[]={{"Mag_AKM_30Rnd","Mag_STANAG_30Rnd"}};}};'
      v+=f'class {n}_optic: ItemOptics{{scope=2;model="{pre}\\{n}.p3d";inventorySlot[]={{"weaponOptics"}};}};';fs.append((n+'.p3d',b'x'*2000))
    fs+= [(f't{i}_co.paa',b'y'*500) for i in range(300)]
    pbo(f'{D}/{pre}.pbo',pre,[('config.cpp',('class CfgVehicles{'+v+'};class CfgWeapons{'+w+'};').encode())]+fs)
