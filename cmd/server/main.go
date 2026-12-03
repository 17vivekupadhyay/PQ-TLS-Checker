// Command server serves the JSON API and the embedded frontend.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pqtls/internal/probe"
	"pqtls/web"
)

func main() {
	cfg := DefaultConfig()
	addr := flag.String("addr", envOr("ADDR", ":"+envOr("PORT", "8080")), "listen address")
	flag.StringVar(&cfg.ReportPath, "report", envOr("REPORT_PATH", cfg.ReportPath), "path to report.json")
	flag.StringVar(&cfg.ClientIPHeader, "client-ip-header", os.Getenv("CLIENT_IP_HEADER"),
		"trusted header holding the client IP, set by your host (e.g. Fly-Client-IP); empty uses the TCP peer")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	static := web.App()
	if static == nil {
		log.Warn("frontend not embedded; build web/ first")
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           NewServer(cfg, probe.New(), static, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	log.Info("listening", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
