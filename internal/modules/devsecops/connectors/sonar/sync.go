package sonar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
)

// Sincronizzazione: stesso schema degli altri connettori. Il job in-process (Run) è il
// meccanismo principale; «Sincronizza adesso» avvia la stessa procedura.
//
//   - Prima l'elenco dei progetti (nuovi, scomparsi, proposte di associazione).
//   - Poi, per ogni progetto associato a un'applicazione: rami (nome del principale e data
//     dell'ultima analisi), quality gate con le condizioni, metriche principali. Una riga per
//     progetto in code_quality, sovrascritta a ogni lettura: lo storico resta in Sonar.
//   - Un errore su un progetto (403, 404) non ferma gli altri; token rifiutato, rete o limite
//     di velocità fermano la lettura.
//   - Una sola sincronizzazione per integrazione alla volta (lease nel database).

// Stats sono i numeri di una sincronizzazione.
type Stats struct {
	Visible    int      `json:"visible"`     // progetti visibili (o indicati per chiave)
	NewUnits   int      `json:"new_units"`   // progetti nuovi
	Confirmed  int      `json:"confirmed"`   // progetti associati da leggere
	Read       int      `json:"read"`        // progetti letti
	Failing    int      `json:"failing"`     // con il quality gate fallito
	NoAnalysis int      `json:"no_analysis"` // mai analizzati o senza gate
	Requests   int      `json:"requests"`
	DurationMS int64    `json:"duration_ms"`
	Errors     []string `json:"errors,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

func (st *Stats) warn(msg string) {
	if len(st.Warnings) < 30 && !slices.Contains(st.Warnings, msg) {
		st.Warnings = append(st.Warnings, msg)
	}
}

func (st *Stats) fail(msg string) {
	if len(st.Errors) < 30 {
		st.Errors = append(st.Errors, msg)
	}
}

// Run è una sincronizzazione nello storico.
type Run struct {
	ID         string     `json:"id"`
	Trigger    string     `json:"trigger"`
	Scope      string     `json:"scope"`
	Status     string     `json:"status"`
	Stats      Stats      `json:"stats"`
	Error      *string    `json:"error"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type claim struct {
	runID, tenantID, integrationID, trigger string
}

const leaseMinutes = 15

func (s *Service) claim(ctx context.Context, tenantID, integrationID, trigger string) (*claim, error) {
	c := &claim{runID: db.NewID(), tenantID: tenantID, integrationID: integrationID, trigger: trigger}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var active bool
		err := tx.QueryRow(ctx, "select active from integrations where id = $1 and kind = 'sonar'", integrationID).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return &Error{Status: 409, Code: "integration.inactive", Msg: "integrazione disattivata: riattivala per sincronizzare"}
		}
		tag, err := tx.Exec(ctx, `insert into connector_sync_state (tenant_id, integration_id, lease_until, last_started_at, last_status)
			values (app_tenant(), $1, now() + make_interval(mins => $2), now(), 'running')
			on conflict (tenant_id, integration_id) do update set lease_until = excluded.lease_until, last_started_at = now(), last_status = 'running'
			where connector_sync_state.lease_until is null or connector_sync_state.lease_until < now()`, integrationID, leaseMinutes)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBusy
		}
		_, err = tx.Exec(ctx, `insert into connector_sync_runs (tenant_id, id, integration_id, trigger, scope, status)
			values (app_tenant(), $1, $2, $3, 'progetti associati', 'running')`, c.runID, integrationID, trigger)
		return err
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// SyncNow avvia una sincronizzazione in background e restituisce l'id dell'esecuzione.
func (s *Service) SyncNow(ctx context.Context, a Actor, integrationID string) (string, error) {
	if !validID(integrationID) {
		return "", ErrNotFound
	}
	c, err := s.claim(ctx, a.TenantID, integrationID, "manual")
	if err != nil {
		return "", err
	}
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.sonar.sync", "integration", integrationID, map[string]any{"run": c.runID})
	}); err != nil {
		return "", err
	}
	s.background(c)
	return c.runID, nil
}

