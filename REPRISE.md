# REPRISE — Outil Spawn DayZ
État au 24 décembre 2026, 1 h 45. Seul fichier à lire pour reprendre. Ce dépôt est public : aucune information personnelle ici.

## But
Outil Windows, en français et simple, qui répare le spawn (véhicules, armes, objets) d'un serveur DayZ Expansion hébergé sur Pelican. Claude écrit tout ; l'auteur installe, teste et renvoie un export. Nom provisoire, à changer plus tard (l'ancien, Stryx Doctor, est abandonné pour une question de marque).

## Où on en est
- Version 0.6.0 : mise à jour automatique depuis la branche `telechargement` de ce dépôt (`update.go`). Le remplacement est testé sous Linux, pas encore sous Windows.
- 0.5.0 : onglet « Sur la carte ». Lecture vérifiée sur d'anciennes sauvegardes (version 0x25), pas encore sur la version 0x27.
- Fini : connexion SFTP, analyse, correction, sauvegarde et restauration, export, lecture des mods (PBO), dossier `_ce` par mod, atelier 3D, objets cassés mis de côté.

## Prochaine action
Lire le prochain export : `carte.json` d'abord (si `err` ou `head` sont remplis, adapter `check.go` au format), puis `rapport.txt`, `mods.json`, `journal_serveur.txt`.
Ensuite : vérifier les objets « pas trouvés » mod par mod.

## Interdits et choix définitifs
- Ne jamais modifier les fichiers d'origine de DayZ, sauf la déclaration dans `cfgeconomycore.xml` et les positions dans `cfgeventspawns.xml`.
- Garder le préfixe `stryx_`, le dossier `stryx_ce` et le dossier de réglages `StryxDoctor` : des fichiers existent déjà avec ces noms.
- Toujours sauvegarder avant d'écrire. Mot de passe jamais enregistré.
- Un modèle 3D cassé n'est pas réparé : l'objet est mis de côté.
- Ne pas recopier de code GPL (dayzmake).
- Ne jamais mettre d'export ou de fichier de serveur dans ce dépôt.

## Travailler
- `./preparer.sh` télécharge les bibliothèques et compile tout. proxy.golang.org est inaccessible, d'où GitHub.
- `outil/` : `scan.go` et `vehicles.go` analyse, `groups.go` véhicules groupés, `mods.go` lecture des mods, `build.go` création des dossiers `_ce` et atelier, `model.go` 3D et textures, `preview.go` assemblage, `check.go` lecture de la carte (format expliqué en tête ; code d'un nom = x*37 + lettre, en minuscules), `main.go` serveur local, `ui.html` interface.
- `tests/` : `t.sh good|bad` monte un faux serveur ; `call.py` appelle l'outil ; `mkbin.py` fabrique une carte et `ck.py` la vérifie ; `real.sh` rejoue un vrai export (chemins à adapter).
- Vitesse : `big.py` crée un gros serveur, `perf.py` chronomètre, `delay.py` ajoute la latence. À refaire après tout changement dans `mods.go` ou `build.go`.
- Publier une version : changer `version` dans `outil/main.go`, écrire `nouveautes.txt` en français, lancer `preparer.sh`, pousser `main`, puis `publier.sh`. Les releases GitHub ne sont pas permises depuis les conversations Claude ; l'auteur a autorisé cette branche à la place.
- Essai de la mise à jour : `tests/maj.py`.
- Version : constante `version` dans `main.go`.
