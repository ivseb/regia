//go:build devtools

package itest

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// La migrazione 0570 porta i team valutatori nell'albero: su un database fermo alla migrazione precedente,
// con due team (uno ha già un'unità omonima), i tipi, un gruppo e i tempi, controlla unità, responsabili,
// membri, tempi spostati sul tipo e la tabella tolta.
func TestReviewTeamsMigrationToUnits(t *testing.T) {
	needDB(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	admin, err := pgx.Connect(ctx, testPG.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := "mig570_" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.WithoutCancel(ctx), "drop database if exists "+name+" with (force)") //nolint:errcheck
	swap := func(u string) string { return strings.Replace(u, "dbname="+embeddedpg.Database, "dbname="+name, 1) }
	d, err := db.Open(ctx, swap(testPG.OwnerURL()), swap(testPG.AppURL()))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Tutte le migrazioni tranne la 0570.
	before := fstest.MapFS{}
	entries, _ := fs.ReadDir(migrations.FS, ".")
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "0570_") {
			continue
		}
		body, _ := migrations.FS.ReadFile(e.Name())
		before[e.Name()] = &fstest.MapFile{Data: body}
	}
	if _, err := db.Migrate(ctx, d.Owner, before, log); err != nil {
		t.Fatal(err)
	}

	slug := "m570-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Team valutatori", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	member := map[string]string{}
	for _, n := range []string{"sec1", "sec2", "dpo", "capo"} {
		id, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: n + "@" + slug + ".test", Name: n, Password: testPassword, Roles: []string{"viewer"}})
		if err != nil {
			t.Fatal(err)
		}
		member[n] = id
	}
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", ten.TenantID); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, append([]any{ten.TenantID}, args...)...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`insert into groups (tenant_id, id, name) values ($1, gen_random_uuid(), 'Sicurezza'), ($1, gen_random_uuid(), 'Privacy')`)
	exec(`insert into group_members (tenant_id, group_id, member_id) select $1, g.id, $2 from groups g where g.name = 'Sicurezza'`, member["sec1"])
	exec(`insert into group_members (tenant_id, group_id, member_id) select $1, g.id, $2 from groups g where g.name = 'Sicurezza'`, member["sec2"])
	exec(`insert into group_members (tenant_id, group_id, member_id) select $1, g.id, $2 from groups g where g.name = 'Privacy'`, member["dpo"])
	exec(`insert into review_teams (tenant_id, id, key, name, group_id, lead_id, sla_days, reminder_days, escalation_days)
		select $1, gen_random_uuid(), 'security', 'Sicurezza', g.id, $2, 7, 2, 3 from groups g where g.name = 'Sicurezza'`, member["sec1"])
	exec(`insert into review_teams (tenant_id, id, key, name, group_id, lead_id, sla_days, reminder_days)
		select $1, gen_random_uuid(), 'privacy', 'Privacy', g.id, $2, 4, 0 from groups g where g.name = 'Privacy'`, member["dpo"])
	// Il team della sicurezza ha già un'unità con lo stesso nome (con un altro responsabile): si riusa.
	exec(`insert into org_units (tenant_id, id, name, kind, manager_id) values ($1, gen_random_uuid(), 'sicurezza', 'team', $2)`, member["capo"])
	for _, ty := range [][2]string{{"security_review", "security"}, {"privacy_dpia", "privacy"}} {
		exec(`insert into review_types (tenant_id, id, key, name, team_id, scope, template_key, outcomes)
			select $1, gen_random_uuid(), $2, $2, t.id, 'request', 'q', '[]' from review_teams t where t.key = $3`, ty[0], ty[1])
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Migrate(ctx, d.Owner, migrations.FS, log); err != nil {
		t.Fatal(err)
	}

	tx, err = d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", ten.TenantID); err != nil {
		t.Fatal(err)
	}
	str := func(sql string) string {
		t.Helper()
		var s string
		if err := tx.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	if got := str(`select coalesce(to_regclass('review_teams')::text, 'nessuna')`); got != "nessuna" {
		t.Fatalf("la tabella dei team valutatori c'è ancora: %s", got)
	}
	// Tipo → unità, responsabile e tempi.
	got := str(`select string_agg(y.key || ':' || u.name || ':' || u.kind || ':' || coalesce(u.code, '-') || ':' || coalesce(m.display_name, '-') || ':' ||
		y.sla_days || '/' || y.reminder_days || '/' || coalesce(y.escalation_days::text, '-'), ' ' order by y.key)
		from review_types y join org_units u on u.id = y.unit_id left join members m on m.id = u.manager_id`)
	want := "privacy_dpia:Privacy:department:privacy:dpo:4/0/- security_review:sicurezza:team:security:capo:7/2/3"
	if got != want {
		t.Fatalf("tipi sulle unità:\n%s\natteso:\n%s", got, want)
	}
	// Membri: quelli dei gruppi.
	got = str(`select string_agg(u.code || '=' || m.display_name, ' ' order by u.code, m.display_name)
		from unit_members um join org_units u on u.id = um.unit_id join members m on m.id = um.member_id where u.code is not null`)
	if got != "privacy=dpo security=sec1 security=sec2" {
		t.Fatalf("membri delle unità: %s", got)
	}
}
