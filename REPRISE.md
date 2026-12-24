# REPRISE — Lunarkade Loot
État au 24 décembre 2026, 4 h 30. Seul fichier à lire pour reprendre. Ce dépôt est public : aucune information personnelle ici.

## But
Outil Windows, en français et simple, qui répare le spawn (véhicules, armes, objets) d'un serveur DayZ Expansion hébergé sur Pelican. Claude écrit tout ; l'auteur installe, teste et renvoie un export. Nom définitif : Lunarkade Loot (anciens noms : Stryx Doctor, puis Outil Spawn DayZ). « DayZ » seulement dans les descriptions.

## Où on en est
- Version 0.14.0 : `placed` (tidy.go) met à 0 les objets que le jeu crée lui-même et garde leur durée de vie longue ; pièces de `cfgignorelist.xml` retirées de nos équipements ; `extraVehicles` compare avec la sauvegarde d'avant le premier « trop de couleurs » ; `refusals` condamne aussi les objets dérivés d'un nom inconnu, sauf si un objet du même genre est sur la carte. Essai : `tests/nouv.py`.
- Version 0.13.1 : liste de problèmes vide envoyée comme `[]` et non `null`. Essai : `tests/vide.py` (à lancer après `cycle.py`).
- Version 0.13.0 : `refuse.go` retient les objets de mods refusés par le serveur (effacé si le mod est mis à jour), `tidy.go` fait le ménage dans les fichiers de l'outil après chaque correction, `relieve` vide d'un coup les zones pleines. Règle : après correction, aucun problème ne doit revenir. Essai obligatoire avant publication : `tests/cycle.py` (carte neuve à chaque tour, rien au tour 3), puis `tidy.py` et `tidy2.py`.
- Version 0.12.0 : `decl.go`, onglet « Déclarations » et `proof()` (relecture de cfgeconomycore.xml après chaque correction). `oldCopy` ne traite jamais un dossier où l'outil a écrit comme une vieille copie. Essai : `tests/dec.py`.
- Version 0.11.3 : la mise à jour lit le numéro du dernier commit de `telechargement` (`freshBase`), car GitHub garde 5 minutes l'ancien contenu de la branche, même avec `?t=`.
- Version 0.11.1 : page Mods, champ `Alt` (couleur laissée de côté, même famille déjà en jeu) et `joinEvents` (complète un groupe existant) dans `build.go`.
- Version 0.11.0 : `balance.go`. `lootIssue` plafonne les copies (3 par défaut, chargeurs x2, munitions x3) seulement dans les lieux entièrement pleins ; `varietyIssue` garde 1 ou 2 couleurs par modèle (même p3d ou même nom sans couleur), sans jamais retirer une version présente sur la carte. Contrôle : `tests/bal.py` puis `tests/balck.py`. Pas encore vérifié en jeu.
- Version 0.10.0 : `why.go` explique chaque nom refusé par le serveur (causes : scope, parent, renomme, variante, deplace, retire, modabsent, origine). Règle : les chiffres d'un nom doivent être identiques pour proposer un remplacement (2107 n'est pas 2109). `moved` liste les objets déplacés par leur auteur, avec source vérifiée. Essai : `SRV=/tmp/srv MODS=<mods.json> go test -run Why -v .`
- Version 0.9.1 : onglet « Sur la carte », raison et bouton « Corriger » sous chaque véhicule manquant (`why` dans `ui.html`).
- Version 0.9.0 : « Corriger » trouve et place seul les emplacements de tous les véhicules (`spotIssue` et `placeSpots` dans `room.go`). `obst.go` lit la vraie taille des modèles (en-tête p3d, boîte symétrique, la position du .wrp est son centre) et les objets ajoutés (`.map`, `.json`, `.c` de la mission, bases vues dans la sauvegarde). Orientation prouvée par `TestWalls`, points contrôlés par `tests/verif.py`. Pas encore vérifié en jeu.
- Version 0.8.0 : `terrain.go` lit la carte (.wrp : altitude, arbres, bâtiments, routes), `spots.go` trouve des emplacements plats et dégagés et dessine la carte (onglet « Emplacements »). Le terrain est lu une fois sur le serveur (235 Mo) puis gardé sur le PC. L'auteur refuse qu'on réutilise les sites d'hélicoptères écrasés. Pas encore vérifié en jeu.
- Version 0.7.0 : nouveau nom et nouvelle icône ; `move.go` reprend l'ancien dossier de réglages `StryxDoctor`. Passage 0.6.0 et 0.6.1 vers 0.7.0 testé sous Linux (`tests/migration.py`).
- Version 0.6.1 : `room.go` calcule la place libre (mapgroupproto et mapgrouppos) et transforme les résultats de la carte en problèmes corrigeables. Constat sur le serveur de l'auteur : véhicules tous apparus, environ 1 000 armes absentes car 5 900 objets visent les seules zones militaires (1 850 places), 193 pièces en « lootdispatch » impossibles à poser. Effet en jeu des corrections pas encore vérifié.
- Version 0.6.0 : mise à jour automatique depuis la branche `telechargement` de ce dépôt (`update.go`). Le remplacement est testé sous Linux, pas encore sous Windows.
- 0.5.0 : onglet « Sur la carte ». Lecture vérifiée sur les versions 0x25 et 0x27.
- Fini : connexion SFTP, analyse, correction, sauvegarde et restauration, export, lecture des mods (PBO), dossier `_ce` par mod, atelier 3D, objets cassés mis de côté.

