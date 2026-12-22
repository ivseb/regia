package vulns

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
)

// AppRef è un'applicazione del pannello.
type AppRef struct {
	ID               string  `json:"id"`
	Key              string  `json:"key"`
	Name             string  `json:"name"`
	Code             *string `json:"code"`
	Criticality      *string `json:"criticality"`
	CriticalFunction bool    `json:"supports_critical_function"`
	Team             *string `json:"team"`
}

// EnvCell è la versione di un servizio in un ambiente.
type EnvCell struct {
	Version    string    `json:"version"`
	At         time.Time `json:"at"`
	LastStatus string    `json:"last_status"` // stato dell'ultimo tentativo (anche fallito)
	LastAt     time.Time `json:"last_at"`
}

// ServiceRow è un servizio del pannello.
type ServiceRow struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Repository       *string            `json:"repository"`
	Provider         *string            `json:"provider"`
	URL              *string            `json:"url"`
	ApplicationID    *string            `json:"application_id"`
	ApplicationKey   *string            `json:"application_key"`
	Application      *string            `json:"application"`
	OnPipeline       bool               `json:"on_pipeline"`
	FirstSeen        *time.Time         `json:"first_seen_at"`
	LastSeen         *time.Time         `json:"last_seen_at"`
	ProdVersion      string             `json:"prod_version"`
	ProdSince        *time.Time         `json:"prod_since"`
	Release          *ReleaseView       `json:"release"`
	CVEToday         *CVECounts         `json:"cves_today"`
	CVEAtRelease     *CVECounts         `json:"cves_at_release"`
	Runtimes         []RuntimeView      `json:"runtimes"`
	DaysSinceRelease *int               `json:"days_since_release"`
	Stale            bool               `json:"stale"`
	Envs             map[string]EnvCell `json:"environments"`
	Releases         int                `json:"releases"`
}

// Trend è un numero oggi e sette giorni fa.
type Trend struct {
	Now     int `json:"now"`
	WeekAgo int `json:"week_ago"`
}

// KPIs sono i tre numeri in testa al pannello.
type KPIs struct {
	CriticalCVEs   Trend `json:"critical_cves"`
	BlockingChecks Trend `json:"blocking_checks"`
	Stale          Trend `json:"stale"`
	StaleDays      int   `json:"stale_days"`
	Services       int   `json:"services"`
	OnPipeline     int   `json:"on_pipeline"`
	Unscanned      int   `json:"unscanned"` // servizi la cui versione in produzione non ha mai avuto una scansione
	// NoChecks: servizi il cui rilascio in produzione non ha nessun esito dei controlli. Lo zero
	// dei controlli falliti non li riguarda: senza esiti non vuol dire «tutto passato».
	NoChecks int `json:"no_checks"`
	// ThirdPartyCritical: CVE critiche in produzione nei servizi di applicazioni di terze parti,
	// che i tre numeri della panoramica non contano (solo nella panoramica generale).
	ThirdPartyCritical int `json:"third_party_critical"`
}

// EnvView è un ambiente.
type EnvView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Production bool   `json:"production"`
	Ordinal    int    `json:"ordinal"`
}

// ChangeGroup sono i rilasci di un change (o quelli senza change).
type ChangeGroup struct {
	Total    int           `json:"total,omitempty"`
	Change   *ChangeRef    `json:"change"`
	Releases []ReleaseView `json:"releases"`
	Last     time.Time     `json:"last"`
}

// Panel è il pannello "Produzione" di un asset logico o di un'applicazione.
type Panel struct {
	Subject      map[string]string `json:"subject"`
	Applications []AppRef          `json:"applications"`
	KPIs         KPIs              `json:"kpis"`
	Services     []ServiceRow      `json:"services"`
	Environments []EnvView         `json:"environments"`
	Changes      []ChangeGroup     `json:"changes"`
	CanConfigure bool              `json:"can_configure"`
}

