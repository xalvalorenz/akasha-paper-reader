// Local, single-user paper library. The native app presents the bundled
// interface in WebKit, served on a randomly selected loopback port.
package main

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

//go:embed ui sample
var assets embed.FS

func userError(e error) string {
	var pathErr *os.PathError
	switch {
	case errors.Is(e, syscall.ENOSPC):
		return "磁盘空间不足。请腾出空间后重试。"
	case errors.Is(e, os.ErrPermission), errors.Is(e, syscall.EROFS):
		return "没有论文库的读写权限，请检查本机存储权限。"
	case errors.As(e, &pathErr):
		return "文件操作未完成，请检查论文库目录和磁盘空间。"
	default:
		return e.Error()
	}
}
func apiError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	var issue *planIssue
	if errors.As(err, &issue) {
		_ = json.NewEncoder(w).Encode(Map{"error": issue.message, "category": issue.category, "diagnostic": issue.diagnostic})
		return
	}
	_ = json.NewEncoder(w).Encode(Map{"error": userError(err)})
}

// A single exact value is important: Header.Get alone silently accepts a
// second conflicting Origin / session header. Never enable wildcard CORS.
func exactHeader(h http.Header, name, value string) bool {
	values := h.Values(name)
	return len(values) == 1 && values[0] == value
}
func apiHeaders(r *http.Request, origin, token string) bool {
	if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.URL.RawPath != "" ||
		r.URL.ForceQuery || !exactHeader(r.Header, "Origin", origin) || token == "" {
		return false
	}
	if sites := r.Header.Values("Sec-Fetch-Site"); len(sites) > 0 && (len(sites) != 1 || sites[0] != "same-origin") {
		return false
	}
	keys := r.Header.Values("X-Akasha")
	if len(keys) != 1 || subtle.ConstantTimeCompare([]byte(keys[0]), []byte(token)) != 1 {
		return false
	}
	values := r.Header.Values("Content-Type")
	if len(values) != 1 {
		return false
	}
	media, _, err := mime.ParseMediaType(values[0])
	return err == nil && media == "application/json" && len(r.Header.Values("Content-Encoding")) == 0
}

func (h *Hub) handler(host, token string) http.Handler {
	root, _ := fs.Sub(assets, "ui")
	static := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; frame-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' blob: data:; worker-src 'self' blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		origin := "http://" + host
		if r.Host != host || (len(r.Header.Values("Origin")) > 0 && !exactHeader(r.Header, "Origin", origin)) {
			http.Error(w, "本机访问受限", 403)
			return
		}
		if r.URL.Path != "/api" {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "本机访问受限", http.StatusForbidden)
				return
			}
			// Do not expose a listing of bundled directories or redirect
			// malformed paths. Only the root and regular UI assets are public.
			if len(r.URL.Path) == 0 || r.URL.Path[0] != '/' {
				http.NotFound(w, r)
				return
			}
			if r.URL.Path != "/" {
				name := r.URL.Path[1:]
				entry, err := fs.Stat(root, name)
				if err != nil || !entry.Mode().IsRegular() {
					http.NotFound(w, r)
					return
				}
			}
			static.ServeHTTP(w, r)
			return
		}
		if !apiHeaders(r, origin, token) {
			http.Error(w, "请从应用重新打开虚空终端", 403)
			return
		}
		var q Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 88<<20))
		if err := dec.Decode(&q); err != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
			http.Error(w, "请求过大或格式错误", 400)
			return
		}
		if q.Action == "source" {
			h.Lock()
			var source *os.File
			if paperID.MatchString(q.ID) && h.records[q.ID] != nil {
				source, _ = openRegular(h.path(q.ID, ".source"))
			}
			h.Unlock()
			if source == nil {
				apiError(w, 404, errors.New("未找到论文原件副本。请重新导入完全相同的文件，或从备份恢复。"))
				return
			}
			defer source.Close()
			st, err := source.Stat()
			if err != nil {
				apiError(w, 500, err)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(st.Size()))
			w.Header().Set("Content-Type", "application/octet-stream")
			io.Copy(w, source)
			return
		}
		if q.Action == "backup" {
			h.backup(w)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
		defer cancel()
		result, err := h.run(ctx, q)
		if err != nil {
			apiError(w, 400, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(result)
	})
}

