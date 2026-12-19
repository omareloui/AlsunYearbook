// Command alsun runs the Alsun Yearbook (alsun.omareloui.com).
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/omareloui/AlsunYearbook/internal/auth"
	"github.com/omareloui/AlsunYearbook/internal/config"
	"github.com/omareloui/AlsunYearbook/internal/images"
	"github.com/omareloui/AlsunYearbook/internal/server"
	"github.com/omareloui/AlsunYearbook/internal/store"
	"github.com/omareloui/AlsunYearbook/web"
	"github.com/omareloui/AlsunYearbook/web/templates"
)

// commit is set at build time (-ldflags "-X main.commit=<sha>") and served by /health.
var commit = "dev"

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	level := slog.LevelInfo
	if !cfg.IsProd() {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	img, err := images.New(cfg.ImagesDir)
	if err != nil {
		return err
	}

	templates.AssetVersion = assetVersion()

	srv := server.New(cfg, st, auth.New(cfg, st), img, log)
	srv.Commit = commit
	handler, err := srv.Handler()
	if err != nil {
		return err
	}
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute, // image uploads
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "commit", commit, "db", cfg.DBPath)
		errc <- httpSrv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return httpSrv.Shutdown(shutdownCtx)
}

// assetVersion hashes the embedded static files so URLs change whenever assets do.
func assetVersion() string {
	h := sha256.New()
	fs.WalkDir(web.Static, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(web.Static, path)
		if err != nil {
			return err
		}
		h.Write([]byte(path))
		h.Write(b)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:10]
}
