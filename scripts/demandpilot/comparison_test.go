package pilot_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/pilot/contract"
	jet "regia/pilot/jet"
	sqlc "regia/pilot/sqlc"
)

type variant struct {
	name     string
	estimate func(context.Context, pgx.Tx, string) (contract.Estimate, error)
	search   func(context.Context, pgx.Tx, string, int, []string) ([]contract.Unit, error)
	visible  func(context.Context, pgx.Tx, string) (bool, error)
}

var methods = []variant{
	{"Original", readEstimate, originalSearch, originalVisible},
	{"Sqlc", sqlc.Estimate, sqlc.Search, sqlc.Visible},
	{"Jet", jet.Estimate, jet.Search, jet.Visible},
}

// La lettura della stima è interna alla registrazione delle condizioni di approvazione.
// Misuriamo la sola query, prima che il chiamante gestisca l'assenza della riga.
func readEstimate(ctx context.Context, tx pgx.Tx, id string) (contract.Estimate, error) {
	var v contract.Estimate
	err := tx.QueryRow(ctx, "select estimate_high_cents, driver from ext_demand where element_id = $1", id).Scan(&v.High, &v.Driver)
	return v, err
}

func serviceSearch(ctx context.Context, tx pgx.Tx, q string, n int, ids []string) ([]contract.Unit, error) {
	rows, err := demand.SearchOrgUnits(ctx, tx, q, n, ids)
	if err != nil {
		return nil, err
	}
	out := make([]contract.Unit, len(rows))
	for i, r := range rows {
		out[i] = contract.Unit{ID: r.ID, Name: r.Name, Kind: r.Kind, Code: r.Code, ParentID: r.ParentID}
	}
	return out, nil
}

type fixture struct {
	tx                   pgx.Tx
	id, empty, ref, unit string
}

func prepare(t testing.TB, mode pgx.TxAccessMode) fixture {
	t.Helper()
	url := os.Getenv("PILOT_URL")
	if url == "" {
		t.Skip("PILOT_URL")
	}
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: mode, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	var tenant string
	if err := tx.QueryRow(ctx, "select id::text from tenants where slug = 'bench'").Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "set local role mytrack_app"); err != nil {
		t.Fatal(err)
	}
	setTenant(t, tx, tenant)
	f := fixture{tx: tx}
	err = tx.QueryRow(ctx, `select d.element_id::text,e.ref from ext_demand d join elements e
 on e.tenant_id=d.tenant_id and e.id=d.element_id
 where d.estimate_high_cents is not null and e.ref is not null and not e.is_draft
 and e.deleted_at is null and e.confidential_root_id is null order by e.ref limit 1`).Scan(&f.id, &f.ref)
	if err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, "select element_id::text from ext_demand where estimate_high_cents is null order by element_id limit 1").Scan(&f.empty)
	if err != nil {
		t.Fatal(err)
	}
	units, err := demand.SearchOrgUnits(ctx, tx, "", 1, nil)
	if err != nil || len(units) != 1 {
		t.Fatalf("SearchOrgUnits %d, %v", len(units), err)
	}
	f.unit = units[0].ID
	return f
}

func setTenant(t testing.TB, tx pgx.Tx, id string) {
	t.Helper()
	if _, err := tx.Exec(t.Context(), "select set_config('app.tenant_id',$1,true)", id); err != nil {
		t.Fatal(err)
	}
}

// Il confronto resta indipendente dal codice generato anche dopo che il servizio
// lo adotta. La stima viene controllata nel flusso di approvazione in integrazione.
var implementations = append([]variant{{"Service", nil, serviceSearch, engine.ElementRefVisible}}, methods[1:]...)

func TestParity(t *testing.T) {
	f := prepare(t, pgx.ReadOnly)
	ctx := t.Context()
	for _, m := range implementations {
		t.Run(m.name, func(t *testing.T) {
			if m.estimate != nil {
				for _, id := range []string{f.id, f.empty, f.unit} {
					want, err := readEstimate(ctx, f.tx, id)
					got, e := m.estimate(ctx, f.tx, id)
					if !errors.Is(e, err) || !reflect.DeepEqual(got, want) {
						t.Fatalf("Estimate %v, %v", err, e)
					}
				}
			}
			for _, p := range []struct {
				q     string
				limit int
				ids   []string
			}{
				{"", 0, nil}, {"a", 2, []string{}}, {"", 0, []string{f.unit}}, {"missing-unit", 1, []string{f.unit}}, {"A", 0, nil},
			} {
				want, err := originalSearch(ctx, f.tx, p.q, p.limit, p.ids)
				if err != nil {
					t.Fatal(err)
				}
				got, err := m.search(ctx, f.tx, p.q, p.limit, p.ids)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("Search %d / %d, %v", len(got), len(want), err)
				}
			}
			for _, ref := range []string{f.ref, strings.ToLower(f.ref), "missing-ref"} {
				want, err := originalVisible(ctx, f.tx, ref)
				if err != nil {
					t.Fatal(err)
				}
				got, err := m.visible(ctx, f.tx, ref)
				if err != nil || got != want || got != (ref != "missing-ref") {
					t.Fatalf("Visible %v / %v, %v", got, want, err)
				}
			}
		})
	}
}

func TestIsolation(t *testing.T) {
	f := prepare(t, pgx.ReadOnly)
	setTenant(t, f.tx, "00000000-0000-0000-0000-000000000000")
	for _, m := range implementations {
		if m.estimate != nil {
			if _, err := m.estimate(t.Context(), f.tx, f.id); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("%s Estimate %v", m.name, err)
			}
		}
		if rows, err := m.search(t.Context(), f.tx, "", 0, nil); err != nil || len(rows) != 0 {
			t.Fatalf("%s Search %v", m.name, err)
		}
		if ok, err := m.visible(t.Context(), f.tx, f.ref); err != nil || ok {
			t.Fatalf("%s Visible %v", m.name, err)
		}
	}
}

// La modifica alla richiesta sintetica resta nella transazione di prova e viene annullata.
func TestConfidentiality(t *testing.T) {
	f := prepare(t, pgx.ReadWrite)
	ctx := t.Context()
	result, err := f.tx.Exec(ctx, "update elements set confidential_root_id=id where id=$1 and confidential_root_id is null", f.id)
	if err != nil || result.RowsAffected() != 1 {
		t.Fatalf("fixture %v", err)
	}
	if _, err := f.tx.Exec(ctx, "select set_config('app.viewer','00000000-0000-0000-0000-000000000000',true)"); err != nil {
		t.Fatal(err)
	}
	for _, m := range implementations {
		if ok, err := m.visible(ctx, f.tx, f.ref); err != nil || ok {
			t.Fatalf("%s Visible %v", m.name, err)
		}
	}
}

func TestNullableDriverAndLargeEstimate(t *testing.T) {
	f := prepare(t, pgx.ReadWrite)
	const high int64 = 1 << 40
	tag, err := f.tx.Exec(t.Context(), "update ext_demand set estimate_low_cents=null,estimate_high_cents=$1,driver=null where element_id=$2", high, f.id)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("fixture %v", err)
	}
	for _, m := range methods {
		v, err := m.estimate(t.Context(), f.tx, f.id)
		if err != nil || v.Driver != nil || v.High == nil || *v.High != high {
			t.Fatalf("%s Estimate %v", m.name, err)
		}
	}
}