// Build and close the entire archive before responding. A missing/unreadable
// file or an out-of-space error must not be presented as a successful export.
func (h *Hub) writeBackup(out io.Writer) error {
	h.Lock()
	defer h.Unlock()
	files := []string{"preferences.json"}
	for id := range h.records {
		files = append(files, id+".json", id+".source")
	}
	// Preserve orphaned originals and unreadable JSON when the index has
	// skipped a damaged record. Never include vault files or unrelated data.
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		ext := filepath.Ext(name)
		if ext != ".source" && ext != ".json" {
			continue
		}
		id := name[:len(name)-len(ext)]
		if paperID.MatchString(id) && h.records[id] == nil {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	z := zip.NewWriter(out)
	for _, name := range files {
		fp, err := openRegular(filepath.Join(h.dir, name))
		if err != nil {
			return errors.New("无法完整备份。请检查论文库中的 " + name + " 是否存在且可读。")
		}
		f, err := z.Create("Papers/" + name)
		if err == nil {
			if name == "preferences.json" {
				// A legacy JSON file can carry unknown fields. Export settings
				// through the current allowlist, never arbitrary old secrets.
				err = json.NewEncoder(f).Encode(h.cfg)
			} else {
				_, err = io.Copy(f, fp)
			}
		}
		fp.Close()
		if err != nil {
			return err
		}
	}
	return z.Close()
}
func (h *Hub) backup(w http.ResponseWriter) {
	tmp, err := os.CreateTemp(h.dir, ".backup-")
	if err != nil {
		apiError(w, 500, err)
		return
	}
	defer tmp.Close()
	// The supported platforms allow unlinking open files. The descriptor
	// survives until transmission finishes and no private backup is left over.
	if err = os.Remove(tmp.Name()); err != nil {
		apiError(w, 500, err)
		return
	}
	if err = h.writeBackup(tmp); err != nil {
		apiError(w, 500, err)
		return
	}
	st, err := tmp.Stat()
	if err != nil {
		apiError(w, 500, err)
		return
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		apiError(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Length", fmt.Sprint(st.Size()))
	io.Copy(w, tmp)
}

// Never follow a substituted library root or Papers symlink. Reject a
// directory shared for writing instead of changing user permissions.
func localDirectory(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	sys, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(sys.Uid) != os.Geteuid() || info.Mode().Perm()&0022 != 0 {
		return errors.New("本机目录必须是当前用户拥有的文件夹，不能是链接或允许其他用户写入")
	}
	return nil
}

// In the Mac bundle the foreground AppKit application owns the pipes and
// window. There is no browser launch, terminal or detached background process.
func main() {
	native := len(os.Args) > 1 && os.Args[1] == "--native"
	mime.AddExtensionType(".mjs", "text/javascript")
	mime.AddExtensionType(".wasm", "application/wasm")
	base, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	dir := os.Getenv("AKASHA_HOME")
	if dir == "" {
		dir = filepath.Join(base, "Akasha")
	}
	if e = localDirectory(dir); e != nil {
		log.Fatal(e)
	}
	lock, e := os.OpenFile(filepath.Join(dir, "instance"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		if native {
			fmt.Println("LOCKED")
			return
		}
		log.Print("论文库已被另一个运行中的应用打开。")
		return
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		log.Fatal(e)
	}
	paperDir := filepath.Join(dir, "Papers")
	if e = localDirectory(paperDir); e != nil {
		log.Fatal(e)
	}
	h, e := newHub(paperDir)
	if e != nil {
		log.Fatal(e)
	}
	token := make([]byte, 32)
	if _, e = rand.Read(token); e != nil {
		log.Fatal(e)
	}
	host := l.Addr().String()
	auth := hex.EncodeToString(token)
	url := "http://" + host + "/#" + auth
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	h.shutdown = cancel
	srv := &http.Server{Handler: h.handler(host, auth), MaxHeaderBytes: 32 << 10, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 3 * time.Minute, WriteTimeout: 24 * time.Minute, IdleTimeout: time.Minute}
	go func() {
		if e := srv.Serve(l); e != http.ErrServerClosed {
			log.Print(e)
			cancel()
		}
	}()
	fmt.Println(url)
	if native {
		go vaultPipe(cancel)
	}
	<-ctx.Done()
	stop, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	srv.Shutdown(stop)
}
