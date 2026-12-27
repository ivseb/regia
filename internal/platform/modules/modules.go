// Package modules dice quali moduli del prodotto un'organizzazione ha accesi e a quale modulo
// appartiene ogni tipo di elemento. Lo leggono sia le API sia il motore.
package modules

import (
	"context"
	"maps"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/modules/internal/modulesql"
)

// Moduli del prodotto che un'organizzazione accende e spegne. Le chiavi sono quelle del catalogo
// di internal/api/shared e di web/src/modules.ts. Stanno qui perché le legge anche il motore: un
// modulo spento non deve solo sparire dalle pagine, ma anche smettere di agire sugli altri.
const (
	Discovery    = "discovery"
	Demand       = "demand"
	Projects     = "projects"
	Work         = "work"
	Timesheet    = "timesheet"
	Knowledge    = "knowledge"
	Devsecops    = "devsecops"
	GRC          = "grc"
	Architecture = "architecture"
	Continuity   = "continuity"
	Testing      = "testing"
)

// offByDefault: senza una riga in tenant_modules il modulo è spento.
var offByDefault = map[string]bool{Discovery: true, Continuity: true, Testing: true}

// ofType: il modulo a cui appartiene ogni tipo di elemento di serie.
var ofType = map[string]string{
	"business_request": Demand, "impact": Demand,
	"program": Projects, "project": Projects, "work_package": Projects, "plan_activity": Projects,
	"milestone": Projects, "deliverable": Projects, "change_request": Projects, "progress_claim": Projects,
	"epic": Work, "story": Work, "task": Work, "bug": Work, "sprint": Work,
	"page":   Knowledge,
	"change": Devsecops, "change_model": Devsecops, "security_test": Devsecops,
	"risk": GRC, "incident": GRC, "ict_provider": GRC, "control": GRC, "evidence": GRC,
	"application": Architecture, "logical_asset": Architecture, "capability": Architecture,
	"bia": Continuity, "resilience_test": Continuity,
	"test_case": Testing,
}

// OffByDefault dice se il modulo è spento finché nessuno lo accende.
func OffByDefault(module string) bool { return offByDefault[module] }

// OfType è il modulo di un tipo di elemento; vuoto se il tipo non appartiene a nessun modulo.
func OfType(typeKey string) string { return ofType[typeKey] }

// Hidden dice se gli elementi del tipo non si aprono perché il loro modulo è spento. Il catalogo delle
// applicazioni fa eccezione: resta in lettura anche senza l'architettura, perché lo usano le altre aree.
func Hidden(off map[string]bool, typeKey string) bool {
	m := ofType[typeKey]
	return m != Architecture && off[m]
}

// Off legge i moduli spenti dell'organizzazione corrente: quelli spenti a mano e quelli
// spenti di partenza che nessuno ha ancora acceso.
func Off(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	rows, err := modulesql.New(tx).StoredModules(ctx)
	if err != nil {
		return nil, err
	}
	off := maps.Clone(offByDefault)
	for _, r := range rows {
		if r.Enabled {
			delete(off, r.Module)
		} else {
			off[r.Module] = true
		}
	}
	// Le ore si registrano sul lavoro dei team: senza delivery non c'è niente su cui segnarle.
	if off[Work] {
		off[Timesheet] = true
	}
	return off, nil
}

// TypeOn dice se il modulo del tipo è acceso (un tipo senza modulo lo è sempre).
func TypeOn(ctx context.Context, tx pgx.Tx, typeKey string) (bool, error) {
	m := OfType(typeKey)
	if m == "" {
		return true, nil
	}
	off, err := Off(ctx, tx)
	return !off[m], err
}

// AllOff dice se i moduli indicati sono tutti spenti: un'area che serve a più moduli si ferma solo allora.
// Lo usano i lavori a tempo, che senza questo controllo solleciterebbero per pagine che nessuno può aprire.
func AllOff(ctx context.Context, tx pgx.Tx, keys ...string) (bool, error) {
	off, err := Off(ctx, tx)
	if err != nil {
		return false, err
	}
	return !AnyOn(off, keys...), nil
}

// AnyOn dice se almeno uno dei moduli indicati è acceso, dato l'elenco di quelli spenti.
func AnyOn(off map[string]bool, keys ...string) bool {
	for _, k := range keys {
		if !off[k] {
			return true
		}
	}
	return false
}