// SyncWait esegue subito una sincronizzazione e aspetta la fine (test e strumenti).
func (s *Service) SyncWait(ctx context.Context, tenantID, integrationID string) error {
	c, err := s.claim(ctx, tenantID, integrationID, "manual")
	if err != nil {
		return err
	}
	s.execute(ctx, c)
	return nil
}

func (s *Service) background(c *claim) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*leaseMinutes*time.Minute)
		defer cancel()
		s.execute(ctx, c)
	}()
}

// Run esegue le sincronizzazioni dovute a intervalli regolari, finché ctx non è chiuso.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.WaitIdle()
			return
		case <-t.C:
			if n, err := telemetry.Run(ctx, "sonar_sync", s.RunDue); err != nil {
				s.o.Log.Warn("connettore Sonar", "error", err)
			} else if n > 0 {
				s.o.Log.Debug("connettore Sonar: sincronizzazioni eseguite", "count", n)
			}
		}
	}
}

// RunDue esegue, una dopo l'altra, le sincronizzazioni dovute di tutti i tenant.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	rows, err := s.o.DB.Owner.Query(ctx, `
		select i.tenant_id::text, i.id::text from integrations i
		left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
		where i.kind = 'sonar' and i.active
		  and (st.next_run_at is null or st.next_run_at <= now())
		  and (st.lease_until is null or st.lease_until < now())
		order by st.next_run_at nulls first limit 20`)
	if err != nil {
		return 0, err
	}
	type due struct{ tenant, id string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var d due
		err := r.Scan(&d.tenant, &d.id)
		return d, err
	})
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, d := range list {
		if ctx.Err() != nil {
			break
		}
		c, err := s.claim(ctx, d.tenant, d.id, "schedule")
		if errors.Is(err, ErrBusy) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		s.execute(ctx, c)
		n++
	}
	return n, errors.Join(errs...)
}

type target struct {
	id, key string
}

func (s *Service) execute(ctx context.Context, c *claim) {
	start := s.o.Now()
	st := Stats{}
	status := "ok"
	var errMsg string
	var rateReset time.Time

	func() {
		var it *Integration
		var sec secrets
		err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			var err error
			it, sec, err = s.load(ctx, tx, c.integrationID)
			return err
		})
		if err != nil {
			status, errMsg = "error", err.Error()
			return
		}
		cl, err := s.client(it.Config, sec)
		if err != nil {
			status, errMsg = "error", "configurazione: "+err.Error()
			return
		}
		defer func() { st.Requests = cl.Requests() }()
		stop := func(err error) bool {
			if reset, ok := sonarapi.IsRateLimited(err); ok {
				status, errMsg, rateReset = "rate_limited", err.Error(), reset
				return true
			}
			if code := sonarapi.StatusOf(err); code == 401 || code == 0 {
				status, errMsg = "error", err.Error() // token, rete o organizzazione: inutile continuare
				return true
			}
			return false
		}
		res, err := s.discover(ctx, c.tenantID, it, cl)
		if err != nil {
			if stop(err) {
				return
			}
			status, errMsg = "error", "elenco dei progetti: "+err.Error()
			return
		}
		st.Visible, st.NewUnits = res.Found, res.New
		var targets []target
		if err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select id::text, external_id from connector_repositories
				where integration_id = $1 and mapping_status = 'confirmed' and missing_since is null order by external_id`, c.integrationID)
			if err != nil {
				return err
			}
			targets, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
				var t target
				err := r.Scan(&t.id, &t.key)
				return t, err
			})
			return err
		}); err != nil {
			status, errMsg = "error", err.Error()
			return
		}
		st.Confirmed = len(targets)
		if len(targets) == 0 && res.Found > 0 {
			st.warn("nessun progetto associato a un'applicazione: conferma le proposte nella scheda «Progetti» per leggere i quality gate")
		}
		for _, t := range targets {
			if ctx.Err() != nil {
				status, errMsg = "error", "sincronizzazione interrotta: "+ctx.Err().Error()
				return
			}
			q, err := s.readProject(ctx, cl, it.Config, t.key)
			if err != nil {
				_ = s.o.DB.InTenant(context.WithoutCancel(ctx), c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
					_, err2 := tx.Exec(ctx, "update connector_repositories set last_error = $2, updated_at = now() where id = $1", t.id, clip.Runes(err.Error(), 1000))
					return err2
				})
				if stop(err) {
					return
				}
				st.fail(t.key + ": " + err.Error())
				continue
			}
			if err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
				return saveQuality(ctx, tx, it.ID, t.id, q)
			}); err != nil {
				st.fail(t.key + ": " + err.Error())
				continue
			}
			st.Read++
			switch q.gate {
			case "error":
				st.Failing++
			case "none":
				st.NoAnalysis++
			}
		}
	}()

	if status == "ok" && len(st.Errors) > 0 {
		status = "partial"
		errMsg = st.Errors[0]
	}
	st.DurationMS = s.o.Now().Sub(start).Milliseconds()
	s.finish(context.WithoutCancel(ctx), c, st, status, errMsg, rateReset)
}

