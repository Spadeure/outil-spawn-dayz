package main

// Mise à jour depuis GitHub : on lit la dernière version publiée, on vérifie
// l'empreinte du fichier, puis l'outil se remplace et se relance.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// modifiables à la compilation, pour les essais
var (
	updAPI = "https://api.github.com/repos/Spadeure/outil-spawn-dayz/releases/latest"
	updDL  = "https://github.com/Spadeure/outil-spawn-dayz/releases/download/"
)

const updFile = "OutilSpawnDayZ.exe"

type release struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Newer   bool   `json:"newer"`
	url     string
	sum     string
	size    int64
}

func newer(a, b string) bool { // a plus récente que b
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		p, q := 0, 0
		if i < len(x) {
			p = atoi(x[i])
		}
		if i < len(y) {
			q = atoi(y[i])
		}
		if p != q {
			return p > q
		}
	}
	return false
}

func lastRelease() (*release, error) {
	q, _ := http.NewRequest("GET", updAPI, nil)
	q.Header.Set("Accept", "application/vnd.github+json")
	q.Header.Set("User-Agent", "OutilSpawnDayZ/"+version)
	r, err := (&http.Client{Timeout: 12 * time.Second}).Do(q)
	if err != nil {
		return nil, errors.New("Impossible de joindre GitHub. Vérifie ta connexion Internet.")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub ne donne pas la dernière version (réponse %d). Réessaie plus tard.", r.StatusCode)
	}
	var j struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&j); err != nil {
		return nil, errors.New("La réponse de GitHub est illisible. Réessaie plus tard.")
	}
	o := &release{Version: strings.TrimPrefix(j.Tag, "v"), Notes: strings.TrimSpace(j.Body)}
	for _, a := range j.Assets {
		if a.Name == updFile && strings.HasPrefix(a.URL, updDL) && strings.HasPrefix(a.Digest, "sha256:") {
			o.url, o.sum, o.size = a.URL, strings.TrimPrefix(a.Digest, "sha256:"), a.Size
		}
	}
	o.Newer = o.url != "" && newer(o.Version, version)
	return o, nil
}

func selfPath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if q, err := filepath.EvalSymlinks(p); err == nil {
		p = q
	}
	return p, nil
}

// update télécharge, vérifie et met en place la nouvelle version. L'ancienne reste à côté (.old) jusqu'au prochain lancement.
func (a *App) update() error {
	r, err := lastRelease()
	if err != nil {
		return err
	}
	if !r.Newer {
		return errors.New("Tu as déjà la dernière version.")
	}
	if r.size <= 0 || r.size > 200<<20 {
		return errors.New("Le fichier publié n'a pas une taille normale. Rien n'a été changé.")
	}
	self, err := selfPath()
	if err != nil {
		return err
	}
	a.say("Téléchargement de la version " + r.Version)
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Get(r.url)
	if err != nil {
		return errors.New("Le téléchargement a échoué. Rien n'a été changé.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Le téléchargement a échoué (réponse %d). Rien n'a été changé.", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, r.size+1))
	if err != nil {
		return errors.New("Le téléchargement s'est interrompu. Rien n'a été changé.")
	}
	h := sha256.Sum256(b)
	if int64(len(b)) != r.size || !strings.EqualFold(hex.EncodeToString(h[:]), r.sum) || runtime.GOOS == "windows" && !strings.HasPrefix(string(b[:2]), "MZ") {
		return errors.New("Le fichier reçu est abîmé. Rien n'a été changé, réessaie.")
	}
	a.say("Installation")
	neu, old := self+".new", self+".old"
	if err := os.WriteFile(neu, b, 0o755); err != nil {
		return errors.New("Windows refuse d'écrire dans le dossier de l'outil. Déplace le dossier dans tes Documents, puis réessaie.")
	}
	os.Remove(old)
	if err := os.Rename(self, old); err != nil {
		os.Remove(neu)
		return errors.New("Windows refuse de remplacer l'outil. Déplace le dossier dans tes Documents, puis réessaie.")
	}
	if err := os.Rename(neu, self); err != nil {
		os.Rename(old, self)
		os.Remove(neu)
		return errors.New("Le remplacement a échoué, l'ancienne version a été remise.")
	}
	c := exec.Command(self)
	c.Dir = filepath.Dir(self)
	c.Stdout = os.Stdout
	if err := c.Start(); err != nil {
		os.Remove(self)
		os.Rename(old, self)
		return errors.New("La nouvelle version ne se lance pas, l'ancienne a été remise.")
	}
	return nil
}

func cleanOld() { // l'ancienne version met un instant à se fermer
	if p, err := selfPath(); err == nil {
		for i := 0; i < 20; i++ {
			if err := os.Remove(p + ".old"); err == nil || os.IsNotExist(err) {
				return
			}
			time.Sleep(time.Second)
		}
	}
}
