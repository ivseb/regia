package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/modules/regolato"
	"regia/internal/platform/tenant"
)

// Modello «SDLC regolato» (ondata 6): applicato a un'organizzazione nuova accende il processo regolato con i
// contenuti d'esempio; riapplicato non duplica niente.
func TestSdlcRegolato(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sdlcr-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "SDLC regolato", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	apply := func() *regolato.Result {
		t.Helper()
		var res *api.ModelResult
		if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
			var err error
			res, err = api.ApplyModelFull(ctx, tx, adminID, regolato.ModelKey)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if res == nil || res.Regolato == nil {
			t.Fatalf("il modello non ha dato un esito: %+v", res)
		}
		return res.Regolato
	}
	count := func(r *regolato.Result, kind string, isNew bool) int {
		n := 0
		for _, it := range r.Items {
			if it.Kind == kind && it.New == isNew {
				n++
			}
		}
		return n
	}

	// --- 1. Primo giro: tutto nuovo ---------------------------------------------------------------
	first := apply()
	for kind, want := range map[string]int{"review_type": 6, "document_plan": 18, "plan_template": 2, "process": 1, "catalog": 1} {
		if got := count(first, kind, true); got != want {
			t.Errorf("voci nuove %s: %d, attese %d (%+v)", kind, got, want, first.Items)
		}
	}
	if got := count(first, "field", true); got < 14 {
		t.Errorf("campi nuovi: %d", got)
	}

	// --- 2. Secondo giro: niente di nuovo ------------------------------------------------------------
	second := apply()
	for _, it := range second.Items {
		if it.New {
			t.Errorf("riapplicato: «%s» (%s) risulta ancora nuovo", it.Key, it.Kind)
		}
	}
	if len(second.Items) != len(first.Items) {
		t.Errorf("le voci cambiano tra il primo e il secondo giro: %d e %d", len(first.Items), len(second.Items))
	}
}
