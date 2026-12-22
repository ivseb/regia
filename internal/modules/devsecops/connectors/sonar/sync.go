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

	"regia/internal/modules/devsecops/connectors/sonar/internal/sonarsql"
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
		q := sonarsql.New(tx)
		active, err := q.IntegrationActive(ctx, integrationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return &Error{Status: 409, Code: "integration.inactive", Msg: "integrazione disattivata: riattivala per sincronizzare"}
		}
		claimed, err := q.ClaimSync(ctx, sonarsql.ClaimSyncParams{IntegrationID: integrationID, Minutes: leaseMinutes})
		if err != nil {
			return err
		}
		if claimed == 0 {
			return ErrBusy
		}
		return q.InsertSyncRun(ctx, sonarsql.InsertSyncRunParams{ID: c.runID, IntegrationID: integrationID, Trigger: trigger})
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
		return audited(ctx, tx, a, "devsecops.sonar.sync", "integration", integrationID, struct {
			Run string `json:"run"`
		}{c.runID})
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
	list, err := sonarsql.New(s.o.DB.Owner).DueIntegrations(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, d := range list {
		if ctx.Err() != nil {
			break
		}
		c, err := s.claim(ctx, d.TenantID, d.ID, "schedule")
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

// execState raccoglie l'esito di una sincronizzazione mentre i passi la portano avanti.
type execState struct {
	st        Stats
	status    string
	errMsg    string
	rateReset time.Time
}

// stop registra l'errore e dice se è tale da fermare il ciclo sui progetti.
func (ex *execState) stop(err error) bool {
	if reset, ok := sonarapi.IsRateLimited(err); ok {
		ex.status, ex.errMsg, ex.rateReset = "rate_limited", err.Error(), reset
		return true
	}
	if code := sonarapi.StatusOf(err); code == 401 || code == 0 {
		ex.status, ex.errMsg = "error", err.Error() // token, rete o organizzazione: inutile continuare
		return true
	}
	return false
}

func (s *Service) execute(ctx context.Context, c *claim) {
	start := s.o.Now()
	ex := &execState{status: "ok"}

	s.syncClaimed(ctx, c, ex)

	if ex.status == "ok" && len(ex.st.Errors) > 0 {
		ex.status = "partial"
		ex.errMsg = ex.st.Errors[0]
	}
	ex.st.DurationMS = s.o.Now().Sub(start).Milliseconds()
	s.finish(context.WithoutCancel(ctx), c, ex.st, ex.status, ex.errMsg, ex.rateReset)
}

// syncClaimed esegue la lettura vera e propria; il defer che salva il numero di richieste
// scatta qui, prima che execute chiuda il resoconto.
func (s *Service) syncClaimed(ctx context.Context, c *claim, ex *execState) {
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, c.integrationID)
		return err
	})
	if err != nil {
		ex.status, ex.errMsg = "error", err.Error()
		return
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		ex.status, ex.errMsg = "error", "configurazione: "+err.Error()
		return
	}
	defer func() { ex.st.Requests = cl.Requests() }()
	res, err := s.discover(ctx, c.tenantID, it, cl)
	if err != nil {
		if ex.stop(err) {
			return
		}
		ex.status, ex.errMsg = "error", "elenco dei progetti: "+err.Error()
		return
	}
	ex.st.Visible, ex.st.NewUnits = res.Found, res.New
	targets, err := s.confirmedTargets(ctx, c)
	if err != nil {
		ex.status, ex.errMsg = "error", err.Error()
		return
	}
	ex.st.Confirmed = len(targets)
	if len(targets) == 0 && res.Found > 0 {
		ex.st.warn("nessun progetto associato a un'applicazione: conferma le proposte nella scheda «Progetti» per leggere i quality gate")
	}
	for _, t := range targets {
		if ctx.Err() != nil {
			ex.status, ex.errMsg = "error", "sincronizzazione interrotta: "+ctx.Err().Error()
			return
		}
		if s.readOneTarget(ctx, c, ex, it, cl, t) {
			return
		}
	}
}

// confirmedTargets elenca i progetti confermati, cioè associati a un'applicazione.
func (s *Service) confirmedTargets(ctx context.Context, c *claim) ([]target, error) {
	var targets []target
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := sonarsql.New(tx).ConfirmedTargets(ctx, c.integrationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			targets = append(targets, target{id: r.ID, key: r.ExternalID})
		}
		return nil
	})
	return targets, err
}

