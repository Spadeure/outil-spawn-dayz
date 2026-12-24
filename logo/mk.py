import math
from playwright.sync_api import sync_playwright as P
K=math.sqrt(3)/2
def pts(l):return ' '.join(f'{x:.1f},{y:.1f}' for x,y in l)
def crate(cx,cy,s,cols=('#c9a6ff','#7b3ff2','#4a1fb0'),edge='#1a0f33',lat='#ffc45c',simple=False):
    top=[(0,-s),(K*s,-s/2),(0,0),(-K*s,-s/2)];L=[(-K*s,-s/2),(0,0),(0,s),(-K*s,s/2)];R=[(K*s,-s/2),(0,0),(0,s),(K*s,s/2)]
    mv=lambda l:[(cx+x,cy+y) for x,y in l]
    def inset(q,t):
        mx=sum(p[0] for p in q)/4;my=sum(p[1] for p in q)/4;return [(mx+(x-mx)*t,my+(y-my)*t) for x,y in q]
    w=s*.055
    o=f'<g stroke="{edge}" stroke-width="{w:.1f}" stroke-linejoin="round">'
    for q,c in((top,cols[0]),(L,cols[1]),(R,cols[2])):o+=f'<polygon points="{pts(mv(q))}" fill="{c}"/>'
    o+='</g>'
    if not simple:
        for q,c in((top,'#e6d6ff'),(L,'#8f5bff'),(R,'#5c2bcf')):
            o+=f'<polygon points="{pts(mv(inset(q,.62)))}" fill="{c}" opacity=".75"/>'
    # couvercle et attache dorée qui passe l'arête avant
    a=.30
    band=lambda t,h:[(-K*s*t,-s/2*t+0),(0,0),(0,h*s),(-K*s*t,-s/2*t+h*s)]
    b=.24;y0=.0
    lL=[(-K*s*b,-s/2*b),(0,0),(0,.46*s),(-K*s*b,.46*s-s/2*b)];lR=[(-x,y) for x,y in lL]
    tp=[(0,-s*b),(K*s*b,-s/2*b),(0,0),(-K*s*b,-s/2*b)]
    o+=f'<g stroke="{edge}" stroke-width="{w*.8:.1f}" stroke-linejoin="round"><polygon points="{pts(mv(tp))}" fill="#fff0c9"/><polygon points="{pts(mv(lL))}" fill="{lat}"/><polygon points="{pts(mv(lR))}" fill="#e2932a"/></g>'
    return o
defs='''<defs><linearGradient id="bg" x1="0" y1="0" x2=".7" y2="1"><stop offset="0" stop-color="#5a2bc4"/><stop offset="1" stop-color="#1d1042"/></linearGradient>
<linearGradient id="mo" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#b98cff"/></linearGradient>
<radialGradient id="gl"><stop offset="0" stop-color="#a66bff" stop-opacity=".75"/><stop offset="1" stop-color="#a66bff" stop-opacity="0"/></radialGradient></defs>'''
box='<rect width="512" height="512" rx="112" fill="url(#bg)"/>'
def moon(cx,cy,r,dx,dy,r2,fill='url(#mo)'): # croissant : cercle r moins cercle r2 décalé
    d=math.hypot(dx,dy);a=(r*r-r2*r2+d*d)/(2*d);h=math.sqrt(r*r-a*a);ux,uy=dx/d,dy/d
    p=(cx+a*ux-h*uy,cy+a*uy+h*ux);q=(cx+a*ux+h*uy,cy+a*uy-h*ux)
    return f'<path d="M{p[0]:.1f} {p[1]:.1f}A{r} {r} 0 1 1 {q[0]:.1f} {q[1]:.1f}A{r2} {r2} 0 1 0 {p[0]:.1f} {p[1]:.1f}z" fill="{fill}"/>'
