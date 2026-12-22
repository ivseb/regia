package vulns

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Cruscotto

// VulnKPIs sono i numeri in alto.
type VulnKPIs struct {
	Open         int      `json:"open"`
	Overdue      int      `json:"overdue"`
	Soon         int      `json:"soon"`
	NoSLA        int      `json:"no_sla"`
	Exceptions   int      `json:"exceptions"`
	Pending      int      `json:"exceptions_pending"`
	Resolved30   int      `json:"resolved_30d"`
	MTTRDays     *float64 `json:"mttr_days"`
	AvgAgeDays   *float64 `json:"avg_age_days"`
	SoonDays     int      `json:"soon_days"`
	CriticalOpen int      `json:"critical_open"` // tutte le critiche da correggere
	CriticalProd int      `json:"critical_prod"` // quelle sulla versione in produzione: lo stesso numero del pannello DevSecOps
	// KEVOpen: da correggere e usate in attacchi nel mondo (catalogo KEV).
	KEVOpen int `json:"kev_open"`
	// Ownerless: da correggere senza un team che se ne occupi (l'applicazione non ha un team owner).
	Ownerless int `json:"ownerless"`
	// Untriaged: da correggere senza una dichiarazione di triage.
	Untriaged int `json:"untriaged"`
	// NotAffected: dichiarate «non ci riguarda» e ancora presenti nei report.
	NotAffected int `json:"not_affected"`
}

// ThirdPartyKPIs: le vulnerabilità da correggere in software di terze parti, contate con tutti i
// filtri tranne quello di origine (servono a dire «e ce ne sono anche altrove» a chi guarda solo
// le applicazioni sviluppate da noi).
type ThirdPartyKPIs struct {
	Open     int `json:"open"`
	Critical int `json:"critical"`
	High     int `json:"high"`
}

// AgingRow: vulnerabilità da correggere di una gravità per età.
type AgingRow struct {
	Severity string `json:"severity"`
	Buckets  [4]int `json:"buckets"` // 0-7, 8-30, 31-90, oltre 90 giorni
	Overdue  int    `json:"overdue"`
	Total    int    `json:"total"`
}

// GroupRow è una riga per team o per applicazione.
type GroupRow struct {
	ID          string  `json:"id"`
	Key         string  `json:"key,omitempty"`
	Name        string  `json:"name"`
	Team        *string `json:"team,omitempty"`
	Criticality *string `json:"criticality,omitempty"`
	DORA        bool    `json:"dora,omitempty"`
	Open        int     `json:"open"`
	Overdue     int     `json:"overdue"`
	Soon        int     `json:"soon"`
	Critical    int     `json:"critical"`
	Exceptions  int     `json:"exceptions"`
	OldestDays  int     `json:"oldest_overdue_days"`
	// Origin: internal o third_party (solo per le applicazioni).
	Origin string `json:"origin,omitempty"`
}

// TrendPoint è una settimana: aperte a fine settimana, scadute, nuove e chiuse nella settimana.
type TrendPoint struct {
	At      time.Time `json:"at"`
	Open    int       `json:"open"`
	Overdue int       `json:"overdue"`
	Opened  int       `json:"opened"`
	Closed  int       `json:"closed"`
}

// VulnDashboard è il cruscotto.
type VulnDashboard struct {
	KPIs VulnKPIs `json:"kpis"`
	// ThirdParty: il software di terze parti, a prescindere dal filtro di origine.
	ThirdParty ThirdPartyKPIs `json:"third_party"`
	Aging      []AgingRow     `json:"aging"`
	Teams      []GroupRow     `json:"teams"`
	Apps       []GroupRow     `json:"applications"`
	Trend      []TrendPoint   `json:"trend"`
	// Ownerless: le applicazioni con vulnerabilità da correggere e nessun team owner (la coda di
	// chi fa sicurezza: va trovato un padrone).
	Ownerless []GroupRow `json:"ownerless"`
	// Phases: mediane per fase delle vulnerabilità chiuse negli ultimi PhaseDays giorni.
	// Fixes: le correzioni degli ultimi PhaseDays giorni, le ritirate, quelle da firmare.
	Fixes      FixStats     `json:"fixes"`
	Phases     PhaseStats   `json:"phases"`
	PhaseTeams []PhaseStats `json:"phase_teams"`
	PhaseDays  int          `json:"phase_days"`
	Filter     struct {
		Teams []IDName `json:"teams"`
		Apps  []IDName `json:"applications"`
	} `json:"filters"`
	CanAct       bool `json:"can_act"`
	CanConfigure bool `json:"can_configure"`
	// CanSecure: chiude le critiche e segna i falsi positivi su ogni applicazione (devsecops.vuln).
	CanSecure bool `json:"can_secure"`
}