## Prochaine action
Lire l'export d'après correction et redémarrage : `carte.json`, les états « plein » et « absent » doivent avoir fortement baissé. Vérifier aussi que la mise à jour automatique a marché sous Windows, que des véhicules sont apparus aux nouveaux points, et la ligne « Terrain » du rapport (combien de modèles mesurés).

## Interdits et choix définitifs
- Ne jamais modifier les fichiers d'origine de DayZ, sauf la déclaration dans `cfgeconomycore.xml` et les positions dans `cfgeventspawns.xml`.
- Anciens noms techniques à garder : le dépôt `outil-spawn-dayz` et le fichier `OutilSpawnDayZ-X.Y.Z.exe` (les vieilles versions ne cherchent que ça), et les fichiers `stryx_…` déjà sur un serveur (`ownName` et `ownDir` dans `build.go`). Les nouveaux fichiers commencent par `lunarkade_`.
- Toujours sauvegarder avant d'écrire. Mot de passe jamais enregistré.
- Un modèle 3D cassé n'est pas réparé : l'objet est mis de côté.
- Ne pas recopier de code GPL (dayzmake).
- Ne jamais mettre d'export ou de fichier de serveur dans ce dépôt.

## Travailler
- `./preparer.sh` télécharge les bibliothèques et compile tout. proxy.golang.org est inaccessible, d'où GitHub.
- `outil/` : `scan.go` et `vehicles.go` analyse, `groups.go` véhicules groupés, `mods.go` lecture des mods, `build.go` création des dossiers `_ce` et atelier, `model.go` 3D et textures, `preview.go` assemblage, `check.go` lecture de la carte (format expliqué en tête ; code d'un nom = x*37 + lettre, en minuscules), `main.go` serveur local, `ui.html` interface.
- `tests/` : `t.sh good|bad` monte un faux serveur ; `call.py` appelle l'outil ; `mkbin.py` fabrique une carte et `ck.py` la vérifie ; `real.sh` rejoue un vrai export (chemins à adapter).
- Terrain : `TERRAIN=<.wrp> SPAWNS=<cfgeventspawns.xml> go test -run 'Terrain|Spots|Walls' -v .` (avec `PBOS=<dossier Addons>`) ; écran : `tests/ui7.py`. Logo : `logo/`.
- Vitesse : `big.py` crée un gros serveur, `perf.py` chronomètre, `delay.py` ajoute la latence. À refaire après tout changement dans `mods.go` ou `build.go`.
- Publier une version : changer `version` dans `outil/main.go`, écrire `nouveautes.txt` en français, lancer `preparer.sh`, pousser `main`, puis `publier.sh`. Les releases GitHub ne sont pas permises depuis les conversations Claude ; l'auteur a autorisé cette branche à la place.
- Essai de la mise à jour : `tests/maj.py`.
- Version : constante `version` dans `main.go`.
