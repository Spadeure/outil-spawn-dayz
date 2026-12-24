python3 mk.py $1; pkill -x fakesrv; pkill -x doctor; sleep .3; rm -rf /tmp/cfgd /tmp/orig; cp -a /tmp/srv /tmp/orig
/tmp/fakesrv /tmp/srv & sleep .4
STRYX_DIR=/tmp/cfgd /tmp/doctor > /tmp/url & sleep .6
