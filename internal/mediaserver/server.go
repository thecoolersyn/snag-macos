package mediaserver

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type Resolver func(kind, id string) (string, bool)

// webview2 can't seek big files without range requests
type Server struct {
	Base  string
	token string
	srv   *http.Server
}

func Start(resolve Resolver) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 16)
	rand.Read(b)
	s := &Server{token: hex.EncodeToString(b)}
	s.Base = fmt.Sprintf("http://%s", ln.Addr().String())

	mux := http.NewServeMux()
	mux.HandleFunc("/m/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !originAllowed(r, s.Base) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		kind, id := r.PathValue("kind"), r.PathValue("id")
		path, ok := resolve(kind, strings.TrimSuffix(id, ".jpg"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		if kind == "thumb" || kind == "sprite" {
			w.Header().Set("Cache-Control", "max-age=3600")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, path)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	s.srv = srv
	go srv.Serve(ln)
	return s, nil
}

// Shutdown closes the listener and lets in-flight media requests finish.
func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil || s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

// originAllowed blocks cross-origin reads and DNS-rebinding style requests.
// The Wails webview sends no Origin header for local media requests.
func originAllowed(r *http.Request, base string) bool {
	host := strings.TrimPrefix(base, "http://")
	if r.Host != host {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" && o != base {
		return false
	}
	return true
}

func (s *Server) Token() string { return s.token }
