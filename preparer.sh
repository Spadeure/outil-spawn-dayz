#!/bin/bash
# Prépare un espace vide : bibliothèques Go (depuis GitHub), outil de test, faux serveur Pelican, exe Windows.
set -e; cd "$(dirname "$0")"; mkdir -p libs dist
for x in "pkg/sftp sftp" "golang/crypto crypto" "golang/sys sys" "golang/term term" "kr/fs fs"; do set -- $x; u=https://github.com/$1
 [ -d libs/$2 ] || { t=$(git ls-remote --tags --refs $u | sed 's|.*refs/tags/||' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1); git clone -q --depth 1 -b $t $u libs/$2; }; done
export GOFLAGS=-mod=mod GOPROXY=off GONOSUMDB=*
(cd outil && go vet . && go build -o /tmp/doctor . && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o ../dist/OutilSpawnDayZ.exe .)
(cd tests && go build -o /tmp/fakesrv .)
echo "OK : /tmp/doctor (test), /tmp/fakesrv (faux serveur), dist/OutilSpawnDayZ.exe"
