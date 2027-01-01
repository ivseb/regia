//go:build devtools

package itest

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/migrations"
)

var (
	testDB  *db.DB
	skipMsg string
	// Cartella dati e Postgres incluso dei test (backup e ripristino, platform_production_readiness_test.go).
	testDataDir string
	testPG      *embeddedpg.Server
)

func TestMain(m *testing.M) {
	// L'elenco delle prove serve al partizionamento prima di installare Postgres.
	flag.Parse()
	if flag.Lookup("test.list").Value.String() != "" {
		os.Exit(m.Run())
	}

	// I test calcolano «oggi», «domani» e le scadenze con l'ora della macchina, mentre Regia usa il
	// fuso dell'organizzazione (predefinito Europe/Rome). Con la macchina in UTC (la CI), tra la
	// mezzanotte di Roma e quella UTC i due giorni non coincidono e i test sulle date falliscono:
	// l'ora locale dei test è quindi quella delle organizzazioni di prova.
	if rome, err := time.LoadLocation("Europe/Rome"); err == nil {
		time.Local = rome
	}
	if os.Getenv("REGIA_TEST_REPLICA") != "" {
		if err := runReplica(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	dir, err := os.MkdirTemp("", "regia-itest-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	testDataDir = dir

	// Il Postgres dei test non ha dati da proteggere: niente fsync, prove più veloci.
	os.Setenv(embeddedpg.EnvNoFsync, "1") //nolint:errcheck
	pg, err := embeddedpg.New(dir, os.Getenv("REGIA_PG_BIN"), log)
	// In CI REGIA_ITEST_REQUIRE_PG=18 trasforma il salto in un errore: i test di
	// integrazione devono girare davvero, con quella versione di Postgres.
	if req := os.Getenv("REGIA_ITEST_REQUIRE_PG"); req != "" {
		if err != nil {
			fmt.Fprintln(os.Stderr, "REGIA_ITEST_REQUIRE_PG: Postgres non disponibile:", err)
			return 1
		}
		if want, _ := strconv.Atoi(req); pg.Major() < want {
			fmt.Fprintf(os.Stderr, "REGIA_ITEST_REQUIRE_PG: trovato Postgres %d, richiesto %s\n", pg.Major(), req)
			return 1
		}
	}
	if err != nil {
		skipMsg = "Postgres non disponibile: " + err.Error()
		return m.Run()
	}
	if err := pg.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer pg.Stop(10 * time.Second) //nolint:errcheck
	testPG = pg

	owner, err := db.Open(ctx, pg.OwnerURL(), pg.OwnerURL())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if _, err := db.Migrate(ctx, owner.Owner, migrations.FS, log); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	owner.Close()
	testDB, err = db.Open(ctx, pg.OwnerURL(), pg.AppURL())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer testDB.Close()
	return m.Run()
}

func needDB(t *testing.T) *db.DB {
	t.Helper()
	if testDB == nil {
		t.Skip(skipMsg)
	}
	return testDB
}
