// Command web runs the HTTP server.
//
// For now it serves the frontend prototype at / and production assets at
// /static/. Module routes (auth, exam, report and so on) are mounted here as
// they get built.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"mcqexam/internal/platform/config"
	"mcqexam/internal/platform/httpx"
	"mcqexam/web"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if cfg.IsDev() {
		log = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(web.Static())))
	mux.Handle("GET /", noCacheInDev(cfg, http.FileServerFS(web.Prototype())))

	// TODO(phase1): mount module routes here, e.g.
	//   auth.Mount(mux, deps); exam.Mount(mux, deps); analytics.Mount(mux, deps)

	var h http.Handler = mux
	h = httpx.SecurityHeaders(h)
	h = httpx.Recover(log, h)
	h = httpx.Logger(log, h)

	srv := &http.Server{Addr: cfg.Addr, Handler: h}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("web listening", "addr", "http://localhost"+cfg.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("web stopped")
}

func noCacheInDev(cfg config.Config, next http.Handler) http.Handler {
	if !cfg.IsDev() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
