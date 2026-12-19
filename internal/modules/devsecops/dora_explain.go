package devsecops

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
)

// Spiegazione delle metriche di consegna: per il periodo dei numeri grandi (l'ultimo concluso)
// che cosa è entrato in ogni metrica, da dove arriva e, se il numero manca, che cosa serve. Si
// ricalcola dal dato grezzo con le stesse regole dei punti (loadDora, analyze, calcValues): i
// numeri della pagina non cambiano. In più, come informazione secondaria, i deploy riusciti per
// ambiente nel periodo: le quattro chiavi restano sulla produzione.

// ExplainCount è un conteggio con il suo nome (servizio, fonte, motivo).
type ExplainCount struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// MetricExplain spiega una metrica.
//
//   - deploy_frequency: Counted i deploy riusciti in produzione, Total i tentativi; Sources per
//     provenienza (release: rilasci dichiarati dalla pipeline; pipeline, gitops, manual: deploy).
//   - lead_time_days: Counted i deploy riusciti con un inizio, Total i deploy riusciti; Sources
//     per inizio (commit, check_run, change, request).
//   - change_failure_rate: Counted i deploy falliti, Total i tentativi; Sources per motivo
//     (status, incident, rollback, hotfix, linked).
//   - mttr_hours: Counted gli incidenti risolti, Total gli incidenti nati nel periodo; Sources
//     per provenienza (regia, connector); Services per applicazione toccata.
//
// Missing dice cosa manca quando il numero è vuoto o parziale: no_production_env,
// no_production_deploys, no_lead_start, some_without_start, no_incidents, open_incidents.
type MetricExplain struct {
	Key      string         `json:"key"`
	Counted  int            `json:"counted"`
	Total    int            `json:"total"`
	Sources  []ExplainCount `json:"sources"`
	Services []ExplainCount `json:"services"`
	Missing  string         `json:"missing,omitempty"`
}

// EnvDeploys sono i deploy riusciti in un ambiente nel periodo.
type EnvDeploys struct {
	Name       string `json:"name"`
	Production bool   `json:"production"`
	Deploys    int    `json:"deploys"`
	Services   int    `json:"services"`
}

// DoraExplain è la spiegazione dei numeri di un soggetto in un periodo.
type DoraExplain struct {
	Start              time.Time       `json:"start"`
	End                time.Time       `json:"end"`
	Metrics            []MetricExplain `json:"metrics"`
	Environments       []EnvDeploys    `json:"environments"`
	LeadTimeStart      string          `json:"lead_time_start"`
	FailureWindowHours int             `json:"failure_window_hours"`
	HotfixWords        []string        `json:"hotfix_words"`
}

// maxExplainServices: oltre, i servizi si tagliano (i più frequenti restano).
const maxExplainServices = 30

type counter struct {
	order []string
	names map[string]string
	n     map[string]int
}

func newCounter() *counter { return &counter{names: map[string]string{}, n: map[string]int{}} }

func (c *counter) add(key, name string) {
	if _, ok := c.n[key]; !ok {
		c.order = append(c.order, key)
		c.names[key] = name
	}
	c.n[key]++
}

