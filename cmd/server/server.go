package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"pqtls/internal/cache"
	"pqtls/internal/netguard"
	"pqtls/internal/probe"
)

// Checker is the part of probe.Prober the server uses; tests fake it.
type Checker interface {
	Check(ctx context.Context, host string) *probe.Result
}

type Config struct {
	ReportPath     string
	ClientIPHeader string // e.g. "Fly-Client-IP"; empty means use the TCP peer address
	CacheTTL       time.Duration
	RatePerMinute  int
	RateBurst      int
	MaxConcurrent  int
	QueueWait      time.Duration
}

func DefaultConfig() Config {
	return Config{
		ReportPath:    "data/report.json",
		CacheTTL:      time.Hour,
		RatePerMinute: 10,
		RateBurst:     5,
		MaxConcurrent: 20,
		QueueWait:     3 * time.Second,
	}
}

type Server struct {
	cfg     Config
	checker Checker
	cache   *cache.Cache[*probe.Result]
	limiter *ipLimiter
	sem     chan struct{}
	static  fs.FS
	log     *slog.Logger
}

func NewServer(cfg Config, checker Checker, static fs.FS, log *slog.Logger) *Server {
	return &Server{
		cfg:     cfg,
		checker: checker,
		cache:   cache.New[*probe.Result](cfg.CacheTTL),
		limiter: newIPLimiter(rate.Every(time.Minute/time.Duration(cfg.RatePerMinute)), cfg.RateBurst),
		sem:     make(chan struct{}, cfg.MaxConcurrent),
		static:  static,
		log:     log,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/check", s.handleCheck)
	mux.HandleFunc("GET /api/report", s.handleReport)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "No such API endpoint.")
	})
	mux.HandleFunc("GET /", s.handleApp)
	return securityHeaders(mux)
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	var e apiError
	e.Error.Code, e.Error.Message = code, msg
	writeJSON(w, status, e)
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	host, err := netguard.ValidateHost(r.URL.Query().Get("host"))
	if err != nil {
		var he *netguard.HostError
		msg := "Enter a domain name, not a URL or IP address."
		if errors.As(err, &he) {
			msg = he.Msg
		}
		writeError(w, http.StatusBadRequest, "invalid_host", msg)
		return
	}

	// Cached results cost nothing, so they don't count against the rate limit.
	if res, _, ok := s.cache.Get(host); ok {
		s.respond(w, res, true)
		return
	}

	if !s.limiter.allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many checks from your network. Try again in a minute.")
		return
	}

	select {
	case s.sem <- struct{}{}:
	case <-time.After(s.cfg.QueueWait):
		w.Header().Set("Retry-After", "10")
		writeError(w, http.StatusServiceUnavailable, "busy", "The checker is busy. Try again in a few seconds.")
		return
	case <-r.Context().Done():
		return
	}
	res, _, hit := s.cache.Do(host, func() (*probe.Result, bool) {
		// Not tied to the request context: other callers may be waiting on
		// this result, and the prober has its own 8 s timeout.
		res := s.checker.Check(context.Background(), host)
		blocked := res.Failure != nil && res.Failure.Reason == probe.ReasonBlocked
		if !blocked {
			s.log.Info("check", "host", host, "verdict", res.Verdict)
		}
		return res, !blocked
	})
	<-s.sem
	s.respond(w, res, hit)
}

func (s *Server) respond(w http.ResponseWriter, res *probe.Result, cached bool) {
	if res.Failure != nil && res.Failure.Reason == probe.ReasonBlocked {
		writeError(w, http.StatusForbidden, "blocked_address", "That domain resolves to an address this checker does not connect to.")
		return
	}
	out := *res
	out.Cached = cached
	writeJSON(w, http.StatusOK, &out)
}

func (s *Server) handleReport(w http.ResponseWriter, _ *http.Request) {
	b, err := os.ReadFile(s.cfg.ReportPath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Error("reading report", "err", err)
		}
		writeError(w, http.StatusServiceUnavailable, "no_report", "No report has been published yet.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Write(b)
}

// handleApp serves the built frontend. Unknown paths get index.html so the
// React router can handle /check/:host, /report and /about.
func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	if s.static == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("Frontend not built. Run `npm run build` in web/, then rebuild the server.\n"))
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" {
		if st, err := fs.Stat(s.static, name); err == nil && !st.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.static, name)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.static, "index.html")
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}

// clientIP uses only the hosting platform's own header when configured. A
// user-supplied X-Forwarded-For is never trusted.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.ClientIPHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(s.cfg.ClientIPHeader)); v != "" {
			if a, err := netip.ParseAddr(v); err == nil {
				return a.Unmap().String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ipLimiter keeps one token bucket per client IP, in memory only. Idle
// entries are dropped so client IPs aren't retained.
type ipLimiter struct {
	limit rate.Limit
	burst int

	mu      sync.Mutex
	clients map[string]*clientLimiter
	swept   time.Time
}

type clientLimiter struct {
	lim  *rate.Limiter
	seen time.Time
}

func newIPLimiter(limit rate.Limit, burst int) *ipLimiter {
	return &ipLimiter{limit: limit, burst: burst, clients: make(map[string]*clientLimiter)}
}

func (l *ipLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) > time.Minute {
		for k, c := range l.clients {
			if now.Sub(c.seen) > 5*time.Minute {
				delete(l.clients, k)
			}
		}
		l.swept = now
	}
	c, ok := l.clients[ip]
	if !ok {
		c = &clientLimiter{lim: rate.NewLimiter(l.limit, l.burst)}
		l.clients[ip] = c
	}
	c.seen = now
	return c.lim.AllowN(now, 1)
}