// readOneTarget legge e salva il quality gate di un progetto; restituisce true se la
// sincronizzazione va chiusa (un errore che non la ferma passa al progetto successivo).
func (s *Service) readOneTarget(ctx context.Context, c *claim, ex *execState, it *Integration, cl *sonarapi.Client, t target) bool {
	st := &ex.st
	q, err := s.readProject(ctx, cl, it.Config, t.key)
	if err != nil {
		_ = s.o.DB.InTenant(context.WithoutCancel(ctx), c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			msg := clip.Runes(err.Error(), 1000)
			return sonarsql.New(tx).RecordProjectError(ctx, sonarsql.RecordProjectErrorParams{ID: t.id, LastError: &msg})
		})
		if ex.stop(err) {
			return true
		}
		st.fail(t.key + ": " + err.Error())
		return false
	}
	if err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return saveQuality(ctx, tx, it.ID, t.id, q)
	}); err != nil {
		st.fail(t.key + ": " + err.Error())
		return false
	}
	st.Read++
	switch q.gate {
	case "error":
		st.Failing++
	case "none":
		st.NoAnalysis++
	}
	return false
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

func ratingOf(m map[string]string, k string) *string {
	return sqlval.OptionalString(sonarapi.Rating(m[k]))
}

func saveQuality(ctx context.Context, tx pgx.Tx, integrationID, repoID string, q *reading) error {
	conds, _ := json.Marshal(q.conditions)
	m := q.measures
	queries := sonarsql.New(tx)
	if err := queries.UpsertQuality(ctx, sonarsql.UpsertQualityParams{RepositoryID: repoID, IntegrationID: integrationID,
		ProjectKey: clip.Runes(q.key, 400), Branch: clip.Runes(q.branch, 255), GateStatus: q.gate, Conditions: conds,
		Bugs: intOf(m, "bugs"), Vulnerabilities: intOf(m, "vulnerabilities"), Hotspots: intOf(m, "security_hotspots"),
		CodeSmells: intOf(m, "code_smells"), Coverage: pctOf(m, "coverage"), Duplications: pctOf(m, "duplicated_lines_density"),
		ReliabilityRating: ratingOf(m, "reliability_rating"), SecurityRating: ratingOf(m, "security_rating"),
		MaintainabilityRating: ratingOf(m, "sqale_rating"), SecurityReviewRating: ratingOf(m, "security_review_rating"),
		LinesOfCode: intOf(m, "ncloc"), AnalysisAt: q.analysis, Url: clip.Runes(q.url, 1000)}); err != nil {
		return err
	}
	return queries.MarkProjectSynced(ctx, repoID)
}

func (s *Service) finish(ctx context.Context, c *claim, st Stats, status, errMsg string, reset time.Time) {
	statsJSON, _ := json.Marshal(st)
	var errp *string
	if errMsg != "" {
		e := clip.Runes(errMsg, 2000)
		errp = &e
	}
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := sonarsql.New(tx)
		interval, err := q.SyncInterval(ctx, c.integrationID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // integrazione cancellata durante la sincronizzazione
			}
			return err
		}
		next := s.o.Now().Add(time.Duration(interval) * time.Minute)
		if !reset.IsZero() && reset.Add(time.Minute).After(next) {
			next = reset.Add(time.Minute)
		}
		if err := q.FinishSyncState(ctx, sonarsql.FinishSyncStateParams{IntegrationID: c.integrationID, Status: &status, LastError: errp, NextRunAt: &next}); err != nil {
			return err
		}
		if err := q.FinishSyncRun(ctx, sonarsql.FinishSyncRunParams{ID: c.runID, Status: status, Stats: statsJSON, Error: errp}); err != nil {
			return err
		}
		return q.PruneSyncRuns(ctx, &c.integrationID)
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
		rows, err := sonarsql.New(tx).SyncRuns(ctx, integrationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			run := Run{ID: r.ID, Trigger: r.Trigger, Scope: r.Scope, Status: r.Status, Error: r.Error, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt}
			_ = json.Unmarshal(r.Stats, &run.Stats)
			out = append(out, run)
		}
		return nil
	})
	if out == nil {
		out = []Run{}
	}
	return out, err
}
