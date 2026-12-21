//go:build devtools

package itest

import (
	"strings"
	"testing"

	"regia/internal/platform/db"
	"regia/internal/platform/doctor"
)

func TestApplicationAccess(t *testing.T) {
	d := needDB(t)
	ctx := t.Context()
	if err := db.CheckApplicationAccess(ctx, d.App); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckApplicationAccess(ctx, d.Owner); err == nil || !strings.Contains(err.Error(), "BYPASSRLS") {
		t.Fatalf("owner: %v", err)
	} else {
		t.Log(err)
	}
	r := &doctor.Report{}
	doctor.ApplicationAccess(ctx, r, d.App)
	if r.Failed() {
		t.Fatal(r.Checks)
	}
	doctor.ApplicationAccess(ctx, r, d.Owner)
	if !r.Failed() {
		t.Fatal("owner accepted")
	}
	for _, tc := range []struct{ name, setup, want string }{
		{"bypass", "alter role mytrack_app bypassrls", "BYPASSRLS"},
		{"noAccess", "create table public.access_probe (tenant_id uuid)", ""},
		{"noRLS", "create table public.access_probe (tenant_id uuid); grant select(tenant_id) on public.access_probe to mytrack_app", "RLS"},
		{"rls", "create table public.access_probe (tenant_id uuid); alter table public.access_probe enable row level security; grant select on public.access_probe to mytrack_app", ""},
		{"partition", "create table public.access_probe (tenant_id uuid) partition by hash(tenant_id); create table public.access_child partition of public.access_probe for values with (modulus 1, remainder 0); grant select(tenant_id) on public.access_child to mytrack_app", "partizione"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := d.Owner.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx) //nolint:errcheck
			if _, err := tx.Exec(ctx, tc.setup); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, "set local role mytrack_app"); err != nil {
				t.Fatal(err)
			}
			err = db.CheckApplicationAccess(ctx, tx)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
