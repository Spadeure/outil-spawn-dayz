import os,shutil,sys,re
R='/home/claude/ref/';S='/tmp/srv';shutil.rmtree(S,ignore_errors=True);M=S+'/mpmissions/dayzOffline.chernarusplus'
shutil.copytree(R+'ce/dayzOffline.chernarusplus',M);shutil.copytree(R+'exp/Template/Chernarus/expansion_ce',M+'/expansion_ce')
rd=lambda p:open(M+'/'+p).read()
def wr(p,t):os.makedirs(os.path.dirname(M+'/'+p),exist_ok=True);open(M+'/'+p,'w').write(t)
open(S+'/serverDZ.cfg','w').write('hostname="x";\nclass Missions\n{\n class DayZ\n {\n  template="dayzOffline.chernarusplus"; // carte\n };\n};\n')
os.makedirs(S+'/profiles')
CE='\t<ce folder="expansion_ce">\n\t\t<file name="expansion_types.xml" type="types" />\n\t\t<file name="expansion_spawnabletypes.xml" type="spawnabletypes" />\n\t\t<file name="expansion_events.xml" type="events" />\n\t</ce>\n'
c=rd('cfgeconomycore.xml').replace('</economycore>',CE+'</economycore>')
if sys.argv[1]=='good':
  x=open(R+'exp/Template/Chernarus/cfgeventspawns.xml').read()
  body=x[x.index('<eventposdef>')+13:x.index('</eventposdef>')]
  wr('cfgeventspawns.xml',rd('cfgeventspawns.xml').replace('</eventposdef>',body+'</eventposdef>'))
if sys.argv[1]=='bad':
  c=c.replace('expansion_events.xml','Expansion_Events.xml').replace('</economycore>','\t<ce folder="morefood_ce">\n\t\t<file name="types.xml" type="event" />\n\t</ce>\n\t<ce folder="vieux_ce">\n\t\t<file name="a.xml" type="types" />\n\t</ce>\n</economycore>')
  c=re.sub(r'\t<classes>.*?</classes>\n','',c,flags=re.S)
  wr('morefood_ce/types.xml','<types>\n <type name="MF_Burger">\n  <nominal>5</nominal>\n  <min>9</min>\n  <category name="foods"/>\n  <usage name="Town & Co"/>\n  <usage name="Vilage"/>\n </type>\n</types>\n<types>\n <type name="MF_Pizza">\n  <nominal>0</nominal>\n  <category name="zzzzzzzz"/>\n </type>\n</types>\n')
  wr('moto_ce/events.xml','<events>\r\n <event name="VehicleRusMoto">\r\n  <nominal>6</nominal>\r\n  <max>6</max>\r\n  <position>fixed</position>\r\n  <active>1</active>\r\n  <children>\r\n   <child type="RUS_Moto" min="1" max="3"/>\r\n  </children>\r\n </event>\r\n</events>\r\n')
  wr('db/economy.xml',rd('db/economy.xml').replace('<vehicles init="1" load="1" respawn="1"','<vehicles init="0" load="1" respawn="1"'))
  e=rd('db/events.xml');i=e.index('VehicleSedan02');e=e[:i]+e[i:].replace('<nominal>8</nominal>','<nominal>0</nominal>',1);wr('db/events.xml',e)
  open(S+'/profiles/DayZServer_2026-12-20.RPT','w').write('20:00:00.1 !!! [CE][offlineDB] :: Type \'ExpansionBus_Weeb\' will be ignored. (Type does not exist. (Typo?))\n20:00:00.2 !!! [CE] :: Unknown category: \'foods\'.\n20:00:01.0 [CE][DE] DynamicEvent "VehicleUAZ" does not have position \'player\', so it needs configured positions.\n20:00:01.0 [CE][DE] DynamicEvent "VehicleUAZ" setup is invalid, event will be disabled.\n')
wr('cfgeconomycore.xml',c)
