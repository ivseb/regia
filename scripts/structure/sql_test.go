package main

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestSQLCalls(t *testing.T) {
	tests := []struct {
		name, source string
		want         int
	}{
		{"dynamic", `
			const base = "select id from members"
			func find(ctx Context, tx pgx.Tx, sql string) {
				tx.Exec(ctx, sql)
				rows, err := tx.Query(ctx, base + where(), args...)
				tx.QueryRow(ctx, makeQuery(filters)).Scan(&id)
				db.Owner.Query(ctx, base)
			}`, 4},
		{"syntax", `
			func run() {
				// tx.Exec(ctx, query)
				msg := "tx.QueryRow(ctx, query)"
				tx.Exec(ctx, "begin; commit"); tx.Query(ctx, "select 1")
				(tx.QueryRow)(ctx,
					"select 1",
				).Scan(&n)
				fn := tx.Exec
			}`, 3},
		{"batch", `
			func write(b *pgx.Batch) {
				b.Queue(q).Exec(onDone)
				batch := &pgx.Batch{}
				batch.Queue(query(), value).QueryRow(read)
				var more pgx.Batch
				more.Queue(prefix + suffix, args...)
				new(pgx.Batch).Queue("select 1")
				results := tx.SendBatch(ctx, batch)
				results.Exec()
				results.QueryRow().Scan(&value)
				pgx.CollectRows(rows, scan)
				jobs.Queue(payload)
			}
			func other(b Background) {
				b.Queue(payload)
			}`, 4},
		{"nonSQL", `
			func run() {
				r.URL.Query().Get("q")
				tools.Prepare(ctx, env, name, input)
				s.tm.Prepare(ctx, tx, actor, input)
				calendar.Prepare()
				tx.CopyFrom(ctx, table, columns, rows)
				cmd.Exec(arg)
			}`, 0},
		{"pgconn", `
			func run(c *pgconn.PgConn) {
				conn.Prepare(ctx, name, text)
				c.Prepare(ctx, name, text, oids)
				conn.PgConn().Prepare(ctx, name, sql, nil)
				c.ExecPrepared(ctx, name, args, formats, out)
				c.ExecParams(ctx, text, args, oids, formats, out)
				c.CopyFrom(ctx, src, text)
				c.CopyTo(ctx, dst, text)
				pipeline.SendQueryParams(text, args, oids, formats, out)
				pipeline.SendPrepare(name, text, oids)
				pipeline.SendQueryPrepared(name, args, formats, out)
			}`, 8},
		{"context", `
			func run() {
				db.QueryContext(ctx, query)
				db.ExecContext(ctx, query)
				db.QueryRowContext(ctx, query)
				db.PrepareContext(ctx, query)
			}`, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package fixture\n"+tc.source, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			if got := sqlCalls(f); got != tc.want {
				t.Fatalf("chiamate SQL %d, attese %d", got, tc.want)
			}
		})
	}
}
