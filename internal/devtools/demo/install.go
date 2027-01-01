//go:build devtools

// Package demo prepara un volume locale a partire dai dati fittizi dell'immagine.
package demo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/backup"
	"regia/internal/platform/config"
	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/migrations"
)

const ready = ".demo-pronta"

// Install non apre mai un database esterno con le credenziali pubbliche della demo.
func Install(ctx context.Context, cfg config.Config, archive string, log *slog.Logger) error {
	if !cfg.Embedded() {
		return errors.New("la demo richiede un volume locale con PostgreSQL incluso")
	}
	return initialize(cfg.DataDir, func(dir string) error {
		versions, err := db.Versions(migrations.FS)
		if err != nil {
			return err
		}
		pg, err := embeddedpg.New(dir, cfg.PGBinDir, log)
		if err != nil {
			return err
		}
		if err := pg.Start(ctx); err != nil {
			return err
		}
		opts := backup.RestoreOptions{
			In: archive, DataDir: dir, OwnerURL: pg.OwnerURL(), BinDir: pg.BinDir(),
			Embedded: true, Known: versions, Log: log,
		}
		err = restore(ctx, opts, cfg.DevPassword)
		return errors.Join(err, pg.Stop(30*time.Second))
	})
}

func restore(ctx context.Context, opts backup.RestoreOptions, password string) error {
	if _, err := backup.Restore(ctx, opts); err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, opts.OwnerURL)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	return personalize(ctx, conn, opts.DataDir, password)
}

// I volumi precedenti usano lo stesso indicatore. Un volume senza indicatore
// ma con dati propri non va né sovrascritto né aperto in modalità sviluppo.
func initialize(data string, prepare func(string) error) error {
	if err := os.MkdirAll(data, 0700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(data, ready)); err == nil {
		_, err = os.Stat(filepath.Join(data, "pg", "PG_VERSION"))
		return err
	} else if !os.IsNotExist(err) {
		return err
	}
	dirs := []string{"keys", "files", "pg"}
	for _, name := range dirs {
		if _, err := os.Lstat(filepath.Join(data, name)); !os.IsNotExist(err) {
			return fmt.Errorf("la demo richiede un volume nuovo: verificare %s", name)
		}
	}
	// Il ripristino e la personalizzazione devono finire prima che il server
	// possa leggere i dati. Un errore consente di riprovare al riavvio.
	dir, err := os.MkdirTemp(data, ".demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := prepare(dir); err != nil {
		return err
	}
	for _, name := range dirs {
		err := os.Rename(filepath.Join(dir, name), filepath.Join(data, name))
		if name == "files" && os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(data, ready), nil, 0600)
}
