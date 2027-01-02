// Il comando schema rigenera o confronta i descrittori a partire da un database vuoto.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/platform/config"
	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/migrations"
)

const destination = "internal/platform/db/schema"

func main() {
	reference := flag.String("reference", "", "file JSON con vincoli, indici e RLS per il sito")
	check := flag.Bool("check", false, "confronta il catalogo senza scrivere")
	bin := flag.String("pg-bin", os.Getenv("REGIA_PG_BIN"), "cartella dei binari di PostgreSQL 16")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	err := run(ctx, *bin, *check, *reference)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, bin string, check bool, reference string) error {
	tables, err := migrate(ctx, bin, reference)
	if err != nil {
		return err
	}
	files, err := render(tables)
	if err != nil {
		return err
	}
	if err := syncFiles(destination, files, check); err != nil {
		return err
	}
	var columns int
	for _, t := range tables {
		columns += len(t.columns)
	}
	fmt.Printf("Catalogo dello schema: %d tabelle, %d colonne.\n", len(tables), columns)
	return nil
}

// La directory nuova impedisce di collegarsi a un'istanza già avviata.
func migrate(ctx context.Context, bin, reference string) (tables []table, err error) {
	dir, err := os.MkdirTemp("", "regia-schema-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	log := slog.New(slog.DiscardHandler)
	server, err := embeddedpg.New(dir, bin, log)
	if err != nil {
		return nil, err
	}
	if server.Major() != 16 {
		return nil, fmt.Errorf("serve PostgreSQL 16, trovato %d: imposta REGIA_PG_BIN", server.Major())
	}
	if err := server.Start(ctx); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, server.Stop(5*time.Second)) }()
	pool, err := db.NewOwnerPool(ctx, server.OwnerURL(), config.DatabaseDefaults())
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool, migrations.FS, log); err != nil {
		return nil, err
	}
	if reference != "" {
		if err := writeReference(ctx, pool, reference); err != nil {
			return nil, err
		}
	}
	return readTables(ctx, pool)
}

// Il registro appartiene al migratore. Le partizioni create dalle migrazioni
// sono tabelle a tutti gli effetti. L'ordine non dipende dalla lingua del server.
func readTables(ctx context.Context, pool *pgxpool.Pool) ([]table, error) {
	rows, err := pool.Query(ctx, `
		select c.relname, a.attname, coalesce(format_type(a.atttypid, a.atttypmod), ''), coalesce(not a.attnotnull, false)
		from pg_catalog.pg_class c
		left join pg_catalog.pg_attribute a on a.attrelid=c.oid and a.attnum>0 and not a.attisdropped
		where c.relnamespace='public'::regnamespace and c.relkind in ('r', 'p')
		  and c.relname<>'schema_migrations'
		order by c.relname collate "C", a.attnum`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []table
	for rows.Next() {
		var name string
		var field *string
		var col column
		if err := rows.Scan(&name, &field, &col.sqlType, &col.nullable); err != nil {
			return nil, err
		}
		if len(tables) == 0 || tables[len(tables)-1].name != name {
			tables = append(tables, table{name: name})
		}
		if field != nil {
			col.name = *field
			t := &tables[len(tables)-1]
			t.columns = append(t.columns, col)
		}
	}
	return tables, rows.Err()
}
