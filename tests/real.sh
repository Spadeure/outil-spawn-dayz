rm -rf /tmp/srv; mkdir -p /tmp/srv/profiles; X=/home/claude/exp1; cp -r $X/fichiers/mpmissions /tmp/srv/
printf 'class DayZ {\n template="dayzOffline.chernarusplus";\n};\n' > /tmp/srv/serverDZ.cfg; cp $X/journal_serveur.txt /tmp/srv/profiles/DayZServer_2026-12-23_20-44-59.RPT; truncate -s 4974178304 /tmp/srv/core.379
U=/mnt/user-data/uploads; ln -s $U/Addons /tmp/srv/addons; for m in $(ls $U/221100); do ln -s $U/221100/$m /tmp/srv/@$m; done
printf 'name = "RUSForma_vehicles";' > /dev/null
find /tmp/srv/mpmissions -exec touch -d '1 day ago' {} +
pkill -x fakesrv; pkill -x doctor; sleep .3; rm -rf /tmp/cfgd /tmp/orig; cp -a --sparse=always /tmp/srv /tmp/orig
/tmp/fakesrv /tmp/srv & sleep .4
STRYX_DIR=/tmp/cfgd /tmp/doctor > /tmp/url & sleep .6