// ElementRef risolve una chiave (ARC-3) o un id in elemento con il tipo.
func ElementRef(ctx context.Context, tx pgx.Tx, ref string) (id, key, title, typ string, err error) {
	// Mantiene la ricerca sull'indice per id. Nel precedente OR la funzione
	// element_ref_id veniva ripetuta per ogni elemento dell'organizzazione.
	ref = strings.TrimSpace(ref)
	q := vulnsql.New(tx)
	if engine.IsUUID(ref) {
		var row vulnsql.ElementByIDRow
		row, err = q.ElementByID(ctx, ref)
		id, key, title, typ = row.ID, row.Key, row.Title, row.TypeKey
	} else {
		var row vulnsql.ElementByRefRow
		row, err = q.ElementByRef(ctx, ref)
		id, key, title, typ = row.ID, row.Key, row.Title, row.TypeKey
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.ErrNotFound
	}
	return
}

func appsOf(ctx context.Context, tx pgx.Tx, ids []string) ([]AppRef, error) {
	rows, err := vulnsql.New(tx).ApplicationRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]AppRef, len(rows))
	for i, r := range rows {
		out[i] = AppRef(r)
	}
	return out, nil
}

// AssetApps: le applicazioni che compongono l'asset o che l'asset usa. Le riservate che chi legge
// non vede non ne fanno parte: né loro né i loro servizi e rilasci compaiono nei pannelli.
func AssetApps(ctx context.Context, tx pgx.Tx, assetID string) ([]string, error) {
	ids, err := vulnsql.New(tx).AssetApplicationIDs(ctx, vulnsql.AssetApplicationIDsParams{AssetID: assetID, RelationKeys: AssetRelationKeys()})
	if err != nil {
		return nil, err
	}
	hidden, err := core.HiddenApps(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(ids, func(a string) bool { return hidden[a] }), nil
}

func panelScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (map[string]string, []string, error) {
	if !actor.Has(core.PermRead) {
		return nil, nil, engine.ErrForbidden
	}
	id, key, title, typ, err := ElementRef(ctx, tx, ref)
	if err != nil {
		return nil, nil, err
	}
	var appIDs []string
	switch typ {
	case architecture.AssetType:
		if appIDs, err = AssetApps(ctx, tx, id); err != nil {
			return nil, nil, err
		}
	case architecture.AppType:
		appIDs = []string{id}
	default:
		return nil, nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "il pannello è di un asset logico o di un'applicazione")
	}

	return map[string]string{"id": id, "key": key, "title": title, "type": typ}, appIDs, nil
}

// Panel compone il pannello di un asset logico (le sue applicazioni) o di un'applicazione.
func (s *Service) Panel(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Panel, error) {
	return s.ProductionPanel(ctx, tx, actor, ref, false)
}

