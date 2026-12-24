package main
// Imite le SFTP de Wings : identifiant pseudo.code8, racine enfermée dans le dossier du serveur.
import ("crypto/ed25519";"crypto/rand";"errors";"io";"net";"os";"path/filepath";"regexp";"github.com/pkg/sftp";"golang.org/x/crypto/ssh")
type H struct{root string}
func (h H) p(x string)string{return filepath.Join(h.root,filepath.Clean("/"+x))}
func (h H) Fileread(r *sftp.Request)(io.ReaderAt,error){return os.Open(h.p(r.Filepath))}
func (h H) Filewrite(r *sftp.Request)(io.WriterAt,error){f:=os.O_RDWR|os.O_CREATE;if r.Pflags().Trunc{f|=os.O_TRUNC};return os.OpenFile(h.p(r.Filepath),f,0644)}
func (h H) Filecmd(r *sftp.Request)error{switch r.Method{case "Remove":return os.Remove(h.p(r.Filepath));case "Mkdir":return os.Mkdir(h.p(r.Filepath),0755);case "Rmdir":return os.Remove(h.p(r.Filepath))};return errors.New("non")}
type L []os.FileInfo
func (l L) ListAt(o []os.FileInfo,off int64)(int,error){if off>=int64(len(l)){return 0,io.EOF};n:=copy(o,l[off:]);if n<len(o){return n,io.EOF};return n,nil}
func (h H) Filelist(r *sftp.Request)(sftp.ListerAt,error){if r.Method=="List"{e,err:=os.ReadDir(h.p(r.Filepath));if err!=nil{return nil,err};var l L;for _,x:=range e{i,_:=x.Info();l=append(l,i)};return l,nil};i,err:=os.Stat(h.p(r.Filepath));if err!=nil{return nil,err};return L{i},nil}
func main(){
 _,k,_:=ed25519.GenerateKey(rand.Reader);s,_:=ssh.NewSignerFromKey(k)
 c:=&ssh.ServerConfig{PasswordCallback:func(m ssh.ConnMetadata,p []byte)(*ssh.Permissions,error){if regexp.MustCompile(`^(?i)(.+)\.([a-z0-9]{8})$`).MatchString(m.User())&&string(p)=="test"{return nil,nil};return nil,errors.New("non")}}
 c.AddHostKey(s);l,_:=net.Listen("tcp","127.0.0.1:2022")
 for{n,err:=l.Accept();if err!=nil{return};go func(){_,ch,rq,err:=ssh.NewServerConn(n,c);if err!=nil{return};go ssh.DiscardRequests(rq)
  for x:=range ch{a,r,_:=x.Accept();go func(){for q:=range r{q.Reply(q.Type=="subsystem",nil)}}();h:=H{os.Args[1]};go sftp.NewRequestServer(a,sftp.Handlers{FileGet:h,FilePut:h,FileCmd:h,FileList:h}).Serve()}}()}
}
