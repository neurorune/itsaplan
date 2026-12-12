// Package runner wires configuration, logging, storage and the background
// services so each cmd/* binary stays small.
package runner

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/neurorune/itsaplan/internal/app"
	"github.com/neurorune/itsaplan/internal/bot"
	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/migrations"
	"github.com/neurorune/itsaplan/internal/store"
	"github.com/neurorune/itsaplan/internal/worker"
)

// Main is the shared entrypoint. It loads the config for mode, starts the
// requested components and blocks until SIGINT/SIGTERM.
func Main(mode string) {
	log := NewLogger()
	cfg, err := config.Load(mode)
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}
	if err := cfg.Validate(); err != nil {
		log.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Info("starting", "app", cfg.AppName, "version", cfg.Version, "mode", mode)

	if mode == "web" {
		runStaticProxy(ctx, cfg, log)
		return
	}

	st, err := store.New(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConn)
	if err != nil {
		log.Error("open database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := waitForDatabase(ctx, st, log); err != nil {
		log.Error("database not ready", "err", err)
		os.Exit(1)
	}
	if err := migrations.Apply(ctx, st.Pool); err != nil {
		log.Error("apply migrations", "err", err)
		os.Exit(1)
	}
	log.Info("database ready")

	if mode == "migrate" {
		log.Info("migrations applied")
		return
	}

	var wg sync.WaitGroup

	// Background services run in every mode that owns them.
	if mode == "all" || mode == "worker" {
		w := worker.New(cfg, st, log)
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Run(ctx)
		}()
	}
	if (mode == "all" || mode == "bot") && strings.TrimSpace(cfg.TelegramToken) != "" {
		b := bot.New(cfg, st, log)
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.Run(ctx)
		}()
	}
	if mode == "bot" && strings.TrimSpace(cfg.TelegramToken) == "" {
		log.Warn("telegram bot disabled: TELEGRAM_BOT_TOKEN is not set; idling")
	}

	if mode == "worker" || mode == "bot" {
		wg.Wait()
		if mode == "bot" {
			<-ctx.Done()
		}
		log.Info("stopped")
		return
	}

	// api and all serve HTTP (API + embedded web UI).
	a, err := app.New(ctx, cfg, log, true)
	if err != nil {
		log.Error("build app", "err", err)
		os.Exit(1)
	}
	defer a.Close()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("http listening", "addr", cfg.Addr, "url", cfg.AppURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("shutting down")
	case err := <-errCh:
		log.Error("http server", "err", err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	stop()
	wg.Wait()
	log.Info("stopped")
}

func waitForDatabase(ctx context.Context, st *store.Store, log *slog.Logger) error {
	var lastErr error
	for i := 0; i < 30; i++ {
		if err := st.Pool.Ping(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return lastErr
}

// runStaticProxy serves the web-only container by forwarding every request to
// the API, which already embeds the UI.
func runStaticProxy(ctx context.Context, cfg *config.Config, log *slog.Logger) {
	target, err := url.Parse(cfg.APIURL)
	if err != nil {
		log.Error("invalid API_URL", "err", err)
		os.Exit(1)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Warn("proxy error", "path", r.URL.Path, "err", err)
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}
	proxy.ModifyResponse = func(res *http.Response) error {
		// The proxy terminates no TLS; keep cookies working behind it.
		if res.Header.Get("Location") != "" {
			res.Header.Set("Location", strings.Replace(res.Header.Get("Location"), target.String(), "", 1))
		}
		return nil
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           proxy,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Info("web listening", "addr", cfg.Addr, "upstream", cfg.APIURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("web server", "err", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

// NewLogger returns a JSON logger at the level in LOG_LEVEL.
func NewLogger() *slog.Logger {
	level := slog.LevelInfo
	switch strings.ToLower(strings.TrimSpace(os.Getenv("LOG_LEVEL"))) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
