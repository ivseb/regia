package alm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/devsecops/connectors/alm/internal/almsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Sincronizzazione: stesso schema degli altri connettori. Il job in-process (Run) è il
// meccanismo principale; «Sincronizza ora» avvia la stessa procedura.
//
//   - Per ogni progetto configurato: release e cicli (tutti: sono pochi), le cartelle del Test
//     Lab se l'applicazione si riconosce dalla cartella, poi test set, istanze di test,
//     esecuzioni e difetti modificati dopo il cursore (last-modified, ora del server ALM),
//     più i link dei difetti letti.
//   - I cursori stanno in connector_sync_state.cursors, per progetto ed entità; dati e cursore
//     si salvano nella stessa transazione. Rileggere non duplica nulla (source_key).
//   - Un test set citato da istanze o esecuzioni ma fuori dalla finestra si legge per id.
//   - Il numero di change e l'unità (quindi l'applicazione) si ricalcolano a ogni lettura del
//     test set; con il numero sul ciclo o sulla release, da ciclo e release del set (il ciclo
//     di un set è quello delle sue istanze, campo assign-rcyc).
//   - Una sessione ALM per sincronizzazione, chiusa alla fine (occupa una licenza).
//   - Una sola sincronizzazione per integrazione alla volta (lease nel database).

