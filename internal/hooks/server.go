package hooks

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// maxBody bounds a request body. The relay sends a few hundred bytes.
const maxBody = 64 << 10

// Handler receives the state changes reported by sessions.
type Handler func(ctx context.Context, topicID string, in domain.ClaudeInput)

// Server receives hook events on the loopback interface.
type Server struct {
	handle Handler
	log    *slog.Logger
	token  string
	addr   string // 127.0.0.1:port
	port   int
	http   *http.Server
}

// Listen starts a server on a free port of 127.0.0.1, with a new token.
func Listen(h Handler, log *slog.Logger) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, fmt.Errorf("generate hook token: %w", err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for hooks: %w", err)
	}
	s := &Server{
		handle: h, log: log, token: hex.EncodeToString(b[:]),
		addr: ln.Addr().String(), port: ln.Addr().(*net.TCPAddr).Port,
	}
	s.http = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       5 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	go func() {
		if err := s.http.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Error("hook server stopped", "err", err)
		}
	}()
	return s, nil
}

// Close stops the server.
func (s *Server) Close() error { return s.http.Close() }

// Env is what the relay needs to reach this server. It holds the token:
// never log it.
func (s *Server) Env() []string {
	return []string{claude.EnvPort + "=" + strconv.Itoa(s.port), claude.EnvToken + "=" + s.token}
}

// ServeHTTP accepts POST /hook from holders of the token, nothing else.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A web page can reach 127.0.0.1 through a domain it controls (DNS
	// rebinding): the Host header gives it away.
	if r.Host != s.addr {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(s.token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.URL.Path != "/hook" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var p Payload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&p); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !domain.IsID(p.TopicID) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if in, ok := p.input(); ok {
		// The relay may give up waiting: the event still counts.
		s.handle(context.WithoutCancel(r.Context()), p.TopicID, in)
	}
	w.WriteHeader(http.StatusNoContent)
}