// ProductionPanel è Panel con l'opzione summary: senza i rilasci raggruppati per change, che si
// leggono a pagine con PanelChanges.
func (s *Service) ProductionPanel(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, summary bool) (*Panel, error) {
	subject, appIDs, err := panelScope(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	p := &Panel{Subject: subject, CanConfigure: core.CanConfigure(actor)}
	if p.Applications, err = appsOf(ctx, tx, appIDs); err != nil {
		return nil, err
	}
	rows, err := s.ServiceRows(ctx, tx, "s.archived_at is null and s.application_element_id = any($1) and s.id in (select id from application_release_services)", st, appIDs)
	if err != nil {
		return nil, err
	}
	p.Services = rows
	svcIDs := make([]string, len(rows))
	for i, r := range rows {
		svcIDs[i] = r.ID
	}
	if p.KPIs, err = s.Kpis(ctx, tx, svcIDs, rows, st); err != nil {
		return nil, err
	}
	if p.Environments, err = envsOf(ctx, tx, svcIDs); err != nil {
		return nil, err
	}
	if summary {
		p.Changes = []ChangeGroup{}
		return p, nil
	}
	// Compatibilità con il riepilogo usato dalla scheda.
	rels, err := LoadReleases(ctx, tx, "r.service_id = any($1) order by r.released_at desc,r.id desc limit 120", svcIDs)
	if err != nil {
		return nil, err
	}
	p.Changes = groupByChange(rels)
	return p, nil
}

// PanelChanges pagina per change, senza dividere un cambio fra applicativi.
// Ogni gruppo ha la sua finestra di rilasci, anche quello senza change.
func (s *Service) PanelChanges(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, group string, page *core.HistoryPage) ([]ChangeGroup, error) {
	_, apps, err := panelScope(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	const base = `with scoped as (
   select r.id,r.released_at,coalesce(c.id::text,'none') bucket
   from releases r join application_release_services s on s.tenant_id=r.tenant_id and s.id=r.service_id ` + releaseChangeJoin + `
   where s.archived_at is null and s.application_element_id=any($1::uuid[])
 ) `
	var ids []string
	var totals map[string]int
	if group != "" {
		err = tx.QueryRow(ctx, base+`select count(*),array(select id::text from scoped where bucket=$2 order by released_at desc,id desc `+page.Window("")+`)
   from scoped where bucket=$2`, apps, group).Scan(&page.Total, &ids)
		totals = map[string]int{group: page.Total}
	} else {
		err = tx.QueryRow(ctx, base+`, groups as (select bucket,max(released_at) last_at,count(*) n from scoped group by bucket),
   wanted as (select * from groups order by bucket='none',last_at desc,bucket `+page.Window("")+`),
   ranked as (select id,row_number() over(partition by bucket order by released_at desc,id desc) rn from scoped join wanted using(bucket))
   select count(*),array(select id::text from ranked where rn<=10),
   (select jsonb_object_agg(bucket,n) from wanted) from groups`, apps).Scan(&page.Total, &ids, &totals)
	}
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []ChangeGroup{}, nil
	}
	releases, err := LoadReleases(ctx, tx, "r.id=any($1::uuid[]) order by r.released_at desc,r.id desc", ids)
	if err != nil {
		return nil, err
	}
	groups := groupByChange(releases)
	for i, g := range groups {
		key := "none"
		if g.Change != nil {
			key = g.Change.ID
		}
		groups[i].Total = totals[key]
	}
	return groups, nil
}

func groupByChange(rels []ReleaseView) []ChangeGroup {
	idx := map[string]int{}
	out := []ChangeGroup{}
	for _, r := range rels {
		k := ""
		if r.Change != nil {
			k = r.Change.ID
		}
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, ChangeGroup{Change: r.Change, Last: r.At})
		}
		out[i].Releases = append(out[i].Releases, r)
	}
	// I rilasci senza change vanno in fondo.
	sort.SliceStable(out, func(a, b int) bool {
		if (out[a].Change == nil) != (out[b].Change == nil) {
			return out[b].Change == nil
		}
		return out[a].Last.After(out[b].Last)
	})
	return out
}

func envsOf(ctx context.Context, tx pgx.Tx, svcIDs []string) ([]EnvView, error) {
	rows, err := vulnsql.New(tx).ServiceEnvironments(ctx, svcIDs)
	if err != nil {
		return nil, err
	}
	out := make([]EnvView, len(rows))
	for i, r := range rows {
		out[i] = EnvView{ID: r.ID, Name: r.Name, Production: r.IsProduction, Ordinal: r.Ordinal}
	}
	return out, nil
}

