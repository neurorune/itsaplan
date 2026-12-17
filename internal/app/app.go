// Package app wires the database, API and web UI together for the binaries.
package app

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/neurorune/itsaplan/internal/api"
	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/mailer"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/storage"
	"github.com/neurorune/itsaplan/internal/store"
	"github.com/neurorune/itsaplan/internal/web"
)

// App is a fully wired service.
type App struct {
	Cfg   *config.Config
	Store *store.Store
	API   *api.Server
	Web   http.Handler
}

// New opens the database and builds the API, optionally with the web shell.
func New(ctx context.Context, cfg *config.Config, log *slog.Logger, withWeb bool) (*App, error) {
	st, err := store.New(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConn)
	if err != nil {
		return nil, err
	}
	cipher, err := security.NewCipher(cfg.EncryptionKey)
	if err != nil {
		st.Close()
		return nil, err
	}
	var blob storage.BlobStore
	if cfg.S3Endpoint != "" && cfg.S3Bucket != "" {
		s3, serr := storage.NewS3(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3Region, cfg.S3AccessKeyID,
			cfg.S3SecretAccessKey, cfg.S3SessionToken, cfg.S3ForcePathStyle)
		if serr != nil {
			st.Close()
			return nil, serr
		}
		blob = s3
		log.Info("storage backend", "backend", "s3", "bucket", cfg.S3Bucket)
	} else {
		local, lerr := storage.NewLocal(cfg.StorageDir)
		if lerr != nil {
			st.Close()
			return nil, lerr
		}
		blob = local
	}
	a := &App{Cfg: cfg, Store: st}
	a.API = api.New(st, cfg, auth.New(st, cfg), cipher, blob, mailer.New(cfg, log), log)
	if withWeb {
		w, err := web.New(cfg)
		if err != nil {
			st.Close()
			return nil, err
		}
		a.Web = w.Handler()
		a.API.Web = a.Web
	}
	return a, nil
}

// Handler returns the HTTP handler for the app.
func (a *App) Handler() http.Handler { return a.API.Handler() }

// Close releases resources.
func (a *App) Close() { a.Store.Close() }