// list: i conteggi dal più grande, a parità per nome.
func (c *counter) list(limit int) []ExplainCount {
	out := make([]ExplainCount, 0, len(c.order))
	for _, k := range c.order {
		out = append(out, ExplainCount{Key: k, Name: c.names[k], Count: c.n[k]})
	}
	slices.SortStableFunc(out, func(a, b ExplainCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// explainValues spiega le quattro metriche sugli eventi di un soggetto in [start, end).
func explainValues(ev *events, start, end time.Time, hasProdEnv bool) []MetricExplain {
	in := func(t time.Time) bool { return !t.Before(start) && t.Before(end) }
	freq := MetricExplain{Key: MetricFrequency}
	lead := MetricExplain{Key: MetricLeadTime}
	fail := MetricExplain{Key: MetricFailure}
	rest := MetricExplain{Key: MetricRestore}
	fSrc, fSvc, lSrc, lSvc, xSrc, xSvc, rSrc, rApp := newCounter(), newCounter(), newCounter(), newCounter(), newCounter(), newCounter(), newCounter(), newCounter()
	for _, y := range ev.deploys {
		if !in(y.At) {
			continue
		}
		freq.Total++
		fail.Total++
		if y.Failed {
			fail.Counted++
			xSvc.add(y.ServiceID, y.Service)
			for _, r := range y.Reasons {
				xSrc.add(r.Kind, r.Kind)
			}
		}
		if y.Status != "succeeded" {
			continue
		}
		freq.Counted++
		src := y.source
		if src == "" {
			src = "pipeline"
		}
		fSrc.add(src, src)
		fSvc.add(y.ServiceID, y.Service)
		lead.Total++
		if y.LeadDays != nil {
			lead.Counted++
			lSrc.add(y.LeadSource, y.LeadSource)
			lSvc.add(y.ServiceID, y.Service)
		}
	}
	for _, i := range ev.incidents {
		if !in(i.DetectedAt) {
			continue
		}
		rest.Total++
		src := "regia"
		if i.Source != "" {
			src = "connector"
		}
		if i.Hours == nil {
			continue
		}
		rest.Counted++
		rSrc.add(src, src)
		for _, a := range i.Apps {
			rApp.add(a, a)
		}
	}
	freq.Sources, freq.Services = fSrc.list(0), fSvc.list(maxExplainServices)
	lead.Sources, lead.Services = lSrc.list(0), lSvc.list(maxExplainServices)
	fail.Sources, fail.Services = xSrc.list(0), xSvc.list(maxExplainServices)
	rest.Sources, rest.Services = rSrc.list(0), rApp.list(maxExplainServices)
	switch {
	case !hasProdEnv:
		freq.Missing, lead.Missing, fail.Missing = "no_production_env", "no_production_env", "no_production_env"
	case freq.Total == 0:
		freq.Missing, lead.Missing, fail.Missing = "no_production_deploys", "no_production_deploys", "no_production_deploys"
	}
	if lead.Missing == "" {
		switch {
		case lead.Total > 0 && lead.Counted == 0:
			lead.Missing = "no_lead_start"
		case lead.Counted < lead.Total:
			lead.Missing = "some_without_start"
		case lead.Total == 0:
			lead.Missing = "no_production_deploys"
		}
	}
	switch {
	case rest.Total == 0:
		rest.Missing = "no_incidents"
	case rest.Counted == 0:
		rest.Missing = "open_incidents"
	}
	return []MetricExplain{freq, lead, fail, rest}
}

// DoraExplainOf spiega i numeri del periodo concluso più recente di un soggetto (lo stesso del
// cruscotto) e conta i deploy riusciti per ambiente.
func (s *Service) DoraExplainOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, period, scope, ref string) (*DoraExplain, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	if !validPeriod(period) || !validScope(scope) {
		return nil, engine.InvalidCode("validation.devsecops.dora_period_invalid", "period", "periodo o ambito non validi")
	}
	tenant, err := s.tenantID(ctx, tx)
	if err != nil {
		return nil, err
	}
	subject, err := resolveSubject(ctx, tx, scope, ref, tenant)
	if err != nil {
		return nil, err
	}
	st, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	end := bucketStart(s.now(), period)
	start := prevBucket(end, period)
	win := time.Duration(st.FailureWindowHours) * time.Hour
	data, err := loadDora(ctx, tx, start.Add(-90*24*time.Hour), end.Add(win), "")
	if err != nil {
		return nil, err
	}
	data.analyze(st)
	ev := data.bySubject(tenant)[Subject{scope, subject}]
	if ev == nil {
		ev = &events{}
	}
	var hasProd bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from environments where is_production)`).Scan(&hasProd); err != nil {
		return nil, err
	}
	out := &DoraExplain{Start: start, End: end, LeadTimeStart: st.LeadTimeStart, FailureWindowHours: st.FailureWindowHours, HotfixWords: st.HotfixWords,
		Metrics: explainValues(ev, start, end, hasProd)}
	if out.HotfixWords == nil {
		out.HotfixWords = []string{}
	}
	if out.Environments, err = envDeploys(ctx, tx, scope, subject, start, end); err != nil {
		return nil, err
	}
	return out, nil
}

// envDeploys conta i deploy riusciti per ambiente in [start, end) per i servizi del soggetto.
// Come per la produzione, il deploy di un connettore della stessa versione di un rilascio (entro
// 12 ore, nello stesso ambiente) si conta una volta sola.
func envDeploys(ctx context.Context, tx pgx.Tx, scope, subject string, start, end time.Time) ([]EnvDeploys, error) {
	app := "coalesce(d.application_element_id, sv.application_element_id)"
	cond := "true"
	switch scope {
	case ScopeService:
		cond = "d.service_id::text = $3"
	case ScopeApplication:
		cond = app + "::text = $3"
	case ScopeTeam:
		cond = app + " in (select a.element_id from ext_application a where a.owner_team_id::text = $3)"
	case ScopeAsset:
		cond = app + ` in (select r.target_id from relations r
			join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('` + architecture.RelComposedOf + `', '` + architecture.RelUses + `')
			where r.source_id::text = $3)`
	}
	args := []any{start, end}
	if scope != ScopeTenant {
		args = append(args, subject)
	}
	rows, err := tx.Query(ctx, `select e.name, e.is_production, count(*)::int, count(distinct d.service_id)::int
		from deployments d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		join application_release_services sv on sv.tenant_id = d.tenant_id and sv.id = d.service_id
		where d.service_id is not null and d.status = 'succeeded' and d.started_at >= $1 and d.started_at < $2 and `+cond+`
		  and not (coalesce(d.source, '') <> 'release' and d.release_id is null and exists (
		    select 1 from deployments r where r.tenant_id = d.tenant_id and r.service_id = d.service_id and r.environment_id = d.environment_id
		      and r.source = 'release' and lower(r.version) = lower(d.version) and abs(extract(epoch from r.started_at - d.started_at)) <= 43200))
		group by e.id, e.name, e.is_production, e.ordinal
		order by e.ordinal, e.name`, args...)
	if err != nil {
		return nil, err
	}
	out := []EnvDeploys{}
	var x EnvDeploys
	_, err = pgx.ForEachRow(rows, []any{&x.Name, &x.Production, &x.Deploys, &x.Services}, func() error {
		out = append(out, x)
		return nil
	})
	return out, err
}
