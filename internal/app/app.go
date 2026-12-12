// Package app wires the database, API and web UI together for the binaries.
package app

import (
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

// New builds the API, optionally with the web shell, on top of an already
// opened store. The caller owns the database handle.
func New(cfg *config.Config, log *slog.Logger, withWeb bool, st *store.Store) (*App, error) {
	cipher, err := security.NewCipher(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	blob, err := storage.NewLocal(cfg.StorageDir)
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

// Handler returns the HTTP handler for the app.
func (a *App) Handler() http.Handler { return a.API.Handler() }