// Stats sono i numeri di una sincronizzazione.
type Stats struct {
	Projects    int      `json:"projects"`
	TestSets    int      `json:"test_sets"`
	NewTestSets int      `json:"new_test_sets"`
	Linked      int      `json:"linked"` // test set letti con un numero di change
	Items       int      `json:"items"`
	Runs        int      `json:"runs"`
	NewRuns     int      `json:"new_runs"`
	Defects     int      `json:"defects"`
	NewUnits    int      `json:"new_units,omitempty"`
	Requests    int      `json:"requests"`
	DurationMS  int64    `json:"duration_ms"`
	Errors      []string `json:"errors,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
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
	full                                    bool
}

const leaseMinutes = 20

func (s *Service) claim(ctx context.Context, tenantID, integrationID, trigger string, full bool) (*claim, error) {
	c := &claim{runID: db.NewID(), tenantID: tenantID, integrationID: integrationID, trigger: trigger, full: full}
	scope := "tutto"
	if full {
		scope = "completa"
	}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := almsql.New(tx)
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
		n, err := q.ClaimSyncState(ctx, almsql.ClaimSyncStateParams{IntegrationID: integrationID, LeaseMinutes: leaseMinutes})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrBusy
		}
		return q.InsertSyncRun(ctx, almsql.InsertSyncRunParams{ID: c.runID, IntegrationID: integrationID, Trigger: trigger, Scope: scope})
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// SyncNow avvia una sincronizzazione in background e restituisce l'id dell'esecuzione.
func (s *Service) SyncNow(ctx context.Context, a Actor, integrationID string, full bool) (string, error) {
	if !validID(integrationID) {
		return "", ErrNotFound
	}
	c, err := s.claim(ctx, a.TenantID, integrationID, "manual", full)
	if err != nil {
		return "", err
	}
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.alm.sync", "integration", integrationID, syncAudit{Full: full, Run: c.runID})
	}); err != nil {
		return "", err
	}
	s.background(c)
	return c.runID, nil
}

// SyncWait esegue subito una sincronizzazione e aspetta la fine (test e strumenti).
func (s *Service) SyncWait(ctx context.Context, tenantID, integrationID string, full bool) error {
	c, err := s.claim(ctx, tenantID, integrationID, "manual", full)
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
			if n, err := telemetry.Run(ctx, "alm_sync", s.RunDue); err != nil {
				s.o.Log.Warn("connettore ALM", "error", err)
			} else if n > 0 {
				s.o.Log.Debug("connettore ALM: sincronizzazioni eseguite", "count", n)
			}
		}
	}
}

// RunDue esegue, una dopo l'altra, le sincronizzazioni dovute di tutti i tenant.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	list, err := almsql.New(s.o.DB.Owner).DueIntegrations(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, d := range list {
		if ctx.Err() != nil {
			break
		}
		c, err := s.claim(ctx, d.TenantID, d.ID, "schedule", false)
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

// execState raccoglie l'esito di una sincronizzazione mentre i passi la portano avanti.
type execState struct {
	st        Stats
	status    string
	errMsg    string
	rateReset time.Time
}

// stop registra l'errore e dice se è tale da fermare il ciclo sui progetti.
func (ex *execState) stop(err error) bool {
	if reset, ok := almapi.IsRateLimited(err); ok {
		ex.status, ex.errMsg, ex.rateReset = "rate_limited", err.Error(), reset
		return true
	}
	if code := almapi.StatusOf(err); code == 401 || code == 0 {
		ex.status, ex.errMsg = "error", err.Error() // credenziali, licenze o rete: inutile continuare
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

// loadForSync legge in sola lettura l'integrazione, i suoi segreti e i cursori salvati.
func (s *Service) loadForSync(ctx context.Context, c *claim) (*Integration, secrets, map[string]map[string]string, error) {
	var it *Integration
	var sec secrets
	var cursors map[string]map[string]string
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if it, sec, err = s.load(ctx, tx, c.integrationID); err != nil {
			return err
		}
		raw, err := almsql.New(tx).SyncCursors(ctx, c.integrationID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_ = json.Unmarshal(raw, &cursors)
		return nil
	})
	return it, sec, cursors, err
}

// syncClaimed esegue la lettura vera e propria; i defer della sessione ALM e del contatore
// delle richieste scattano qui, prima che execute chiuda il resoconto.
func (s *Service) syncClaimed(ctx context.Context, c *claim, ex *execState) {
	it, sec, cursors, err := s.loadForSync(ctx, c)
	if err != nil {
		ex.status, ex.errMsg = "error", err.Error()
		return
	}
	if cursors == nil {
		cursors = map[string]map[string]string{}
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		ex.status, ex.errMsg = "error", "configurazione: "+err.Error()
		return
	}
	defer func() { ex.st.Requests = cl.Requests() }()
	defer cl.Logout(ctx)
	pattern, err := regexp.Compile(it.Config.ChangePattern)
	if err != nil {
		ex.status, ex.errMsg = "error", "espressione del numero di change non valida: "+err.Error()
		return
	}
	if s.syncProjects(ctx, c, ex, it, cl, pattern, cursors) {
		return
	}
	if err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return linkDefects(ctx, tx, it)
	}); err != nil {
		ex.st.fail("collegamento dei difetti ai change: " + err.Error())
	}
	if ex.st.TestSets > 0 && ex.st.Linked == 0 {
		where := "nel campo " + it.Config.ChangeField
		if it.Config.ChangeSource == ChangeTestSetName {
			where = "nel nome"
		}
		ex.st.warn(fmt.Sprintf("nessun test set letto ha un numero di change riconoscibile %s: controlla la configurazione «Numero di change»", where))
	}
}

// syncProjects legge i progetti uno dopo l'altro; restituisce true se la sincronizzazione va
// chiusa subito (interruzione, limite di richieste, credenziali o rete).
func (s *Service) syncProjects(ctx context.Context, c *claim, ex *execState, it *Integration, cl *almapi.Client, pattern *regexp.Regexp, cursors map[string]map[string]string) bool {
	for _, p := range it.Config.Projects {
		if ctx.Err() != nil {
			ex.status, ex.errMsg = "error", "sincronizzazione interrotta: "+ctx.Err().Error()
			return true
		}
		ex.st.Projects++
		pc := &projCtx{s: s, it: it, cl: cl, p: p, pattern: pattern, st: &ex.st, full: c.full, tenantID: c.tenantID,
			prefix: it.ID + "/" + p.key() + "/", cur: cursors[p.key()]}
		if pc.cur == nil {
			pc.cur = map[string]string{}
		}
		if err := pc.run(ctx); err != nil {
			if ex.stop(err) {
				return true
			}
			ex.st.fail(p.key() + ": " + err.Error())
		}
	}
	return false
}

// MaxPerRun è il numero massimo di entità per collezione e progetto in una sincronizzazione:
// oltre, il cursore si ferma all'ultima letta e si riprende alla successiva.
const MaxPerRun = 5000

func (s *Service) finish(ctx context.Context, c *claim, st Stats, status, errMsg string, reset time.Time) {
	statsJSON, _ := json.Marshal(st)
	var errp *string
	if errMsg != "" {
		e := clip.Runes(errMsg, 2000)
		errp = &e
	}
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := almsql.New(tx)
		interval, err := q.IntegrationInterval(ctx, c.integrationID)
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
		if err := q.FinishSyncState(ctx, almsql.FinishSyncStateParams{IntegrationID: c.integrationID, Status: status, Error: errp, NextRunAt: &next}); err != nil {
			return err
		}
		if err := q.FinishSyncRun(ctx, almsql.FinishSyncRunParams{ID: c.runID, Status: status, Stats: statsJSON, Error: errp}); err != nil {
			return err
		}
		return q.PruneSyncRuns(ctx, c.integrationID)
	})
	if err != nil {
		s.o.Log.Warn("connettore ALM: esito della sincronizzazione non salvato", "integration", c.integrationID, "error", err)
	}
}

// Runs elenca le ultime sincronizzazioni di un'integrazione.
func (s *Service) Runs(ctx context.Context, tenantID, integrationID string) ([]Run, error) {
	out := []Run{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := almsql.New(tx).SyncRuns(ctx, integrationID)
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
