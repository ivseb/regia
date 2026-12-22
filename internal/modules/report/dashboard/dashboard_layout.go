package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/rbac"
)

// ---------------------------------------------------------------------------
// Pannelli scelti da ciascuno (tabella dashboards, una riga per persona).

// Panels sono i pannelli del cruscotto, nell'ordine di default.
var Panels = []struct{ Key, Label string }{
	{"phases", "Richieste per fase e tempi di attraversamento"},
	{"late", "Richieste in ritardo"},
	{"regulatory", "Obblighi normativi"},
	{"budget", "Budget e costi"},
	{"rag", "Semafori degli status report"},
	{"reviews", "Valutazioni in ritardo per team"},
	{"load", "Carico dei team"},
	{"driver", "Distribuzione per driver"},
	{"units", "Distribuzione per unità"},
}

// PanelPref è la scelta di una persona su un pannello del cruscotto: chiave, etichetta e se è visibile.
type PanelPref struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Visible bool   `json:"visible"`
}

const layoutName = "portfolio"

// Layout restituisce i pannelli della persona: quelli salvati, poi i nuovi in coda.
func (s *Service) Layout(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PanelPref, error) {
	if !actor.HasSomewhere(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	raw, err := reportsql.New(tx).GetDashboardLayout(ctx, reportsql.GetDashboardLayoutParams{OwnerID: actor.MemberID, Name: layoutName})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var saved []PanelPref
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &saved)
	}
	labels := map[string]string{}
	for _, p := range Panels {
		labels[p.Key] = p.Label
	}
	out := []PanelPref{}
	seen := map[string]bool{}
	for _, p := range saved {
		if l, ok := labels[p.Key]; ok && !seen[p.Key] {
			out = append(out, PanelPref{Key: p.Key, Label: l, Visible: p.Visible})
			seen[p.Key] = true
		}
	}
	for _, p := range Panels {
		if !seen[p.Key] {
			out = append(out, PanelPref{Key: p.Key, Label: p.Label, Visible: true})
		}
	}
	return out, nil
}

// SaveLayout salva scelta e ordine dei pannelli della persona.
func (s *Service) SaveLayout(ctx context.Context, tx pgx.Tx, actor engine.Actor, in []PanelPref) ([]PanelPref, error) {
	if !actor.HasSomewhere(rbac.ElementRead) || actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	known := map[string]bool{}
	for _, p := range Panels {
		known[p.Key] = true
	}
	clean := []core.PanelChoice{}
	seen := map[string]bool{}
	for _, p := range in {
		if !known[p.Key] {
			return nil, engine.NotFound("panels", "", "pannello «%s» inesistente", p.Key)
		}
		if seen[p.Key] {
			continue
		}
		seen[p.Key] = true
		clean = append(clean, core.PanelChoice{Key: p.Key, Visible: p.Visible})
	}
	raw, _ := json.Marshal(clean)
	if err := reportsql.New(tx).SaveDashboardLayout(ctx, reportsql.SaveDashboardLayoutParams{Name: layoutName, OwnerID: actor.MemberID, Layout: raw}); err != nil {
		return nil, err
	}
	return s.Layout(ctx, tx, actor)
}

// dashSelect: le richieste del perimetro del cruscotto, con i filtri in $1-$4 (unità richiedente, motivazione,
// creazione da, a) e il perimetro di chi legge solo alcune unità in app.dash_scope (vuoto = tutto).
const dashSelect = `select e.id, e.number, e.title, e.state_id, e.created_at, e.resolved_at, e.ref,
		       d.driver, d.requesting_unit_id, d.desired_date, d.regulatory_deadline, coalesce(d.is_mandatory, false) as mandatory
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
		cross join (select string_to_array(nullif(current_setting('app.dash_scope', true), ''), ',')::uuid[] as units) sc
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
		  and ($1::text is null or d.requesting_unit_id in (select u.id from org_units u where lower(u.name) = lower($1)))
		  and ($2::text is null or d.driver = $2)
		  and ($3::timestamptz is null or e.created_at >= $3)
		  and ($4::timestamptz is null or e.created_at < $4)
		  and (sc.units is null or e.unit_id = any(sc.units) or d.requesting_unit_id = any(sc.units))`

// dashPerimeter prepara il perimetro delle richieste e restituisce la CTE «req» da cui leggono le query del
// cruscotto, che ricevono sempre i filtri come $1-$4. Di norma il perimetro si calcola una volta in una
// tabella temporanea della transazione, invece di ripetere il join su tutte le richieste in ~15 query (con
// 120.000 richieste: da 1,2 s a meno di 0,4 s, benchmark 2026-11-24). In una transazione di sola lettura
// (chi amministra vede l'organizzazione come un'altra persona) una tabella non si può creare: il perimetro
// diventa una CTE materializzata, calcolata in ogni query.
//
// Per questo le query del cruscotto che leggono «req» restano SQL testuale e non passano da sqlc: il prefisso
// cambia a runtime (tabella temporanea o CTE) e la tabella temporanea non esiste quando le query si verificano.
func dashPerimeter(ctx context.Context, tx pgx.Tx, args []any, scope []string) (string, error) {
	if scope != nil && len(scope) == 0 {
		return "", engine.ErrForbidden // un perimetro vuoto non vuol dire «tutto»
	}
	var readOnly bool
	if err := tx.QueryRow(ctx, `select set_config('app.dash_scope', $1, true) is not null, current_setting('transaction_read_only') = 'on'`,
		strings.Join(scope, ",")).Scan(new(bool), &readOnly); err != nil {
		return "", err
	}
	if readOnly {
		return `with req as materialized (` + dashSelect + `)`, nil
	}
	if _, err := tx.Exec(ctx, `create temp table dash_req (
			id uuid, number bigint, title text, state_id uuid, created_at timestamptz, resolved_at timestamptz,
			ref text, driver text, requesting_unit_id uuid, desired_date date, regulatory_deadline date, mandatory boolean
		) on commit drop`); err != nil {
		return "", err
	}
	// La tabella si riempie con i filtri veri; le query la rileggono con $1-$4 nel testo (sempre veri),
	// perché ogni query li riceve in blocco.
	if _, err := tx.Exec(ctx, `insert into dash_req `+dashSelect, args...); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `create index on dash_req (id)`); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `analyze dash_req`); err != nil {
		return "", err
	}
	return `with req as not materialized (select * from dash_req
		where ($1::text is null or true) and ($2::text is null or true) and ($3::timestamptz is null or true) and ($4::timestamptz is null or true))`, nil
}
