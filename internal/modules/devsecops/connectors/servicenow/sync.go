package servicenow

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
	"regia/internal/modules/devsecops/connectors/servicenow/snapi"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Sincronizzazione: stesso schema degli altri connettori. Il job in-process (Run) è il
// meccanismo principale; «Sincronizza ora» e il webhook avviano la stessa procedura,
// eventualmente limitata (Scope).
//
//   - Incrementale: per ogni servizio associato, un cursore su sys_updated_on per gli
//     incidenti e uno per le change (in connector_repositories.cursors). Un servizio
//     associato dopo parte dalla sua prima lettura (lookback_days), non dal cursore degli
//     altri. Record e cursore si salvano nella stessa transazione.
//   - Idempotente: i record si aggiornano per sys_id; rileggere non duplica nulla.
//   - Change già note a Regia (tabella changes, numero o alias) si leggono anche se non
//     sono di un servizio associato: servono al gate.
//   - Una sola sincronizzazione per integrazione alla volta (lease nel database).

// Scope limita una sincronizzazione; tutto falso = tutto.
type Scope struct {
	Incidents bool `json:"incidents,omitempty"`
	Changes   bool `json:"changes,omitempty"`
	Discover  bool `json:"discover,omitempty"`
	// Full ignora i cursori e rilegge dall'inizio della finestra (lookback_days).
	Full bool `json:"full,omitempty"`
}

func (sc Scope) all() bool { return !sc.Incidents && !sc.Changes && !sc.Discover }

func (sc Scope) normalized() Scope {
	if sc.all() {
		sc.Incidents, sc.Changes, sc.Discover = true, true, true
	}
	return sc
}

func (sc Scope) label() string {
	if sc.all() {
		if sc.Full {
			return "completa"
		}
		return "tutto"
	}
	var parts []string
	if sc.Discover {
		parts = append(parts, "servizi")
	}
	if sc.Incidents {
		parts = append(parts, "incidenti")
	}
	if sc.Changes {
		parts = append(parts, "change")
	}
	return strings.Join(parts, ", ")
}

