# salit exprès les fichiers de l'outil, puis vérifie le ménage
import glob,re,collections,xml.etree.ElementTree as ET,hashlib
from call import *
M=glob.glob('/tmp/srv/mpmissions/*chernarusplus/')[0]
conn();api('mods');r=api('verify')
i=[i for i in r['report']['issues'] if 'Plus de place' in i['title']][0];print(api('fix',ID=i['id'],N=0).get('msg'))
L=M+'lunarkade_ce/lunarkade_lieux_types.xml';t=open(L).read();b=re.findall(r'[ \t]*<type name=.*?</type>\n',t,re.S)
bad='    <type name="TWP_JasonMask">\n        <nominal>3</nominal>\n        <usage name="Town"/>\n    </type>\n'
old=b[5].replace('<nominal>','<nominal>9');open(L,'w').write(t.replace('</types>',b[0]+b[1]+bad+'</types>').replace(b[5],old+b[5]))   # 2 doublons, 1 refusé, 1 ancien réglage
C=M+'cfgeconomycore.xml';c=open(C).read();open(C,'w').write(c.replace('</economycore>','\t<ce folder="lunarkade_ce">\n\t\t<file name="lunarkade_lieux_types.xml" type="types" />\n\t</ce>\n</economycore>'))
S=M+'cfgeventspawns.xml';s=open(S).read();p=re.search(r'[ \t]*<pos [^>]*/>\r?\n',s)[0];open(S,'w',newline='').write(s.replace(p,p+p,1))
H=lambda:{f:hashlib.md5(open(f,'rb').read()).hexdigest() for f in glob.glob(M+'**/*.xml',recursive=True)}
h=H();conn();api('mods');r=api('verify')
i=[i for i in r['report']['issues'] if 'Ménage' in i['title']][0];print(i['title'],i['items']);r=api('fix',ID=i['id'],N=0);print(r.get('msg'))
print('fichiers touchés',[f[len(M):] for f,x in H().items() if h.get(f)!=x])
n=collections.Counter(x.get('name') for x in ET.parse(L).getroot().findall('type'));print('restes en double',[k for k,v in n.items() if v>1],'refusé encore là','TWP_JasonMask' in n,'objets',len(b),'->',len(n))
print('bon réglage gardé',re.search(r'<type name="%s">.*?</type>'%re.search('name="([^"]+)"',b[5])[1],open(L).read(),re.S)[0].split()==b[5].split())
k=collections.Counter((ce.get('folder'),f.get('name')) for ce in ET.parse(C).getroot().findall('ce') for f in ce.findall('file'));print('déclarations en double',[x for x,v in k.items() if v>1])
print('encore signalé',[i['title'] for i in api('verify')['report']['issues'] if 'Ménage' in i['title']])