// reading è la lettura di un progetto.
type reading struct {
	key, branch, gate, url string
	conditions             []sonarapi.Condition
	measures               map[string]string
	analysis               *time.Time
}

func (s *Service) readProject(ctx context.Context, cl *sonarapi.Client, c Config, key string) (*reading, error) {
	r := &reading{key: key, branch: c.Branch}
	branches, err := cl.Branches(ctx, key)
	switch {
	case err == nil:
		for _, b := range branches {
			if (c.Branch == "" && b.Main) || (c.Branch != "" && b.Name == c.Branch) {
				r.analysis = b.Analysis
			}
		}
		if c.Branch != "" && !slices.ContainsFunc(branches, func(b sonarapi.Branch) bool { return b.Name == c.Branch }) {
			return nil, &sonarapi.Error{Status: 404, Msg: fmt.Sprintf("il ramo «%s» non è analizzato in Sonar", c.Branch)}
		}
	case sonarapi.StatusOf(err) == 401 || sonarapi.StatusOf(err) == 403 || sonarapi.StatusOf(err) == 0:
		return nil, err
	default:
		// Versioni senza i rami nella Web API: la data dell'ultima analisi del progetto.
		if c.Branch != "" {
			return nil, err
		}
		if r.analysis, err = cl.LastAnalysis(ctx, key); err != nil {
			return nil, err
		}
	}
	g, err := cl.QualityGate(ctx, key, c.Branch)
	if err != nil {
		return nil, err
	}
	r.gate = strings.ToLower(g.Status)
	switch r.gate {
	case "ok", "warn", "error", "none":
	default:
		r.gate = "none"
	}
	r.conditions = g.Conditions
	if r.measures, err = cl.Measures(ctx, key, c.Branch); err != nil {
		return nil, err
	}
	r.url = sonarapi.DashboardURL(c.BaseURL, key, c.Branch)
	return r, nil
}

