// Package app wires the database, API and web UI together for the binaries.
package app

import (
	"log/slog"
	"net/http"
	"os"
	"strings"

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

// New builds the API, optionally with the web shell, on top of an already
// opened store. The caller owns the database handle.
func New(cfg *config.Config, log *slog.Logger, withWeb bool, st *store.Store) (*App, error) {
	cipher, err := security.NewCipher(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	blob, err := newBlobStore(cfg, log)
	if err != nil {
		return nil, err
	}
	a := &App{Cfg: cfg, Store: st}
	a.API = api.New(st, cfg, auth.New(st, cfg), cipher, blob, mailer.New(cfg, log), log)
	if withWeb {
		w, err := web.New(cfg)
		if err != nil {
			return nil, err
		}
		a.Web = w.Handler()
		a.API.Web = a.Web
	}
	return a, nil
}

// newBlobStore prefers S3-compatible object storage whenever it is configured
// and initializes cleanly, falling back to the local uploads directory.
func newBlobStore(cfg *config.Config, log *slog.Logger) (storage.BlobStore, error) {
	if strings.TrimSpace(cfg.S3Endpoint) != "" || strings.TrimSpace(os.Getenv("S3_ENDPOINT")) != "" {
		var s3 *storage.S3
		var err error
		if strings.TrimSpace(cfg.S3Endpoint) != "" {
			s3, err = storage.NewS3(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3Region,
				cfg.S3AccessKeyID, cfg.S3SecretAccessKey, cfg.S3SessionToken, cfg.S3ForcePathStyle)
		} else {
			s3, err = storage.NewS3FromEnv()
		}
		if err == nil {
			if log != nil {
				log.Info("storage backend configured", "backend", "s3", "bucket", s3.Bucket)
			}
			return s3, nil
		}
		if log != nil {
			log.Warn("S3 storage unavailable, falling back to local disk", "err", err)
		}
	}
	local, err := storage.NewLocal(cfg.StorageDir)
	if err != nil {
		return nil, err
	}
	if log != nil {
		log.Info("storage backend configured", "backend", "local")
	}
	return local, nil
}

// Handler returns the HTTP handler for the app.
func (a *App) Handler() http.Handler { return a.API.Handler() }
