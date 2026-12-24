#!/bin/bash
# Publie dist/LunarkadeLoot.exe dans la branche « telechargement » : l'outil la proposera tout seul.
# « OutilSpawnDayZ-X.Y.Z.exe » est l'ancien nom technique : les versions 0.6.0 et 0.6.1 ne cherchent que celui-là. Le garder.
# Méthode autorisée par l'auteur du dépôt le 24 décembre 2026.
# Avant : changer « version » dans outil/main.go, écrire nouveautes.txt, lancer preparer.sh.
set -e
cd "$(dirname "$0")"
V=$(grep -oP '^const version = "\K[^"]+' outil/main.go)
D=$(mktemp -d)
U=$(git remote get-url origin)
if git ls-remote --exit-code --heads "$U" telechargement >/dev/null; then
  git clone -q --depth 1 -b telechargement "$U" "$D/t"
else
  git init -q -b telechargement "$D/t"
  git -C "$D/t" remote add origin "$U"
fi
find "$D/t" -maxdepth 1 -name 'OutilSpawnDayZ-*.exe' -delete
cp dist/LunarkadeLoot.exe "$D/t/OutilSpawnDayZ-$V.exe"
cp dist/LunarkadeLoot.exe "$D/t/LunarkadeLoot.exe"
cp LICENCES-TIERS.txt "$D/t/"
python3 - "$D/t" "$V" <<'P'
import sys, json, hashlib
d, v = sys.argv[1:]
f = f'OutilSpawnDayZ-{v}.exe'
b = open(f'{d}/{f}', 'rb').read()
json.dump({'version': v, 'nouveautes': open('nouveautes.txt').read().strip(), 'fichier': f,
           'sha256': hashlib.sha256(b).hexdigest(), 'taille': len(b)},
          open(d + '/version.json', 'w'), ensure_ascii=False, indent=1)
open(d + '/README.md', 'w').write(f"""# Télécharger Lunarkade Loot

**[Télécharger la version {v}](https://raw.githubusercontent.com/Spadeure/outil-spawn-dayz/telechargement/LunarkadeLoot.exe)**

Ensuite, l'outil se met à jour depuis son propre bandeau.
""")
P
cd "$D/t"
git add -A
git -c user.name=Spadeure -c user.email=Spadeure@users.noreply.github.com commit -qm "Version $V"
git push -q origin telechargement
echo "Publié : $V"