// ServiceRows carica i servizi con lo stato di oggi, gli ambienti, le CVE e i runtime.
func (s *Service) ServiceRows(ctx context.Context, tx pgx.Tx, where string, st core.Settings, args ...any) ([]ServiceRow, error) {
	list, err := loadServiceList(ctx, tx, where, args)
	if err != nil || len(list) == 0 {
		return list, err
	}
	// Il caricamento è testuale e non si tocca: i servizi di un'applicazione riservata nascosta a
	// chi legge si tolgono qui, e con loro tutto ciò che si ricava dal loro identificativo.
	ids := make([]string, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	hidden, err := core.HiddenServices(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	if len(hidden) > 0 {
		list = slices.DeleteFunc(list, func(r ServiceRow) bool { return hidden[r.ID] })
		if len(list) == 0 {
			return list, nil
		}
	}
	now := s.NowUTC()
	ids = make([]string, len(list))
	byID := map[string]*ServiceRow{}
	for i := range list {
		ids[i] = list[i].ID
		byID[list[i].ID] = &list[i]
	}
	states, err := StatesAt(ctx, tx, ids, now.Add(time.Minute), true)
	if err != nil {
		return nil, err
	}
	relIDs, verSvc, verVer := applyServiceStates(states, byID, st, now)
	if len(relIDs) > 0 {
		rels, err := LoadReleases(ctx, tx, "r.id = any($1)", relIDs)
		if err != nil {
			return nil, err
		}
		for i := range rels {
			byID[rels[i].ServiceID].Release = &rels[i]
		}
	}
	// CVE al rilascio: dichiarate dal rilascio, altrimenti il primo report della versione.
	first, err := CveCounts(ctx, tx, verSvc, verVer, now.Add(time.Minute), true, allStages)
	if err != nil {
		return nil, err
	}
	setCVEAtRelease(list, byID, first)
	rts, err := Runtimes(ctx, tx, verSvc, verVer, st, now)
	if err != nil {
		return nil, err
	}
	for id, v := range rts {
		byID[id].Runtimes = v
	}
	if err := fillEnvCells(ctx, tx, ids, byID); err != nil {
		return nil, err
	}
	return list, nil
}

func loadServiceList(ctx context.Context, tx pgx.Tx, where string, args []any) ([]ServiceRow, error) {
	// SQL testuale: la condizione sui servizi arriva dal chiamante e le colonne si leggono nella stessa riga di ServiceRow.
	rows, err := tx.Query(ctx, `select s.id::text, s.name, s.repository, s.provider, s.url, s.application_element_id::text,
		e.ref, e.title, s.first_seen_at is not null, s.first_seen_at, s.last_seen_at,
		(select count(*) from releases r where r.service_id = s.id)
		from services s left join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where `+where+` order by (s.first_seen_at is null), s.name`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ServiceRow, error) {
		var x ServiceRow
		err := r.Scan(&x.ID, &x.Name, &x.Repository, &x.Provider, &x.URL, &x.ApplicationID, &x.ApplicationKey, &x.Application,
			&x.OnPipeline, &x.FirstSeen, &x.LastSeen, &x.Releases)
		x.Envs, x.Runtimes = map[string]EnvCell{}, []RuntimeView{}
		return x, err
	})
}

// applyServiceStates copia lo stato di oggi nelle righe e restituisce i rilasci in
// produzione e le coppie servizio-versione da cercare.
func applyServiceStates(states map[string]*state, byID map[string]*ServiceRow, st core.Settings, now time.Time) (relIDs, verSvc, verVer []string) {
	for id, x := range states {
		r := byID[id]
		r.ProdVersion, r.ProdSince, r.CVEToday = x.ProdVersion, x.ProdSince, x.CVE
		if x.LastProdRelease != nil {
			d := int(now.Sub(*x.LastProdRelease).Hours() / 24)
			r.DaysSinceRelease = &d
			r.Stale = Stale(x, now, st.StaleDays)
		}
		if x.ReleaseID != "" {
			relIDs = append(relIDs, x.ReleaseID)
		}
		if x.ProdVersion != "" {
			verSvc, verVer = append(verSvc, id), append(verVer, x.ProdVersion)
		}
	}
	return relIDs, verSvc, verVer
}

func setCVEAtRelease(list []ServiceRow, byID map[string]*ServiceRow, first map[string]*CVECounts) {
	for _, r := range list {
		x := byID[r.ID]
		if x.Release != nil && x.Release.CVEsDeclared != nil {
			d := x.Release.CVEsDeclared
			x.CVEAtRelease = &CVECounts{Critical: d.Critical, High: d.High, Medium: d.Medium, Low: d.Low,
				FixableCritical: d.FixableCritical, FixableHigh: d.FixableHigh, Declared: true}
		} else if c := first[r.ID]; c != nil {
			x.CVEAtRelease = c
		}
	}
}

// fillEnvCells riempie gli ambienti: l'ultima versione riuscita e l'ultimo tentativo per
// servizio e ambiente.
func fillEnvCells(ctx context.Context, tx pgx.Tx, ids []string, byID map[string]*ServiceRow) error {
	cells, err := vulnsql.New(tx).ServiceEnvironmentCells(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range cells {
		c := EnvCell{LastStatus: x.Status, LastAt: x.LastAt}
		if x.Version != nil {
			c.Version, c.At = *x.Version, *x.OkAt
		}
		byID[x.ServiceID].Envs[x.Name] = c
	}
	return nil
}

// Kpis: CVE critiche in produzione, servizi con controlli bloccanti falliti o in eccezione,
// servizi non rilasciati da più di N giorni; oggi e sette giorni fa.
func (s *Service) Kpis(ctx context.Context, tx pgx.Tx, ids []string, rows []ServiceRow, st core.Settings) (KPIs, error) {
	k := KPIs{StaleDays: st.StaleDays, Services: len(rows)}
	for _, r := range rows {
		if r.OnPipeline {
			k.OnPipeline++
		}
		if r.CVEToday != nil {
			k.CriticalCVEs.Now += r.CVEToday.Critical
		} else if r.ProdVersion != "" {
			k.Unscanned++
		}
		if r.Release != nil && Blocking(r.Release.Checks) {
			k.BlockingChecks.Now++
		}
		if r.Release != nil && len(r.Release.Checks) == 0 {
			k.NoChecks++
		}
		if r.Stale {
			k.Stale.Now++
		}
	}
	week := s.NowUTC().AddDate(0, 0, -7)
	past, err := StatesAt(ctx, tx, ids, week, false)
	if err != nil {
		return k, err
	}
	for _, x := range past {
		if x.CVE != nil {
			k.CriticalCVEs.WeekAgo += x.CVE.Critical
		}
		if Blocking(x.Checks) {
			k.BlockingChecks.WeekAgo++
		}
		if Stale(x, week, st.StaleDays) {
			k.Stale.WeekAgo++
		}
	}
	return k, nil
}

// ---------------------------------------------------------------------------
// Storico di un servizio

// ServiceView è un servizio con il suo storico dei rilasci.
type ServiceView struct {
	Page *core.HistoryPage `json:"page,omitempty"`
	ServiceRow
	Declared *string       `json:"declared_application"`
	Mapping  *string       `json:"mapping_source"`
	History  []ReleaseView `json:"history"`
}

// ServiceView legge un servizio con la sua mappatura sull'applicazione, senza lo storico dei
// rilasci; ErrNotFound se non esiste. Non controlla i permessi: lo fa chi chiama.
func (s *Service) ServiceView(ctx context.Context, tx pgx.Tx, id string) (*ServiceView, error) {
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := s.ServiceRows(ctx, tx, "s.id::text = $1", st, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.ErrNotFound
	}
	v := &ServiceView{ServiceRow: rows[0]}
	mapping, err := vulnsql.New(tx).ServiceMapping(ctx, rows[0].ID)
	if err != nil {
		return nil, err
	}
	v.Declared, v.Mapping = mapping.DeclaredApplication, mapping.MappingSource
	return v, nil
}

// ServiceHistory: il servizio e i suoi rilasci, dal più recente.
func (s *Service) ServiceHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, page *core.HistoryPage) (*ServiceView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	v, err := s.ServiceView(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	v.Page = page
	if err = page.Count(ctx, tx, "from releases where service_id=$1", v.ID); err != nil {
		return nil, err
	}
	if v.History, err = LoadReleases(ctx, tx, "r.service_id = $1 order by r.released_at desc,r.id desc"+page.Window(" limit 200"), v.ID); err != nil {
		return nil, err
	}
	return v, nil
}