func intOf(m map[string]string, k string) *int {
	v, ok := m[k]
	if !ok {
		return nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 {
		return nil
	}
	n := int(f)
	return &n
}

func pctOf(m map[string]string, k string) *float64 {
	v, ok := m[k]
	if !ok {
		return nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 100 {
		return nil
	}
	return &f
}

func ratingOf(m map[string]string, k string) any {
	return sqlval.Nullable(sonarapi.Rating(m[k]))
}

func saveQuality(ctx context.Context, tx pgx.Tx, integrationID, repoID string, q *reading) error {
	conds, _ := json.Marshal(q.conditions)
	m := q.measures
	if _, err := tx.Exec(ctx, `
		insert into code_quality (tenant_id, repository_id, integration_id, project_key, branch, gate_status, conditions,
		  bugs, vulnerabilities, hotspots, code_smells, coverage, duplications,
		  reliability_rating, security_rating, maintainability_rating, security_review_rating, lines_of_code, analysis_at, url, read_at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, now())
		on conflict (tenant_id, repository_id) do update set integration_id = excluded.integration_id, project_key = excluded.project_key,
		  branch = excluded.branch, gate_status = excluded.gate_status, conditions = excluded.conditions, bugs = excluded.bugs,
		  vulnerabilities = excluded.vulnerabilities, hotspots = excluded.hotspots, code_smells = excluded.code_smells,
		  coverage = excluded.coverage, duplications = excluded.duplications, reliability_rating = excluded.reliability_rating,
		  security_rating = excluded.security_rating, maintainability_rating = excluded.maintainability_rating,
		  security_review_rating = excluded.security_review_rating, lines_of_code = excluded.lines_of_code,
		  analysis_at = excluded.analysis_at, url = excluded.url, read_at = now()`,
		repoID, integrationID, clip.Runes(q.key, 400), clip.Runes(q.branch, 255), q.gate, conds,
		intOf(m, "bugs"), intOf(m, "vulnerabilities"), intOf(m, "security_hotspots"), intOf(m, "code_smells"),
		pctOf(m, "coverage"), pctOf(m, "duplicated_lines_density"),
		ratingOf(m, "reliability_rating"), ratingOf(m, "security_rating"), ratingOf(m, "sqale_rating"), ratingOf(m, "security_review_rating"),
		intOf(m, "ncloc"), q.analysis, clip.Runes(q.url, 1000)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "update connector_repositories set last_synced_at = now(), last_error = null, updated_at = now() where id = $1", repoID)
	return err
}

func (s *Service) finish(ctx context.Context, c *claim, st Stats, status, errMsg string, reset time.Time) {
	statsJSON, _ := json.Marshal(st)
	var errp *string
	if errMsg != "" {
		e := clip.Runes(errMsg, 2000)
		errp = &e
	}
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var interval int
		if err := tx.QueryRow(ctx, "select coalesce((config->>'interval_minutes')::int, 60) from integrations where id = $1", c.integrationID).Scan(&interval); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // integrazione cancellata durante la sincronizzazione
			}
			return err
		}
		next := s.o.Now().Add(time.Duration(interval) * time.Minute)
		if !reset.IsZero() && reset.Add(time.Minute).After(next) {
			next = reset.Add(time.Minute)
		}
		if _, err := tx.Exec(ctx, `update connector_sync_state set lease_until = null, last_finished_at = now(), last_status = $2, last_error = $3,
			next_run_at = $4 where integration_id = $1`, c.integrationID, status, errp, next); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update connector_sync_runs set status = $2, stats = $3, error = $4, finished_at = now() where id = $1`,
			c.runID, status, statsJSON, errp); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `delete from connector_sync_runs where integration_id = $1 and id not in (
			select id from connector_sync_runs where integration_id = $1 order by started_at desc limit 50)`, c.integrationID)
		return err
	})
	if err != nil {
		s.o.Log.Warn("connettore Sonar: esito della sincronizzazione non salvato", "integration", c.integrationID, "error", err)
	}
}

// Runs elenca le ultime sincronizzazioni di un'integrazione.
func (s *Service) Runs(ctx context.Context, tenantID, integrationID string) ([]Run, error) {
	out := []Run{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id, trigger, scope, status, stats, error, started_at, finished_at from connector_sync_runs
			where integration_id = $1 order by started_at desc limit 30`, integrationID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Run, error) {
			var run Run
			var stats []byte
			err := r.Scan(&run.ID, &run.Trigger, &run.Scope, &run.Status, &stats, &run.Error, &run.StartedAt, &run.FinishedAt)
			_ = json.Unmarshal(stats, &run.Stats)
			return run, err
		})
		return err
	})
	if out == nil {
		out = []Run{}
	}
	return out, err
}