// IDName è una voce di elenco.
type IDName struct {
	ID   string `json:"id"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

// VulnDashboard calcola il cruscotto. I filtri su team, applicazione, gravità e testo valgono per
// tutto; stadio e scadenza no (il cruscotto fissa da sé cosa conta).
func (s *Service) VulnDashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (*VulnDashboard, error) {
	return s.vulnDashboard(ctx, tx, actor, fl, false)
}

// ApplicationKPIs usa gli stessi conteggi e lo stesso perimetro del cruscotto,
// senza costruire trend, classifiche e distribuzioni per la scheda applicazione.
func (s *Service) ApplicationKPIs(ctx context.Context, tx pgx.Tx, actor engine.Actor, app string) (VulnKPIs, error) {
	dash, err := s.vulnDashboard(ctx, tx, actor, VulnFilter{Application: app}, true)
	if err != nil {
		return VulnKPIs{}, err
	}
	return dash.KPIs, nil
}

func (s *Service) vulnDashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter, kpiOnly bool) (*VulnDashboard, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	where, args := fl.Where(3, actor.MemberID, true, now, pol.SoonDays)
	d := &VulnDashboard{Aging: []AgingRow{}, Teams: []GroupRow{}, Apps: []GroupRow{}, Trend: []TrendPoint{}, Ownerless: []GroupRow{}, PhaseTeams: []PhaseStats{}, CanAct: CanAct(actor), CanConfigure: core.CanConfigure(actor), CanSecure: CanSecure(actor)}
	d.KPIs.SoonDays = pol.SoonDays
	prodIDs, err := s.prodCriticalIDs(ctx, tx)
	if err != nil {
		return nil, err
	}
	common := append([]any{now, pol.SoonDays}, args...)
	run := &dashboardRun{s: s, tx: tx, actor: actor, fl: fl, pol: pol, now: now, where: where, common: common,
		prodArg: "$" + strconv.Itoa(len(common)+1), openish: fl.OpenCond(), d: d}

	if err := run.kpis(ctx, prodIDs); err != nil {
		return nil, err
	}
	if kpiOnly {
		return d, nil
	}
	if err := run.thirdParty(ctx); err != nil {
		return nil, err
	}
	if err := run.aging(ctx); err != nil {
		return nil, err
	}
	if err := run.groups(ctx); err != nil {
		return nil, err
	}
	d.PhaseDays = PhaseDays
	if d.Phases, d.PhaseTeams, err = s.PhaseStats(ctx, tx, actor, fl); err != nil {
		return nil, err
	}
	if d.Fixes, err = s.FixStats(ctx, tx); err != nil {
		return nil, err
	}
	if err := run.trend(ctx); err != nil {
		return nil, err
	}
	return run.filters(ctx)
}

// dashboardRun tiene i valori condivisi dai passi che compongono il cruscotto.
type dashboardRun struct {
	s       *Service
	tx      pgx.Tx
	actor   engine.Actor
	fl      VulnFilter
	pol     VulnPolicy
	now     time.Time
	where   string
	common  []any
	prodArg string
	openish string
	d       *VulnDashboard
}

// kpis calcola i conteggi di testa, poi le eccezioni in vigore e in attesa.
func (r *dashboardRun) kpis(ctx context.Context, prodIDs []string) error {
	s, tx, d, where, openish, prodArg := r.s, r.tx, r.d, r.where, r.openish, r.prodArg
	err := tx.QueryRow(ctx, `select `+CountVulns(openish)+`,
		`+CountVulns(openish+` and f.due_at < $1::timestamptz`)+`,
		`+CountVulns(openish+` and f.due_at >= $1::timestamptz and f.due_at < $1::timestamptz + $2::int * interval '1 day'`)+`,
		`+CountVulns(openish+` and f.due_at is null`)+`,
		`+CountVulns(openish+` and f.severity = 'critical'`)+`,
		`+CountVulns(openish+` and f.severity = 'critical' and f.id::text = any(`+prodArg+`::text[])`)+`,
		`+CountVulns(`f.stage in ('resolved','closed') and f.closed_at >= $1::timestamptz - interval '30 days'`)+`,
		avg(extract(epoch from (f.closed_at - f.first_seen)) / 86400) filter (where f.stage in ('resolved','closed') and f.closed_at >= $1::timestamptz - interval '90 days'),
		avg(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400) filter (where `+openish+`),
		`+CountVulns(openish+` and f.kev`)+`,
		`+CountVulns(openish+` and f.application_element_id is not null and a.owner_team_id is null`)+`,
		`+CountVulns(openish+` and f.statement_id is null`)+`,
		`+CountVulns(`f.stage = 'not_affected'`)+`
		`+VulnFrom+` where `+where, append(slices.Clone(r.common), prodIDs)...).
		Scan(&d.KPIs.Open, &d.KPIs.Overdue, &d.KPIs.Soon, &d.KPIs.NoSLA, &d.KPIs.CriticalOpen, &d.KPIs.CriticalProd, &d.KPIs.Resolved30, &d.KPIs.MTTRDays, &d.KPIs.AvgAgeDays,
			&d.KPIs.KEVOpen, &d.KPIs.Ownerless, &d.KPIs.Untriaged, &d.KPIs.NotAffected)
	if err != nil {
		return err
	}
	// Eccezioni: in vigore e in attesa, per le applicazioni del filtro.
	exCounts, err := vulnsql.New(tx).ExceptionCountsForDashboard(ctx, vulnsql.ExceptionCountsForDashboardParams{Today: s.Today(), Application: sqlval.OptionalString(r.fl.Application)})
	if err != nil {
		return err
	}
	d.KPIs.Exceptions, d.KPIs.Pending = int(exCounts.Approved), int(exCounts.Pending)

	return nil
}

// thirdParty conta le vulnerabilità di terze parti.
func (r *dashboardRun) thirdParty(ctx context.Context) error {
	openish := r.openish
	// Le terze parti, senza il filtro di origine: gli altri filtri restano.
	flTP := r.fl
	flTP.Origin = "third_party"
	whereTP, argsTP := flTP.Where(3, r.actor.MemberID, true, r.now, r.pol.SoonDays)
	if err := r.tx.QueryRow(ctx, `select `+CountVulns(openish)+`,
		`+CountVulns(openish+` and f.severity = 'critical'`)+`,
		`+CountVulns(openish+` and f.severity = 'high'`)+`
		`+VulnFrom+` where `+whereTP+` and $1::timestamptz is not null and $2::int is not null`, append([]any{r.now, r.pol.SoonDays}, argsTP...)...).
		Scan(&r.d.ThirdParty.Open, &r.d.ThirdParty.Critical, &r.d.ThirdParty.High); err != nil {
		return err
	}
	return nil
}

// aging conta per gravità l'età delle vulnerabilità da correggere.
func (r *dashboardRun) aging(ctx context.Context) error {
	where, openish := r.where, r.openish
	rows, err := r.tx.Query(ctx, `select f.severity,
		`+CountVulns(`$1::timestamptz - f.first_seen < interval '8 days'`)+`,
		`+CountVulns(`$1::timestamptz - f.first_seen >= interval '8 days' and $1::timestamptz - f.first_seen < interval '31 days'`)+`,
		`+CountVulns(`$1::timestamptz - f.first_seen >= interval '31 days' and $1::timestamptz - f.first_seen < interval '91 days'`)+`,
		`+CountVulns(`$1::timestamptz - f.first_seen >= interval '91 days'`)+`,
		`+CountVulns(`f.due_at < $1::timestamptz`)+`, `+CountVulns("")+`
		`+VulnFrom+` where `+where+` and `+openish+` and $2::int is not null group by 1`, r.common...)
	if err != nil {
		return err
	}
	bySev := map[string]AgingRow{}
	for rows.Next() {
		var row AgingRow
		if err := rows.Scan(&row.Severity, &row.Buckets[0], &row.Buckets[1], &row.Buckets[2], &row.Buckets[3], &row.Overdue, &row.Total); err != nil {
			rows.Close()
			return err
		}
		bySev[row.Severity] = row
	}
	rows.Close()
	for _, sev := range VulnSeverities {
		row, ok := bySev[sev]
		if !ok {
			row = AgingRow{Severity: sev}
		}
		r.d.Aging = append(r.d.Aging, row)
	}

	return nil
}

// groupRows legge un elenco di righe aggregate per le vulnerabilità da correggere.
func (r *dashboardRun) groupRows(ctx context.Context, sel, from, groupBy, order string, limit int) ([]GroupRow, error) {
	where, openish := r.where, r.openish
	rows, err := r.tx.Query(ctx, `select `+sel+`,
			`+CountVulns("")+`, `+CountVulns(`f.due_at < $1::timestamptz`)+`,
			`+CountVulns(`f.due_at >= $1::timestamptz and f.due_at < $1::timestamptz + $2::int * interval '1 day'`)+`,
			`+CountVulns(`f.severity in ('critical','high')`)+`,
			coalesce(max(extract(epoch from ($1::timestamptz - f.due_at)) / 86400) filter (where f.due_at < $1::timestamptz), 0)::int
			`+from+` where `+where+` and `+openish+` group by `+groupBy+` order by `+order+` limit `+strconv.Itoa(limit), r.common...)
	if err != nil {
		return nil, err
	}
	// Mai nil: senza vulnerabilità l'interfaccia riceve [] (con null andava in errore).
	out := []GroupRow{}
	for rows.Next() {
		var row GroupRow
		var id, key *string
		if err := rows.Scan(&id, &key, &row.Name, &row.Team, &row.Criticality, &row.DORA, &row.Open, &row.Overdue, &row.Soon, &row.Critical, &row.OldestDays); err != nil {
			rows.Close()
			return nil, err
		}
		if id != nil {
			row.ID = *id
		}
		if key != nil {
			row.Key = *key
		}
		out = append(out, row)
	}
	rows.Close()
	return out, rows.Err()
}

// groups riempie gli elenchi per team, per applicazione e quello senza padrone.
func (r *dashboardRun) groups(ctx context.Context) error {
	var err error
	if r.d.Teams, err = r.groupRows(ctx, `f.team_id::text, null::text, coalesce(t.name, 'Senza team'), null::text, null::text, false`, VulnFrom,
		"f.team_id, t.name", "8 desc, 7 desc, 3", 25); err != nil {
		return err
	}
	// Ordine: scadute, poi aperte.
	if r.d.Apps, err = r.groupRows(ctx, `f.application_element_id::text, ae.ref, coalesce(ae.title, 'Senza applicazione'), t.name, a.criticality, coalesce(a.supports_critical_function, false)`, VulnFrom,
		"f.application_element_id, ae.ref, ae.title, t.name, a.criticality, a.supports_critical_function", "8 desc, 7 desc, 3", 30); err != nil {
		return err
	}
	// Le colonne dell'elenco per team contano da sole le eccezioni: una query a parte.
	exc := map[string]int{}
	erows, err := vulnsql.New(r.tx).ApprovedExceptionsPerApplication(ctx, r.s.Today())
	if err != nil {
		return err
	}
	for _, e := range erows {
		exc[e.ApplicationID] = int(e.Total)
	}
	for i := range r.d.Apps {
		r.d.Apps[i].Exceptions = exc[r.d.Apps[i].ID]
	}
	// La coda senza padrone: applicazioni senza team owner con vulnerabilità da correggere.
	if r.d.Ownerless, err = r.groupRows(ctx, `f.application_element_id::text, ae.ref, ae.title, null::text, a.criticality, coalesce(a.supports_critical_function, false)`,
		VulnFrom, "f.application_element_id, ae.ref, ae.title, a.criticality, a.supports_critical_function having bool_and(a.owner_team_id is null) and f.application_element_id is not null",
		"8 desc, 7 desc, 3", 50); err != nil {
		return err
	}
	if err := r.s.groupOrigins(ctx, r.tx, r.d.Apps, r.d.Ownerless); err != nil {
		return err
	}
	return nil
}

// trend legge l'andamento delle ultime dodici settimane.
func (r *dashboardRun) trend(ctx context.Context) error {
	where := r.where
	trows, err := r.tx.Query(ctx, `select w.t,
		`+CountVulns(`f.first_seen <= w.t and (f.closed_at is null or f.closed_at > w.t)`)+`,
		`+CountVulns(`f.first_seen <= w.t and (f.closed_at is null or f.closed_at > w.t) and f.due_at < w.t`)+`,
		`+CountVulns(`f.first_seen > w.t - interval '7 days' and f.first_seen <= w.t`)+`,
		`+CountVulns(`f.closed_at > w.t - interval '7 days' and f.closed_at <= w.t`)+`
		from generate_series($1::timestamptz - interval '77 days', $1::timestamptz, interval '7 days') w(t)
		left join lateral (select f.* `+VulnFrom+` where `+where+` and $2::int is not null) f on true
		group by w.t order by w.t`, r.common...)
	if err != nil {
		return err
	}
	for trows.Next() {
		var p TrendPoint
		if err := trows.Scan(&p.At, &p.Open, &p.Overdue, &p.Opened, &p.Closed); err != nil {
			trows.Close()
			return err
		}
		r.d.Trend = append(r.d.Trend, p)
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return err
	}

	return nil
}

// filters riempie le voci dei filtri e restituisce il cruscotto, anche quando la lettura delle
// applicazioni finisce con un errore.
func (r *dashboardRun) filters(ctx context.Context) (*VulnDashboard, error) {
	teams, err := vulnsql.New(r.tx).ActiveTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range teams {
		r.d.Filter.Teams = append(r.d.Filter.Teams, IDName{ID: t.ID, Name: t.Name})
	}
	arows, err := r.tx.Query(ctx, `select distinct ae.id::text, ae.ref, ae.title
		from findings f join elements ae on ae.tenant_id = f.tenant_id and ae.id = f.application_element_id
		join spaces asp on asp.tenant_id = ae.tenant_id and asp.id = ae.space_id
		where f.stage in `+OpenStages+FindingNotArchived+` order by 3 limit 300`)
	if err != nil {
		return nil, err
	}
	for arows.Next() {
		var t IDName
		if err := arows.Scan(&t.ID, &t.Key, &t.Name); err != nil {
			arows.Close()
			return nil, err
		}
		r.d.Filter.Apps = append(r.d.Filter.Apps, t)
	}
	arows.Close()
	if err := arows.Err(); err != nil {
		return nil, err
	}
	// La lista delle applicazioni del filtro non passa da where: si tolgono qui quelle riservate
	// che chi legge non vede.
	if err := r.hideFilterApps(ctx); err != nil {
		return nil, err
	}
	if r.d.Filter.Teams == nil {
		r.d.Filter.Teams = []IDName{}
	}
	if r.d.Filter.Apps == nil {
		r.d.Filter.Apps = []IDName{}
	}
	return r.d, nil
}

// hideFilterApps toglie dalle voci del filtro le applicazioni riservate nascoste a chi legge.
func (r *dashboardRun) hideFilterApps(ctx context.Context) error {
	ids := make([]string, 0, len(r.d.Filter.Apps))
	for _, a := range r.d.Filter.Apps {
		ids = append(ids, a.ID)
	}
	hidden, err := core.HiddenApps(ctx, r.tx, ids)
	if err != nil || len(hidden) == 0 {
		return err
	}
	r.d.Filter.Apps = slices.DeleteFunc(r.d.Filter.Apps, func(a IDName) bool { return hidden[a.ID] })
	return nil
}

// groupOrigins segna l'origine sulle righe per applicazione (le sole di terze parti ne portano una
// diversa da internal; le altre restano «internal»).
func (s *Service) groupOrigins(ctx context.Context, tx pgx.Tx, lists ...[]GroupRow) error {
	ids := []string{}
	for _, l := range lists {
		for _, r := range l {
			if r.ID != "" {
				ids = append(ids, r.ID)
			}
		}
	}
	thirdIDs, err := vulnsql.New(tx).ThirdPartyApplicationIDs(ctx, ids)
	if err != nil {
		return err
	}
	third := map[string]bool{}
	for _, id := range thirdIDs {
		third[id] = true
	}
	for _, l := range lists {
		for i := range l {
			if l[i].ID != "" {
				l[i].Origin = "internal"
				if third[l[i].ID] {
					l[i].Origin = "third_party"
				}
			}
		}
	}
	return nil
}
