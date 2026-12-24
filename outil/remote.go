package main

// Accès aux fichiers du serveur par SFTP (celui de Pelican/Wings, port 2022).

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type Info struct {
	Name  string
	Dir   bool
	Size  int64
	Mtime int64
}

type FS interface {
	List(dir string) ([]Info, error)
	Read(p string, limit int64) ([]byte, error)
	Write(p string, data []byte) error
	Remove(p string) error
	Mkdir(p string) error
	Rmdir(p string) error
	Open(p string) (File2, error)
	Close()
}

type File2 interface {
	io.ReaderAt
	io.Closer
}

type sftpFS struct {
	cl *sftp.Client
	sh *ssh.Client
}

var errHostKey = errors.New("hostkey")

func dialSFTP(host string, port int, user, pass, knownKey string) (FS, string, error) {
	seen := ""
	kb := func(_, _ string, qs []string, _ []bool) ([]string, error) {
		a := make([]string, len(qs))
		for i := range a {
			a[i] = pass
		}
		return a, nil
	}
	cfg := &ssh.ClientConfig{
		User:    user,
		Auth:    []ssh.AuthMethod{ssh.Password(pass), ssh.KeyboardInteractive(kb)},
		Timeout: 10 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			seen = ssh.FingerprintSHA256(k)
			if knownKey != "" && knownKey != seen {
				return errHostKey
			}
			return nil
		},
	}
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	sh, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, seen, err
	}
	cl, err := sftp.NewClient(sh)
	if err != nil {
		sh.Close()
		return nil, seen, err
	}
	return &sftpFS{cl, sh}, seen, nil
}

func (f *sftpFS) List(dir string) ([]Info, error) {
	l, err := f.cl.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(l))
	for _, i := range l {
		isDir := i.IsDir()
		if i.Mode()&os.ModeSymlink != 0 {
			if st, e := f.cl.Stat(path.Join(dir, i.Name())); e == nil {
				isDir = st.IsDir()
			}
		}
		out = append(out, Info{i.Name(), isDir, i.Size(), i.ModTime().Unix()})
	}
	return out, nil
}

func (f *sftpFS) Read(p string, limit int64) ([]byte, error) {
	h, err := f.cl.Open(p)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	st, err := h.Stat()
	if err != nil {
		return nil, err
	}
	n := min(st.Size(), limit)
	b := make([]byte, n)
	k, err := h.ReadAt(b, 0) // demande tous les morceaux à la fois au lieu d'attendre chacun
	if err == io.EOF {
		err = nil
	}
	b = b[:k]
	if err == nil && int64(k) == n && n < limit { // le fichier a pu grandir (journal en cours d'écriture)
		var more bytes.Buffer
		h.Seek(n, io.SeekStart)
		io.Copy(&more, io.LimitReader(h, min(limit-n, 1<<20)))
		b = append(b, more.Bytes()...)
	}
	return b, err
}

// Write réécrit le fichier puis le relit pour être sûr que tout est bien arrivé.
func (f *sftpFS) Write(p string, data []byte) error {
	h, err := f.cl.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	_, err = h.Write(data)
	if e := h.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	back, err := f.Read(p, int64(len(data))+1)
	if err != nil {
		return err
	}
	if !bytes.Equal(back, data) {
		return errors.New("le fichier relu ne correspond pas à ce qui a été envoyé")
	}
	return nil
}

func (f *sftpFS) Remove(p string) error { return f.cl.Remove(p) }
func (f *sftpFS) Mkdir(p string) error  { return f.cl.Mkdir(p) }
func (f *sftpFS) Rmdir(p string) error  { return f.cl.RemoveDirectory(p) }
func (f *sftpFS) Open(p string) (File2, error) {
	h, err := f.cl.Open(p)
	if err != nil {
		return nil, err
	}
	return h, nil
}

// Close coupe d'abord la liaison : fermer SFTP en premier attendrait la réponse du serveur, parfois sans fin.
func (f *sftpFS) Close() {
	f.sh.Close()
	go f.cl.Close()
}

// findServers cherche les machines du réseau local dont le port SFTP de Pelican répond.
func findServers(port int) []string {
	var out []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 64)
	addrs, _ := net.InterfaceAddrs()
	done := map[string]bool{}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || n.IP.IsLoopback() || !n.IP.IsPrivate() {
			continue
		}
		ip := n.IP.To4()
		pre := fmt.Sprintf("%d.%d.%d.", ip[0], ip[1], ip[2])
		if done[pre] || len(done) >= 4 {
			continue
		}
		done[pre] = true
		for i := 1; i < 255; i++ {
			wg.Add(1)
			sem <- struct{}{}
			go func(h string) {
				defer func() { <-sem; wg.Done() }()
				c, err := net.DialTimeout("tcp", net.JoinHostPort(h, fmt.Sprint(port)), 600*time.Millisecond)
				if err != nil {
					return
				}
				c.SetReadDeadline(time.Now().Add(time.Second))
				b := make([]byte, 8)
				k, _ := c.Read(b)
				c.Close()
				if strings.HasPrefix(string(b[:k]), "SSH-") {
					mu.Lock()
					out = append(out, h)
					mu.Unlock()
				}
			}(pre + fmt.Sprint(i))
		}
	}
	wg.Wait()
	return out
}

func frConnErr(err error, host string, port int) string {
	s := err.Error()
	switch {
	case errors.Is(err, errHostKey) || strings.Contains(s, "hostkey"):
		return "L'identité de ce serveur a changé depuis la dernière connexion. Si tu viens de réinstaller Pelican, c'est normal : coche « accepter la nouvelle identité » et réessaie. Sinon, vérifie l'adresse."
	case strings.Contains(s, "unable to authenticate"):
		return "Le serveur répond, mais refuse l'identifiant ou le mot de passe. L'identifiant SFTP est « pseudo.code » (ton pseudo du panel, un point, puis les 8 caractères du serveur) et le mot de passe est celui du panel."
	case strings.Contains(s, "no such host"):
		return "L'adresse « " + host + " » n'existe pas. Vérifie l'orthographe, ou utilise le bouton « Chercher sur mon réseau »."
	}
	return fmt.Sprintf("Aucune réponse de %s sur le port %d. Si ton panel passe par Cloudflare (comme panel.tondomaine.fr), cette adresse ne marche pas pour les fichiers : il faut l'adresse locale du serveur, du type 192.168.x.x. Le bouton « Chercher sur mon réseau » peut la trouver.", host, port)
}
