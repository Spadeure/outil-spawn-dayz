import struct
from mk import *
from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
art='<circle cx="262" cy="262" r="236" fill="url(#gl)" opacity=".55"/>'+moon(240,240,190,80,-46,161)+crate(312,300,132)
icon=svg(art)
# petites tailles : formes plus grosses, sans détails
small=svg(moon(232,236,206,92,-52,170,'#ece0ff')+crate(320,318,156,simple=True,edge='#0f0a1f'))
free=f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="36 36 404 420">{defs}{moon(240,240,190,80,-46,161)}{crate(312,300,132)}</svg>'
def word(t,x,y,size,w,fill,tr=0):
    f=TTFont(f'f/package/files/sora-latin-{w}-normal.woff2');gs=f.getGlyphSet();cm=f.getBestCmap();k=size/f['head'].unitsPerEm;o=''
    for c in t:
        g=cm[ord(c)];p=SVGPathPen(gs);gs[g].draw(TransformPen(p,(k,0,0,-k,x,y)));o+=p.getCommands();x+=f['hmtx'][g][0]*k+tr
    return f'<path d="{o}" fill="{fill}"/>',x
def horiz(c1,c2):
    b,x2=word('Loot',540,384,240,800,c1);_,x0=word('LUNARKADE',552,176,64,600,c2);a,x1=word('LUNARKADE',552,176,64,600,c2,(x2-8-x0)/8);W=int(max(x1,x2))+40
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} 512">{defs}<g transform="translate(20 20) scale(.92)">{icon[icon.index("<rect"):-6]}</g>{a}{b}</svg>',W
dark,W=horiz('#ffffff','#b98cff');light,_=horiz('#1a0f33','#6d2ff0')
for n,s in(('Lunarkade_Loot_icone',icon),('Lunarkade_Loot_icone_petite',small),('Lunarkade_Loot_sans_fond',free),('Lunarkade_Loot_logo_fond_sombre',dark),('Lunarkade_Loot_logo_fond_clair',light)):open(n+'.svg','w').write(s)
im=[]
with P() as p:
    b=p.chromium.launch(executable_path='/usr/bin/google-chrome')
    def shot(s,w,h,path=None,bg='transparent'):
        g=b.new_page(viewport={'width':w,'height':h});g.set_content(f'<body style="margin:0;background:{bg}">'+s.replace('<svg ',f'<svg width="{w}" height="{h}" style="display:block" ',1));r=g.screenshot(omit_background=True,**({'path':path} if path else {}));g.close();return r
    for n in(16,24,32,48,64,128,256):im.append((n,shot(small if n<=32 else icon,n,n)))
    shot(icon,1024,1024,'Lunarkade_Loot_icone.png');shot(free,970,1008,'Lunarkade_Loot_sans_fond.png')
    shot(dark,W,512,'Lunarkade_Loot_logo_fond_sombre.png');shot(light,W,512,'Lunarkade_Loot_logo_fond_clair.png')
    u=lambda s,i:(lambda t:t)(__import__('re').sub(r'(["#])(bg|mo|gl)(["\)])',lambda m:m[1]+m[2]+i+m[3],s))
    z=lambda s,w,h,i:u(s,i).replace('<svg ',f'<svg width="{w}" height="{h}" ',1)
    pv=f'''<body style="margin:0;width:1200px;height:760px;background:#130f1c;display:grid;grid-template-columns:1fr 1fr;grid-template-rows:470px 290px">
<div style="display:grid;place-items:center">{z(icon,360,360,'a')}</div><div style="display:grid;place-items:center;align-content:center">{z(dark,int(W*.42),215,'b')}</div>
<div style="background:#f4f1fa;display:grid;place-items:center">{z(light,int(W*.36),184,'c')}</div><div style="background:#221a35;display:flex;gap:34px;align-items:center;justify-content:center">{z(icon,128,128,'d')}{z(icon,64,64,'e')}{z(small,32,32,'f')}{z(small,16,16,'g')}</div></body>'''
    g=b.new_page(viewport={'width':1200,'height':760});g.set_content(pv);g.screenshot(path='Lunarkade_Loot_apercu.png');b.close()
o=struct.pack('<HHH',0,1,len(im));off=6+16*len(im);d=b''
for n,x in im:o+=struct.pack('<BBBBHHII',n%256,n%256,0,0,1,32,len(x),off+len(d));d+=x
open('Lunarkade_Loot.ico','wb').write(o+d);print(W)