svg=lambda b:f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">{defs}{box}{b}</svg>'
A=svg('<circle cx="250" cy="262" r="230" fill="url(#gl)" opacity=".6"/>'+moon(236,244,186,78,-44,158)+crate(300,290,128))
# B : loupe-lune, la caisse au centre
B=svg('<line x1="352" y1="352" x2="430" y2="430" stroke="#ffc45c" stroke-width="54" stroke-linecap="round"/>'+'<circle cx="222" cy="222" r="150" fill="#1a0f33"/><circle cx="222" cy="222" r="150" fill="url(#gl)" opacity=".7"/>'+moon(222,222,178,34,34,142)+'<circle cx="222" cy="222" r="164" fill="none" stroke="#b98cff" stroke-width="18" opacity=".55"/>'+crate(222,222,92))
# C : caisse ouverte, la lune en sort
def openc():
    s=138;cx,cy=256,300;mv=lambda l:[(cx+x,cy+y) for x,y in l];e='#1a0f33'
    top=[(0,-s),(K*s,-s/2),(0,0),(-K*s,-s/2)]
    beam=f'<polygon points="{pts(mv([(-K*s*.86,-s/2),(-K*s*1.15,-s*1.75),(K*s*1.15,-s*1.75),(K*s*.86,-s/2),(0,-s*.06)]))}" fill="url(#be)"/>'
    d='<linearGradient id="be" x1="0" y1="1" x2="0" y2="0"><stop offset="0" stop-color="#c79bff" stop-opacity=".95"/><stop offset="1" stop-color="#a66bff" stop-opacity="0"/></linearGradient>'
    L=[(-K*s,-s/2),(0,0),(0,s*.9),(-K*s,s*.4)];R=[(-x,y) for x,y in L]
    o=d+f'<polygon points="{pts(mv(top))}" fill="#e9dcff" stroke="{e}" stroke-width="8" stroke-linejoin="round"/>'
    o+=beam+moon(256,150,74,26,-16,62)
    o+=f'<g stroke="{e}" stroke-width="8" stroke-linejoin="round"><polygon points="{pts(mv(L))}" fill="#7b3ff2"/><polygon points="{pts(mv(R))}" fill="#4a1fb0"/></g>'
    ins=lambda q,t:(lambda mx,my:[(mx+(x-mx)*t,my+(y-my)*t) for x,y in q])(sum(p[0] for p in q)/4,sum(p[1] for p in q)/4)
    o+=f'<polygon points="{pts(mv(ins(L,.64)))}" fill="#9364ff"/><polygon points="{pts(mv(ins(R,.64)))}" fill="#6233d6"/>'
    b=.26;lL=[(-K*s*b,-s/2*b),(0,0),(0,.42*s),(-K*s*b,.42*s-s/2*b)];lR=[(-x,y) for x,y in lL]
    return o+f'<g stroke="{e}" stroke-width="7" stroke-linejoin="round"><polygon points="{pts(mv(lL))}" fill="#ffc45c"/><polygon points="{pts(mv(lR))}" fill="#e2932a"/></g>'
C=svg(openc())
for n,s in zip('ABC',(A,B,C)):open(f'{n}.svg','w').write(s)
if __name__=='__main__':
  h='<body style="margin:0;background:#e9e9ee;display:flex;flex-wrap:wrap;gap:24px;padding:24px;width:1100px">'
  for i,s in enumerate((A,B,C)):
    for g in('bg','mo','gl','be'):s=s.replace(f'"{g}"',f'"{g}{i}"').replace(f'#{g})',f'#{g}{i})')
    z=lambda n:s.replace('<svg ',f'<svg width="{n}" height="{n}" ')
    h+=f'<div style="width:340px">{z(320)}<div style="display:flex;gap:16px;align-items:end;margin-top:14px">{z(64)}{z(32)}{z(16)}</div></div>'
  with P() as p:
    b=p.chromium.launch(executable_path='/usr/bin/google-chrome');g=b.new_page(viewport={'width':1148,'height':480});g.set_content(h);g.screenshot(path='v.png');b.close()