// Stats sono i numeri di una sincronizzazione.
type Stats struct {
	Services     int      `json:"services"`
	Discovered   int      `json:"discovered,omitempty"`
	NewServices  int      `json:"new_services,omitempty"`
	Incidents    int      `json:"incidents"`
	NewIncidents int      `json:"new_incidents"`
	Changes      int      `json:"changes"`
	NewChanges   int      `json:"new_changes"`
	KnownChanges int      `json:"known_changes,omitempty"`
	Requests     int      `json:"requests"`
	DurationMS   int64    `json:"duration_ms"`
	Errors       []string `json:"errors,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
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
	scope                                   Scope
}

const leaseMinutes = 15

func (s *Service) claim(ctx context.Context, tenantID, integrationID, trigger string, sc Scope) (*claim, error) {
	c := &claim{runID: db.NewID(), tenantID: tenantID, integrationID: integrationID, trigger: trigger, scope: sc}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := servicenowsql.New(tx)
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
		claimed, err := q.ClaimSync(ctx, servicenowsql.ClaimSyncParams{IntegrationID: integrationID, Minutes: leaseMinutes})
		if err != nil {
			return err
		}
		if claimed == 0 {
			return ErrBusy
		}
		return q.InsertSyncRun(ctx, servicenowsql.InsertSyncRunParams{ID: c.runID, IntegrationID: integrationID, Trigger: trigger, Scope: sc.label()})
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
	c, err := s.claim(ctx, a.TenantID, integrationID, "manual", Scope{Full: full})
	if err != nil {
		return "", err
	}
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.servicenow.sync", "integration", integrationID, struct {
			Full bool   `json:"full"`
			Run  string `json:"run"`
		}{full, c.runID})
	}); err != nil {
		return "", err
	}
	s.background(c)
	return c.runID, nil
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
			if n, err := telemetry.Run(ctx, "servicenow_sync", s.RunDue); err != nil {
				s.o.Log.Warn("connettore ServiceNow", "error", err)
			} else if n > 0 {
				s.o.Log.Debug("connettore ServiceNow: sincronizzazioni eseguite", "count", n)
			}
		}
	}
}

// RunDue esegue, una dopo l'altra, le sincronizzazioni dovute di tutti i tenant.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	list, err := servicenowsql.New(s.o.DB.Owner).DueIntegrations(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, d := range list {
		if ctx.Err() != nil {
			break
		}
		c, err := s.claim(ctx, d.TenantID, d.ID, "schedule", Scope{})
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

// SyncScoped esegue subito una sincronizzazione limitata (webhook); se ce n'è già una in
// corso, anticipa la prossima pianificata.
func (s *Service) SyncScoped(ctx context.Context, tenantID, integrationID string, sc Scope, background bool) error {
	c, err := s.claim(ctx, tenantID, integrationID, "webhook", sc)
	if errors.Is(err, ErrBusy) {
		return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			return servicenowsql.New(tx).BringSyncNow(ctx, integrationID)
		})
	}
	if err != nil {
		return err
	}
	if background {
		s.background(c)
		return nil
	}
	s.execute(ctx, c)
	return nil
}

type syncInput struct {
	it       *Integration
	sec      secrets
	services []svcRow
	bySysID  map[string]*svcRow
}

func (s *Service) loadInput(ctx context.Context, tenantID, integrationID string) (*syncInput, error) {
	in := &syncInput{bySysID: map[string]*svcRow{}}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if in.it, in.sec, err = s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := servicenowsql.New(tx).MappedServices(ctx, integrationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			in.services = append(in.services, serviceFromRow(servicenowsql.ServicesRow(r)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range in.services {
		in.bySysID[in.services[i].SysID] = &in.services[i]
	}
	return in, nil
}

// execState raccoglie l'esito di una sincronizzazione mentre i passi la portano avanti.
type execState struct {
	st        Stats
	status    string
	errMsg    string
	rateReset time.Time
}

// stop registra l'errore e dice se è tale da fermare il ciclo sui servizi.
func (ex *execState) stop(err error) bool {
	if reset, ok := snapi.IsRateLimited(err); ok {
		ex.status, ex.errMsg, ex.rateReset = "rate_limited", err.Error(), reset
		return true
	}
	if code := snapi.StatusOf(err); code == 401 {
		ex.status, ex.errMsg = "error", err.Error() // credenziali: inutile continuare
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		ex.status, ex.errMsg = "error", "sincronizzazione interrotta: "+err.Error()
		return true
	}
	return false
}

func (s *Service) execute(ctx context.Context, c *claim) {
	start := s.o.Now()
	ex := &execState{status: "ok"}
	sc := c.scope.normalized()

	s.syncClaimed(ctx, c, sc, ex)

	if (ex.status == "ok" || ex.status == "partial") && s.o.Dora != nil {
		if err := commitsync.RecomputeFirst(context.WithoutCancel(ctx), s.o.DB, c.tenantID, s.o.Dora); err != nil {
			ex.st.warn("metriche DORA non ricalcolate: " + err.Error())
		}
	}
	if ex.status == "ok" && len(ex.st.Errors) > 0 {
		ex.status = "partial"
		ex.errMsg = ex.st.Errors[0]
	}
	ex.st.DurationMS = s.o.Now().Sub(start).Milliseconds()
	s.finish(context.WithoutCancel(ctx), c, ex.st, ex.status, ex.errMsg, ex.rateReset)
}

// syncClaimed esegue la lettura vera e propria; il defer che salva il numero di richieste
// scatta qui, prima che execute chiuda il resoconto.
func (s *Service) syncClaimed(ctx context.Context, c *claim, sc Scope, ex *execState) {
	in, err := s.loadInput(ctx, c.tenantID, c.integrationID)
	if err != nil {
		ex.status, ex.errMsg = "error", err.Error()
		return
	}
	cl, err := s.client(in.it.Config, in.sec)
	if err != nil {
		ex.status, ex.errMsg = "error", "configurazione: "+err.Error()
		return
	}
	defer func() { ex.st.Requests = cl.Requests() }()
	if sc.Discover {
		var stopped bool
		if in, stopped = s.discoverStep(ctx, c, ex, in, cl); stopped {
			return
		}
	}
	for i := range in.services {
		if ctx.Err() != nil {
			ex.stop(ctx.Err())
			return
		}
		svc := &in.services[i]
		ex.st.Services++
		if s.syncOneService(ctx, c, sc, ex, in, cl, svc) {
			return
		}
	}
	if sc.Changes {
		n, err := s.syncKnownChanges(ctx, c.tenantID, cl, in)
		ex.st.KnownChanges = n
		if err != nil {
			if ex.stop(err) {
				return
			}
			ex.st.fail("change già note a Regia: " + err.Error())
		}
	}
	if len(in.services) == 0 {
		ex.st.warn("nessun servizio associato: conferma le associazioni nella scheda Servizi, poi sincronizza")
	}
}

// discoverStep cerca i servizi nuovi e restituisce l'input da usare dopo (ricaricato se la
// scoperta è riuscita); stopped è vero se la sincronizzazione va chiusa.
func (s *Service) discoverStep(ctx context.Context, c *claim, ex *execState, in *syncInput, cl *snapi.Client) (next *syncInput, stopped bool) {
	res, err := s.discover(ctx, c.tenantID, in.it, cl)
	if err != nil {
		if ex.stop(err) {
			return in, true
		}
		ex.st.fail("scoperta dei servizi: " + err.Error())
		return in, false
	}
	ex.st.Discovered, ex.st.NewServices = res.Found, res.New
	if in2, err := s.loadInput(ctx, c.tenantID, c.integrationID); err == nil {
		in = in2 // i servizi scomparsi non si sincronizzano più
	}
	return in, false
}

// syncOneService legge incidenti e change di un servizio; restituisce true se la
// sincronizzazione va chiusa (un errore che non la ferma passa al servizio successivo).
func (s *Service) syncOneService(ctx context.Context, c *claim, sc Scope, ex *execState, in *syncInput, cl *snapi.Client, svc *svcRow) bool {
	st := &ex.st
	if sc.Incidents {
		n, created, err := s.syncIncidents(ctx, c.tenantID, cl, in, svc, sc.Full)
		st.Incidents += n
		st.NewIncidents += created
		if err != nil {
			s.serviceError(ctx, c.tenantID, svc.ID, err)
			if ex.stop(err) {
				return true
			}
			st.fail(svc.Name + ": incidenti: " + err.Error())
			return false
		}
	}
	if sc.Changes {
		n, created, err := s.syncChanges(ctx, c.tenantID, cl, in, svc, sc.Full)
		st.Changes += n
		st.NewChanges += created
		if err != nil {
			s.serviceError(ctx, c.tenantID, svc.ID, err)
			if ex.stop(err) {
				return true
			}
			st.fail(svc.Name + ": change: " + err.Error())
		}
	}
	return false
}

func (s *Service) serviceError(ctx context.Context, tenantID, serviceID string, err error) {
	_ = s.o.DB.InTenant(context.WithoutCancel(ctx), tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		msg := clip.Runes(err.Error(), 1000)
		return servicenowsql.New(tx).RecordServiceError(ctx, servicenowsql.RecordServiceErrorParams{ID: serviceID, LastError: &msg})
	})
}

// since è il punto di partenza di una lettura: il cursore, oppure l'inizio della finestra.
func (s *Service) since(cursor string, full bool, days int) string {
	if !full && cursor != "" {
		return cursor
	}
	return snapi.FormatTime(s.o.Now().AddDate(0, 0, -days))
}

// MaxPerRun è il numero massimo di record per tabella e servizio in una sincronizzazione:
// oltre, il cursore si ferma all'ultimo letto e si riprende alla successiva.
const MaxPerRun = 2000

var incidentFields = []string{"sys_id", "number", "priority", "state", "opened_at", "resolved_at", "closed_at",
	"short_description", "cmdb_ci", "business_service", "sys_updated_on", "sys_created_on"}

var changeFields = []string{"sys_id", "number", "state", "approval", "type", "start_date", "end_date", "work_start", "work_end",
	"short_description", "cmdb_ci", "business_service", "sys_updated_on"}

// serviceFilter è la condizione «del servizio»: il campo Servizio o il CI dell'incidente.
func serviceFilter(sysID string) string {
	return "business_service=" + sysID + "^ORcmdb_ci=" + sysID
}

// owner sceglie il servizio associato a cui appartiene un record: quello del campo
// Servizio se è associato, altrimenti quello del CI, altrimenti quello che l'ha letto.
func (in *syncInput) owner(rec map[string]string, fallback *svcRow) *svcRow {
	if o := in.bySysID[rec["business_service"]]; o != nil {
		return o
	}
	if o := in.bySysID[rec["cmdb_ci"]]; o != nil {
		return o
	}
	return fallback
}

func appOf(r *svcRow) *string {
	if r == nil || r.Application == nil {
		return nil
	}
	return &r.Application.ID
}

func idOf(r *svcRow) *string {
	if r == nil {
		return nil
	}
	return &r.ID
}

func (s *Service) syncIncidents(ctx context.Context, tenantID string, cl *snapi.Client, in *syncInput, svc *svcRow, full bool) (int, int, error) {
	from := s.since(svc.cur.Incidents, full, in.it.Config.LookbackDays)
	q := "priorityIN" + joinInts(in.it.Config.Priorities) + "^" + serviceFilter(svc.SysID) + "^sys_updated_on>=" + from + "^ORDERBYsys_updated_on"
	var recs []map[string]string
	err := cl.Table(ctx, snapi.Query{Table: "incident", Query: q, Fields: incidentFields, Limit: MaxPerRun}, func(r map[string]string) (bool, error) {
		recs = append(recs, r)
		return false, nil
	})
	if err != nil {
		return 0, 0, err
	}
	n, created := 0, 0
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cursor := svc.cur.Incidents
		for _, r := range recs {
			sysID, number := strings.TrimSpace(r["sys_id"]), strings.ToUpper(strings.TrimSpace(r["number"]))
			prio, _ := strconv.Atoi(strings.TrimSpace(r["priority"]))
			updated := snapi.ParseTime(r["sys_updated_on"])
			if sysID == "" || number == "" || prio < 1 || prio > 5 || updated == nil {
				continue
			}
			opened := snapi.ParseTime(r["opened_at"])
			if opened == nil {
				opened = snapi.ParseTime(r["sys_created_on"])
			}
			if opened == nil {
				opened = updated
			}
			resolved, closed := snapi.ParseTime(r["resolved_at"]), snapi.ParseTime(r["closed_at"])
			if resolved == nil && closed != nil {
				resolved = closed // chiuso senza la data di risoluzione
			}
			o := in.owner(r, svc)
			// La priorità è già limitata fra 1 e 5 dal controllo sopra.
			inserted, err := servicenowsql.New(tx).UpsertIncident(ctx, servicenowsql.UpsertIncidentParams{ID: db.NewID(), IntegrationID: in.it.ID,
				SysID: clip.Runes(sysID, 64), Number: clip.Runes(number, 40), Priority: int16(prio), State: clip.Runes(r["state"], 20),
				OpenedAt: *opened, ResolvedAt: resolved, ClosedAt: closed, ShortDescription: clip.Runes(strings.TrimSpace(r["short_description"]), 300),
				CiSysID: clip.Runes(r["cmdb_ci"], 64), ServiceSysID: clip.Runes(r["business_service"], 64), Url: cl.RecordURL("incident", sysID),
				RepositoryID: idOf(o), ApplicationElementID: appOf(o), SysUpdatedOn: *updated})
			if err != nil {
				return err
			}
			n++
			if inserted {
				created++
			}
			if c := snapi.FormatTime(*updated); c > cursor {
				cursor = c
			}
		}
		return servicenowsql.New(tx).SaveIncidentsCursor(ctx, servicenowsql.SaveIncidentsCursorParams{ID: svc.ID, Cursor: cursorOr(cursor, from)})
	})
	return n, created, err
}

// cursorOr: senza record letti il cursore resta all'inizio della finestra, così una
// sincronizzazione completa non si ripete all'infinito.
func cursorOr(cursor, from string) string {
	if cursor == "" {
		return from
	}
	return cursor
}

func (s *Service) syncChanges(ctx context.Context, tenantID string, cl *snapi.Client, in *syncInput, svc *svcRow, full bool) (int, int, error) {
	from := s.since(svc.cur.Changes, full, in.it.Config.LookbackDays)
	q := serviceFilter(svc.SysID) + "^sys_updated_on>=" + from + "^ORDERBYsys_updated_on"
	var recs []map[string]string
	err := cl.Table(ctx, snapi.Query{Table: "change_request", Query: q, Fields: changeFields, Limit: MaxPerRun}, func(r map[string]string) (bool, error) {
		recs = append(recs, r)
		return false, nil
	})
	if err != nil {
		return 0, 0, err
	}
	n, created := 0, 0
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cursor := svc.cur.Changes
		for _, r := range recs {
			ok, inserted, err := s.upsertChange(ctx, tx, cl, in, r, in.owner(r, svc))
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			n++
			if inserted {
				created++
			}
			if u := snapi.ParseTime(r["sys_updated_on"]); u != nil {
				if c := snapi.FormatTime(*u); c > cursor {
					cursor = c
				}
			}
		}
		return servicenowsql.New(tx).SaveChangesCursor(ctx, servicenowsql.SaveChangesCursorParams{ID: svc.ID, Cursor: cursorOr(cursor, from)})
	})
	return n, created, err
}

func (s *Service) upsertChange(ctx context.Context, tx pgx.Tx, cl *snapi.Client, in *syncInput, r map[string]string, o *svcRow) (bool, bool, error) {
	sysID, number := strings.TrimSpace(r["sys_id"]), strings.ToUpper(strings.TrimSpace(r["number"]))
	updated := snapi.ParseTime(r["sys_updated_on"])
	if sysID == "" || number == "" || updated == nil {
		return false, false, nil
	}
	inserted, err := servicenowsql.New(tx).UpsertChange(ctx, servicenowsql.UpsertChangeParams{ID: db.NewID(), IntegrationID: in.it.ID,
		SysID: clip.Runes(sysID, 64), Number: clip.Runes(number, 40), State: clip.Runes(r["state"], 20),
		Approval: clip.Runes(strings.ToLower(strings.TrimSpace(r["approval"])), 40), Type: clip.Runes(r["type"], 40),
		PlannedStart: snapi.ParseTime(r["start_date"]), PlannedEnd: snapi.ParseTime(r["end_date"]),
		ActualStart: snapi.ParseTime(r["work_start"]), ActualEnd: snapi.ParseTime(r["work_end"]),
		ShortDescription: clip.Runes(strings.TrimSpace(r["short_description"]), 300), CiSysID: clip.Runes(r["cmdb_ci"], 64),
		ServiceSysID: clip.Runes(r["business_service"], 64), Url: cl.RecordURL("change_request", sysID),
		RepositoryID: idOf(o), ApplicationElementID: appOf(o), SysUpdatedOn: *updated})
	return err == nil, inserted, err
}

// MaxKnownChanges è il numero massimo di change di Regia controllate per numero a ogni
// sincronizzazione (le più recenti, non ancora chiuse in ServiceNow).
const MaxKnownChanges = 300

// syncKnownChanges legge per numero le change che Regia conosce già (dai rilasci o dalle
// richieste) e che non sono ancora chiuse: il gate le trova anche se il servizio della
// change non è tra quelli associati.
func (s *Service) syncKnownChanges(ctx context.Context, tenantID string, cl *snapi.Client, in *syncInput) (int, error) {
	var numbers []string
	if err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		numbers, err = servicenowsql.New(tx).KnownChangeNumbers(ctx, servicenowsql.KnownChangeNumbersParams{IntegrationID: in.it.ID, RowLimit: MaxKnownChanges})
		return err
	}); err != nil {
		return 0, err
	}
	n := 0
	for chunk := range slices.Chunk(numbers, 50) {
		var recs []map[string]string
		err := cl.Table(ctx, snapi.Query{Table: "change_request", Query: "numberIN" + strings.Join(chunk, ","), Fields: changeFields, Limit: len(chunk)},
			func(r map[string]string) (bool, error) {
				recs = append(recs, r)
				return false, nil
			})
		if err != nil {
			return n, err
		}
		if err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			for _, r := range recs {
				ok, _, err := s.upsertChange(ctx, tx, cl, in, r, in.owner(r, nil))
				if err != nil {
					return err
				}
				if ok {
					n++
				}
			}
			return nil
		}); err != nil {
			return n, err
		}
	}
	return n, nil
}

func (s *Service) finish(ctx context.Context, c *claim, st Stats, status, errMsg string, reset time.Time) {
	statsJSON, _ := json.Marshal(st)
	var errp *string
	if errMsg != "" {
		e := clip.Runes(errMsg, 2000)
		errp = &e
	}
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := servicenowsql.New(tx)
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
		keepNext := c.trigger == "webhook" && reset.IsZero()
		if err := q.FinishSyncState(ctx, servicenowsql.FinishSyncStateParams{IntegrationID: c.integrationID, Status: &status, LastError: errp,
			NextRunAt: pgtype.Timestamptz{Time: next, Valid: true}, KeepNext: keepNext}); err != nil {
			return err
		}
		if err := q.FinishSyncRun(ctx, servicenowsql.FinishSyncRunParams{ID: c.runID, Status: status, Stats: statsJSON, Error: errp}); err != nil {
			return err
		}
		return q.PruneSyncRuns(ctx, &c.integrationID)
	})
	if err != nil {
		s.o.Log.Warn("connettore ServiceNow: esito della sincronizzazione non salvato", "integration", c.integrationID, "error", err)
	}
}

// Runs elenca le ultime sincronizzazioni di un'integrazione.
func (s *Service) Runs(ctx context.Context, tenantID, integrationID string) ([]Run, error) {
	out := []Run{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := servicenowsql.New(tx).SyncRuns(ctx, integrationID)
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
