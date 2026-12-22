package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Migrazione da ALM/Quality Center con lo storico (migrazione 0128). Legge un progetto con
// l'integrazione del connettore in lettura (stessa configurazione, stessi segreti, sola lettura)
// e scrive nella gestione dei test di Regia, a fasi, in un lavoro in background:
//
//	cartelle del Test Plan → casi con i passi → test set e test pianificati → esecuzioni → passi
//	delle esecuzioni → difetti (quelli aperti anche come bug) → allegati come link.
//
// Ogni riga ha source_key «alm:<integrazione>/<dominio>/<progetto>/<collezione>/<id>»: rieseguire
// la migrazione aggiunge ciò che manca senza duplicare (i casi già importati non si
// sovrascrivono: dopo la migrazione si modificano in Regia), annullarla toglie tutto.

// ALMSource è il connettore ALM in lettura.
type ALMSource interface {
	Session(ctx context.Context, tenantID, id string) (*almapi.Client, alm.Config, error)
}

type importer struct {
	src ALMSource
	db  *db.DB
	log *slog.Logger
	mu  sync.Mutex
	run map[string]bool // migrazioni in corso in questo processo
	wg  sync.WaitGroup
}

// UseALM collega il connettore ALM e il database per la migrazione dello storico.
func (s *Service) UseALM(src ALMSource, d *db.DB, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	s.imp = &importer{src: src, db: d, log: log, run: map[string]bool{}}
}

// WaitImports aspetta la fine delle migrazioni avviate (test, arresto).
func (s *Service) WaitImports() {
	if s.imp != nil {
		s.imp.wg.Wait()
	}
}

func (s *Service) requireImporter() error {
	if s.imp == nil || s.imp.src == nil || s.imp.db == nil {
		return engine.InvalidCode("validation.testing.alm_unavailable", "integration", "il connettore ALM non è disponibile in questa istanza")
	}
	return nil
}

func canImport(a engine.Actor) bool { return a.Has(PermAdmin) || a.Has(rbac.TenantAdmin) }

// ImportOptions sono le scelte della migrazione.
type ImportOptions struct {
	HistoryFrom string            `json:"history_from"` // AAAA-MM-GG: esecuzioni da questa data ("" = tutte)
	Runs        bool              `json:"runs"`         // storico delle esecuzioni
	RunSteps    bool              `json:"run_steps"`    // esiti dei passi delle esecuzioni
	Defects     bool              `json:"defects"`      // difetti (quelli aperti anche come bug di Regia)
	Users       map[string]string `json:"users"`        // utente ALM → membro di Regia
}

// ImportInput avvia una migrazione.
type ImportInput struct {
	Integration string        `json:"integration"`
	Project     string        `json:"project"` // DOMINIO/PROGETTO
	Space       string        `json:"space"`
	Application string        `json:"application"`
	Options     ImportOptions `json:"options"`
}

// ImportView è una migrazione.
type ImportView struct {
	ID          string         `json:"id"`
	Integration string         `json:"integration_id"`
	Domain      string         `json:"domain"`
	Project     string         `json:"project"`
	Space       string         `json:"space"`
	Application *Ref           `json:"application"`
	Options     ImportOptions  `json:"options"`
	Status      string         `json:"status"`
	Phase       string         `json:"phase"`
	Counts      map[string]int `json:"counts"`
	Error       string         `json:"error"`
	CreatedBy   string         `json:"created_by"`
	CreatedAt   time.Time      `json:"created_at"`
	StartedAt   *time.Time     `json:"started_at"`
	FinishedAt  *time.Time     `json:"finished_at"`
}

// importOf compone la migrazione dalla riga della query.
func importOf(r testsql.ListImportsRow) ImportView {
	v := ImportView{ID: r.ID, Integration: r.IntegrationID, Domain: r.Domain, Project: r.Project, Space: r.SpaceKey, Status: r.Status, Phase: r.Phase,
		Error: r.Error, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt}
	if r.AppID != nil {
		v.Application = &Ref{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Title: sqlval.Deref(r.AppTitle)}
	}
	v.Counts = map[string]int{}
	_ = json.Unmarshal(r.Options, &v.Options)
	_ = json.Unmarshal(r.Counts, &v.Counts)
	return v
}

// Imports elenca le migrazioni, dalla più recente.
func (s *Service) Imports(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]ImportView, error) {
	if !canImport(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := testsql.New(tx).ListImports(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]ImportView, len(rows))
	for i, r := range rows {
		out[i] = importOf(r)
	}
	return out, nil
}

// Import restituisce una migrazione.
func (s *Service) Import(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ImportView, error) {
	if !canImport(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := testsql.New(tx).ListImports(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.NotFound("import", "", "migrazione inesistente")
	}
	v := importOf(rows[0])
	return &v, nil
}

// ImportSource è un'integrazione ALM con i suoi progetti, per scegliere cosa migrare.
type ImportSource struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Projects []string `json:"projects"` // DOMINIO/PROGETTO
}

// ImportSources elenca le integrazioni ALM e i loro progetti.
func (s *Service) ImportSources(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]ImportSource, error) {
	if !canImport(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := testsql.New(tx).ListAlmIntegrations(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ImportSource, len(rows))
	for i, r := range rows {
		var c alm.Config
		_ = json.Unmarshal(r.Config, &c)
		out[i] = ImportSource{ID: r.ID, Name: r.Name, Projects: []string{}}
		for _, p := range c.Projects {
			out[i].Projects = append(out[i].Projects, p.Domain+"/"+p.Project)
		}
	}
	return out, nil
}

func splitProject(p string) (string, string, error) {
	d, pr, ok := strings.Cut(strings.TrimSpace(p), "/")
	if !ok || d == "" || pr == "" {
		return "", "", engine.InvalidCode("validation.testing.alm_project", "project", "indica il progetto come DOMINIO/PROGETTO")
	}
	return d, pr, nil
}

// checkProject: l'integrazione esiste nel tenant e il progetto è tra i suoi.
func checkProject(ctx context.Context, tx pgx.Tx, integration, domain, project string) error {
	raw, err := testsql.New(tx).AlmIntegrationConfig(ctx, integration)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("integration", "", "integrazione ALM inesistente")
	}
	if err != nil {
		return err
	}
	var c alm.Config
	_ = json.Unmarshal(raw, &c)
	for _, p := range c.Projects {
		if strings.EqualFold(p.Domain, domain) && strings.EqualFold(p.Project, project) {
			return nil
		}
	}
	return engine.InvalidCode("validation.testing.alm_project", "project", "il progetto non è tra quelli dell'integrazione")
}

// PreviewUser è un utente ALM che ha eseguito test, con il membro proposto.
type PreviewUser struct {
	Login     string  `json:"login"`
	Runs      int     `json:"runs"`
	Member    *string `json:"member_id"`
	MemberSug string  `json:"member_name"`
}

// Preview è l'anteprima di una migrazione: quante entità ci sono e chi ha eseguito i test.
type Preview struct {
	Counts map[string]int `json:"counts"`
	Users  []PreviewUser  `json:"users"`
	// Già importati da migrazioni precedenti dello stesso progetto.
	Existing map[string]int `json:"existing"`
}

var previewCollections = []string{"test-folders", "tests", "design-steps", "test-sets", "test-instances", "runs", "defects", "attachments"}

// PreviewImport conta cosa c'è nel progetto e propone l'abbinamento delle persone.
func (s *Service) PreviewImport(ctx context.Context, tenantID string, actor engine.Actor, in ImportInput) (*Preview, error) {
	if !canImport(actor) {
		return nil, engine.ErrForbidden
	}
	if err := s.requireImporter(); err != nil {
		return nil, err
	}
	dom, proj, err := splitProject(in.Project)
	if err != nil {
		return nil, err
	}
	if err := s.imp.db.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return checkProject(ctx, tx, in.Integration, dom, proj)
	}); err != nil {
		return nil, err
	}
	cl, _, err := s.imp.src.Session(ctx, tenantID, in.Integration)
	if err != nil {
		return nil, engine.InvalidCode("validation.testing.alm_session", "integration", "accesso ad ALM non riuscito: %v", err)
	}
	defer cl.Logout(context.WithoutCancel(ctx))
	p := &Preview{Counts: map[string]int{}, Users: []PreviewUser{}, Existing: map[string]int{}}
	since := runsFilter(cl, in.Options.HistoryFrom)
	for _, coll := range previewCollections {
		f := ""
		if coll == "runs" {
			f = since
		}
		n, err := cl.Count(ctx, almapi.Query{Domain: dom, Project: proj, Collection: coll, Filter: f})
		if err != nil {
			p.Counts[coll] = -1 // collezione non leggibile
			continue
		}
		p.Counts[coll] = n
	}
	owners := map[string]int{}
	_ = cl.Entities(ctx, almapi.Query{Domain: dom, Project: proj, Collection: "runs", Filter: since, Fields: []string{"id", "owner"}, Limit: 50000},
		func(e almapi.Entity) (bool, error) {
			if o := strings.TrimSpace(e["owner"]); o != "" {
				owners[o]++
			}
			return false, nil
		})
	prefix := sourcePrefix(in.Integration, dom, proj)
	err = s.imp.db.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		q := testsql.New(tx)
		for login, n := range owners {
			u := PreviewUser{Login: login, Runs: n}
			m, err := q.MatchMemberByLogin(ctx, login)
			if err == nil {
				u.Member, u.MemberSug = &m.ID, m.DisplayName
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			p.Users = append(p.Users, u)
		}
		sort.Slice(p.Users, func(i, j int) bool {
			return p.Users[i].Runs > p.Users[j].Runs || p.Users[i].Runs == p.Users[j].Runs && p.Users[i].Login < p.Users[j].Login
		})
		have, err := q.ImportedCounts(ctx, prefix)
		if err != nil {
			return err
		}
		cases, runs := have.Cases, have.Runs
		p.Existing["cases"], p.Existing["runs"] = int(cases), int(runs)
		return nil
	})
	return p, err
}

func runsFilter(cl *almapi.Client, from string) string {
	if from = strings.TrimSpace(from); from == "" {
		return ""
	}
	return `execution-date[>="` + from + `"]`
}

func sourcePrefix(integration, domain, project string) string {
	return "alm:" + integration + "/" + domain + "/" + project + "/"
}

// StartImport registra una migrazione e la avvia in background.
func (s *Service) StartImport(ctx context.Context, tx pgx.Tx, tenantID string, actor engine.Actor, in ImportInput) (*ImportView, error) {
	if !canImport(actor) {
		return nil, engine.ErrForbidden
	}
	if err := s.requireImporter(); err != nil {
		return nil, err
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	dom, proj, sp, app, err := s.validateImportTarget(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	q := testsql.New(tx)
	busy, err := q.ImportBusy(ctx, testsql.ImportBusyParams{Integration: in.Integration, Domain: dom, Project: proj})
	if err != nil {
		return nil, err
	}
	if busy {
		return nil, engine.InvalidCode("validation.testing.alm_busy", "project", "c'è già una migrazione in corso per questo progetto")
	}
	opts, err := json.Marshal(in.Options)
	if err != nil {
		return nil, err
	}
	id, err := q.InsertImport(ctx, testsql.InsertImportParams{IntegrationID: in.Integration, Domain: dom, Project: proj, SpaceID: sp.ID,
		ApplicationID: app, Options: opts, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.alm_import.start", EntityType: "alm_import", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Project string `json:"project"`
		Space   string `json:"space"`
	}{dom + "/" + proj, sp.Key}); err != nil {
		return nil, err
	}
	v, err := s.Import(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	s.launch(tenantID, id, actor.MemberID)
	return v, nil
}

// validateImportTarget controlla progetto, spazio, applicazione e opzioni della migrazione, nell'ordine in cui escono gli errori.
func (s *Service) validateImportTarget(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ImportInput) (dom, proj string, sp SpaceInfo, app *string, err error) {
	dom, proj, err = splitProject(in.Project)
	if err != nil {
		return "", "", sp, nil, err
	}
	if err := checkProject(ctx, tx, in.Integration, dom, proj); err != nil {
		return "", "", sp, nil, err
	}
	sp, r, err := s.spaceOf(ctx, tx, actor, in.Space)
	if err != nil {
		return "", "", sp, nil, err
	}
	if !r.Write {
		return "", "", sp, nil, engine.ErrForbidden
	}
	if err := ensureCaseType(ctx, tx, sp.ID); err != nil {
		return "", "", sp, nil, err
	}
	if strings.TrimSpace(in.Application) != "" {
		a, err := s.appOf(ctx, tx, actor, in.Application)
		if err != nil {
			return "", "", sp, nil, err
		}
		app = &a.ID
	}
	if in.Options.HistoryFrom != "" {
		if _, err := time.Parse(time.DateOnly, in.Options.HistoryFrom); err != nil {
			return "", "", sp, nil, engine.DateInvalid("history_from", "data non valida (AAAA-MM-GG)")
		}
	}
	for login, m := range in.Options.Users {
		if m == "" {
			delete(in.Options.Users, login)
			continue
		}
		if err := checkMember(ctx, tx, m); err != nil {
			return "", "", sp, nil, err
		}
	}
	return dom, proj, sp, app, nil
}

// launch avvia il lavoro dopo il commit della transazione che l'ha registrato (aspetta che la
// riga sia visibile).
func (s *Service) launch(tenantID, id, member string) {
	im := s.imp
	im.mu.Lock()
	if im.run[id] {
		im.mu.Unlock()
		return
	}
	im.run[id] = true
	im.mu.Unlock()
	im.wg.Add(1)
	go func() {
		defer im.wg.Done()
		defer func() {
			im.mu.Lock()
			delete(im.run, id)
			im.mu.Unlock()
		}()
		ctx := context.Background()
		for range 50 {
			var ok bool
			_ = im.db.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) (err error) {
				ok, err = testsql.New(tx).ImportIsPending(ctx, id)
				return err
			})
			if ok {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err := s.runImport(ctx, tenantID, id, member); err != nil {
			im.log.Warn("migrazione da ALM", "migrazione", id, "errore", err)
		}
	}()
}

// ResumeImports riprende le migrazioni rimaste in coda o interrotte (all'avvio del server).
func (s *Service) ResumeImports(ctx context.Context) {
	if s.imp == nil || s.imp.db == nil {
		return
	}
	jobs, err := testsql.New(s.imp.db.Owner).ListPendingImports(ctx)
	if err != nil {
		s.imp.log.Warn("migrazioni da ALM da riprendere", "errore", err)
		return
	}
	for _, j := range jobs {
		s.launch(j.TenantID, j.ID, j.Member)
	}
}

// CancelImport ferma una migrazione in corso alla fine del lotto che sta scrivendo.
func (s *Service) CancelImport(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ImportView, error) {
	v, err := s.Import(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if v.Status != "queued" && v.Status != "running" {
		return nil, engine.InvalidCode("validation.testing.alm_not_running", "import", "la migrazione non è in corso")
	}
	if err := testsql.New(tx).CancelImport(ctx, v.ID); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.alm_import.cancel", EntityType: "alm_import", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Import(ctx, tx, actor, v.ID)
}

// RetryImport rimette in coda una migrazione finita (anche per aggiungere ciò che è cambiato).
func (s *Service) RetryImport(ctx context.Context, tx pgx.Tx, tenantID string, actor engine.Actor, id string) (*ImportView, error) {
	if err := s.requireImporter(); err != nil {
		return nil, err
	}
	v, err := s.Import(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if v.Status == "queued" || v.Status == "running" {
		return nil, engine.InvalidCode("validation.testing.alm_busy", "import", "la migrazione è già in corso")
	}
	if err := testsql.New(tx).RequeueImport(ctx, v.ID); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.alm_import.retry", EntityType: "alm_import", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	s.launch(tenantID, v.ID, actor.MemberID)
	return s.Import(ctx, tx, actor, v.ID)
}

// rollbackRemoved conta ciò che l'annullamento di una migrazione ha tolto, per il registro.
type rollbackRemoved struct {
	Bugs    int64 `json:"bugs"`
	Defects int64 `json:"defects"`
	Runs    int64 `json:"runs"`
	Sets    int64 `json:"sets"`
	Cases   int64 `json:"cases"`
	Folders int64 `json:"folders"`
}

// RollbackImport toglie tutto ciò che la migrazione del progetto ha scritto: esecuzioni, test
// set, difetti e cartelle si cancellano; casi e bug nati dalla migrazione si cancellano come
// elementi (restano nella storia).
func (s *Service) RollbackImport(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ImportView, error) {
	v, err := s.Import(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if v.Status == "queued" || v.Status == "running" {
		return nil, engine.InvalidCode("validation.testing.alm_busy", "import", "ferma prima la migrazione in corso")
	}
	prefix := sourcePrefix(v.Integration, v.Domain, v.Project)
	q := testsql.New(tx)
	var removed rollbackRemoved
	for _, st := range []struct {
		dst *int64
		run func(context.Context, string) (int64, error)
	}{
		{&removed.Bugs, q.RollbackBugs}, {&removed.Defects, q.RollbackDefects}, {&removed.Runs, q.RollbackRuns},
		{&removed.Sets, q.RollbackSets}, {&removed.Cases, q.RollbackCases}, {&removed.Folders, q.RollbackFolders},
	} {
		n, err := st.run(ctx, prefix)
		if err != nil {
			return nil, err
		}
		*st.dst = n
	}
	if err := q.ClearCaseSourceKeys(ctx, prefix); err != nil {
		return nil, err
	}
	if err := q.MarkImportsRolledBack(ctx, testsql.MarkImportsRolledBackParams{Integration: v.Integration, Domain: v.Domain, Project: v.Project}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.alm_import.rollback", EntityType: "alm_import", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Removed rollbackRemoved `json:"removed"`
	}{removed}); err != nil {
		return nil, err
	}
	return s.Import(ctx, tx, actor, v.ID)
}

// ---------------------------------------------------------------------
// Il lavoro
// ---------------------------------------------------------------------

// job è lo stato di una migrazione mentre gira.
type job struct {
	s       *Service
	tenant  string
	id      string
	member  string
	actor   engine.Actor
	cl      *almapi.Client
	cfg     alm.Config
	dom     string
	proj    string
	prefix  string
	space   SpaceInfo
	app     *string
	opts    ImportOptions
	counts  map[string]int
	folders map[string]string // id ALM → cartella di Regia
	cases   map[string]caseRow
	sets    map[string]setRow
	items   map[string]string // id istanza ALM → test_set_items
	itemSet map[string]string // id istanza ALM → test set di Regia
	runSet  map[string]string // id esecuzione ALM → test set di Regia
	pattern *regexp.Regexp
}

type caseRow struct{ id, key, title string }
type setRow struct{ id, change string }

const batchSize = 200

func (j *job) key(coll, id string) string { return j.prefix + coll + "/" + id }

func (j *job) tx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return j.s.imp.db.InTenant(ctx, j.tenant, db.TenantOpts{Member: j.member}, fn)
}

var errCancelled = errors.New("migrazione annullata")

// progress salva fase e numeri e dice se la migrazione è stata annullata.
func (j *job) progress(ctx context.Context, phase string) error {
	raw, _ := json.Marshal(j.counts)
	var status string
	if err := j.tx(ctx, func(tx pgx.Tx) (err error) {
		status, err = testsql.New(tx).SaveImportProgress(ctx, testsql.SaveImportProgressParams{ID: j.id, Phase: phase, Counts: raw})
		return err
	}); err != nil {
		return err
	}
	if status == "cancelled" {
		return errCancelled
	}
	return nil
}

func (s *Service) runImport(ctx context.Context, tenantID, id, member string) error {
	j := &job{s: s, tenant: tenantID, id: id, member: member, counts: map[string]int{}, folders: map[string]string{}, cases: map[string]caseRow{},
		sets: map[string]setRow{}, items: map[string]string{}, itemSet: map[string]string{}, runSet: map[string]string{}}
	var integration string
	var spaceID string
	var raw []byte
	if err := j.tx(ctx, func(tx pgx.Tx) error {
		row, err := testsql.New(tx).StartImportRun(ctx, id)
		if err != nil {
			return err
		}
		integration, j.dom, j.proj, spaceID, j.app, raw = row.IntegrationID, row.Domain, row.Project, row.SpaceID, row.ApplicationID, row.Options
		j.actor = engine.Actor{MemberID: member, Permissions: []string{rbac.ElementRead, rbac.ElementWrite, PermWrite, PermExecute}}
		j.space, _, err = s.spaceOf(ctx, tx, engine.Actor{MemberID: member, Permissions: []string{"*"}}, spaceID)
		return err
	}); err != nil {
		return err
	}
	_ = json.Unmarshal(raw, &j.opts)
	j.prefix = sourcePrefix(integration, j.dom, j.proj)
	finish := func(status, msg string) error {
		raw, _ := json.Marshal(j.counts)
		return j.tx(context.WithoutCancel(ctx), func(tx pgx.Tx) error {
			return testsql.New(tx).FinishImport(ctx, testsql.FinishImportParams{ID: id, Status: status, Message: msg, Counts: raw})
		})
	}
	cl, cfg, err := s.imp.src.Session(ctx, tenantID, integration)
	if err != nil {
		return finish("failed", "accesso ad ALM non riuscito: "+err.Error())
	}
	defer cl.Logout(context.WithoutCancel(ctx))
	j.cl, j.cfg = cl, cfg
	pat := cfg.ChangePattern
	if pat == "" {
		pat = alm.DefaultChangePattern
	}
	if j.pattern, err = regexp.Compile(pat); err != nil {
		j.pattern = regexp.MustCompile(alm.DefaultChangePattern)
	}
	steps := []struct {
		phase string
		fn    func(context.Context) error
		on    bool
	}{
		{"folders", j.importFolders, true},
		{"cases", j.importCases, true},
		{"steps", j.importDesignSteps, true},
		{"sets", j.importSets, true},
		{"items", j.importItems, true},
		{"runs", j.importRuns, j.opts.Runs},
		{"run_steps", j.importRunSteps, j.opts.Runs && j.opts.RunSteps},
		{"defects", j.importDefects, j.opts.Defects},
		{"attachments", j.importAttachments, true},
	}
	for _, st := range steps {
		if !st.on {
			continue
		}
		if err := j.progress(ctx, st.phase); err != nil {
			if errors.Is(err, errCancelled) {
				return finish("cancelled", "")
			}
			return finish("failed", err.Error())
		}
		if err := st.fn(ctx); err != nil {
			if errors.Is(err, errCancelled) {
				return finish("cancelled", "")
			}
			var ve *engine.ValidationError
			msg := err.Error()
			if errors.As(err, &ve) {
				msg = ve.Error()
			}
			return finish("failed", fmt.Sprintf("fase %s: %s", st.phase, msg))
		}
	}
	return finish("done", "")
}

// read legge tutta una collezione (nessun limite di 5000: la migrazione vuole tutto).
func (j *job) read(ctx context.Context, coll, filter string, fields []string, each func(almapi.Entity) error) error {
	return j.cl.Entities(ctx, almapi.Query{Domain: j.dom, Project: j.proj, Collection: coll, Filter: filter, Fields: fields, OrderBy: "id[ASC]", Limit: 1 << 30},
		func(e almapi.Entity) (bool, error) { return false, each(e) })
}

// batches scrive le entità a lotti, una transazione per lotto, con il controllo
// dell'annullamento fra un lotto e l'altro.
func (j *job) batches(ctx context.Context, phase string, list []almapi.Entity, fn func(tx pgx.Tx, e almapi.Entity) error) error {
	for start := 0; start < len(list); start += batchSize {
		end := min(start+batchSize, len(list))
		if err := j.tx(ctx, func(tx pgx.Tx) error {
			for _, e := range list[start:end] {
				if err := fn(tx, e); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if err := j.progress(ctx, phase); err != nil {
			return err
		}
	}
	return nil
}

func (j *job) all(ctx context.Context, coll, filter string, fields []string) ([]almapi.Entity, error) {
	out := []almapi.Entity{}
	err := j.read(ctx, coll, filter, fields, func(e almapi.Entity) error { out = append(out, e); return nil })
	return out, err
}

// ---- Cartelle del Test Plan -------------------------------------------------------------

func (j *job) importFolders(ctx context.Context) error {
	list, err := j.all(ctx, "test-folders", "", []string{"id", "name", "parent-id"})
	if err != nil {
		return err
	}
	byID := map[string]almapi.Entity{}
	for _, e := range list {
		byID[e["id"]] = e
	}
	// La radice «Subject» (e le cartelle senza genitore) non diventano cartelle: i loro figli
	// stanno al primo livello del piano.
	isRoot := func(e almapi.Entity) bool {
		p := e["parent-id"]
		_, hasParent := byID[p]
		return !hasParent && (p == "" || p == "0" || p == "1" || strings.EqualFold(e["name"], "Subject"))
	}
	depth := func(e almapi.Entity) int {
		d := 0
		for cur := e; d < 50; d++ {
			p, ok := byID[cur["parent-id"]]
			if !ok {
				break
			}
			cur = p
		}
		return d
	}
	sort.SliceStable(list, func(a, b int) bool { return depth(list[a]) < depth(list[b]) })
	return j.batches(ctx, "folders", list, func(tx pgx.Tx, e almapi.Entity) error {
		if isRoot(e) {
			return nil
		}
		var parent *string
		if pid, ok := j.folders[e["parent-id"]]; ok {
			parent = &pid
		}
		name := strings.ReplaceAll(strings.TrimSpace(e["name"]), "/", "-")
		if name == "" {
			name = "ALM " + e["id"]
		}
		name = truncate(name, maxFolderLen)
		key := j.key("test-folders", e["id"])
		q := testsql.New(tx)
		id, err := q.ImportedFolderByKey(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			// Una cartella di Regia con lo stesso nome nello stesso punto si adotta.
			id, err = q.FolderByNameAt(ctx, testsql.FolderByNameAtParams{SpaceID: j.space.ID, ParentID: parent, Name: name})
			if err == nil {
				err = q.AdoptFolder(ctx, testsql.AdoptFolderParams{ID: id, SourceKey: key})
			} else if errors.Is(err, pgx.ErrNoRows) {
				id, err = q.InsertImportedFolder(ctx, testsql.InsertImportedFolderParams{SpaceID: j.space.ID, ParentID: parent, Name: name, SourceKey: key})
				j.counts["folders"]++
			}
		}
		if err != nil {
			return err
		}
		j.folders[e["id"]] = id
		return nil
	})
}

// ---- Casi di test -------------------------------------------------------------------------

func (j *job) importCases(ctx context.Context) error {
	list, err := j.all(ctx, "tests", "", []string{"id", "name", "parent-id", "subtype-id", "status", "description"})
	if err != nil {
		return err
	}
	return j.batches(ctx, "cases", list, func(tx pgx.Tx, e almapi.Entity) error {
		key := j.key("tests", e["id"])
		q := testsql.New(tx)
		row, err := q.ImportedCaseByKey(ctx, key)
		if err == nil {
			// Già importato: dopo la migrazione il caso si cura in Regia, non si sovrascrive.
			j.cases[e["id"]] = caseRow{id: row.ID, key: sqlval.Deref(row.Ref), title: row.Title}
			j.counts["cases_existing"]++
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		title := truncate(strings.TrimSpace(e["name"]), 500)
		if title == "" {
			title = "ALM " + e["id"]
		}
		el, err := j.s.eng.Create(ctx, tx, j.actor, engine.CreateInput{SpaceKey: j.space.Key, TypeKey: CaseType, Title: title, BodyText: htmlText(e["description"]), DeferStart: true})
		if err != nil {
			return err
		}
		kind := KindManual
		if sub := strings.ToUpper(strings.TrimSpace(e["subtype-id"])); sub != "" && sub != "MANUAL" {
			kind = KindAutomated
		}
		var folder *string
		if f, ok := j.folders[e["parent-id"]]; ok {
			folder = &f
		}
		if err := q.InsertImportedCaseExt(ctx, testsql.InsertImportedCaseExtParams{ID: el.ID, FolderID: folder, ApplicationID: j.app, Kind: kind, SourceKey: key}); err != nil {
			return err
		}
		if _, err := j.s.eng.StartProcess(ctx, tx, j.actor, el); err != nil {
			return err
		}
		// Lo stato di ALM diventa la fase: Ready = pronto, Repair/Review = in revisione.
		to := ""
		switch strings.ToLower(strings.TrimSpace(e["status"])) {
		case "ready", "pronto":
			to = "Pronto"
		case "repair", "review", "in revisione":
			to = "In revisione"
		}
		if to != "" {
			if err := q.SavepointPhase(ctx); err != nil {
				return err
			}
			if _, err := j.s.eng.Transition(ctx, tx, j.actor, el.ID, to, "", engine.TransitionOpts{System: true}); err != nil {
				if err := q.RollbackToPhase(ctx); err != nil {
					return err
				}
			} else if err := q.ReleasePhase(ctx); err != nil {
				return err
			}
		}
		j.cases[e["id"]] = caseRow{id: el.ID, key: el.Key, title: el.Title}
		j.counts["cases"]++
		return nil
	})
}

// ---- Passi dei casi -------------------------------------------------------------------------

func (j *job) importDesignSteps(ctx context.Context) error {
	byTest := map[string][]almapi.Entity{}
	if err := j.read(ctx, "design-steps", "", []string{"id", "parent-id", "step-order", "description", "expected"}, func(e almapi.Entity) error {
		if _, ok := j.cases[e["parent-id"]]; ok {
			byTest[e["parent-id"]] = append(byTest[e["parent-id"]], e)
		}
		return nil
	}); err != nil {
		return err
	}
	tests := make([]almapi.Entity, 0, len(byTest))
	for id := range byTest {
		tests = append(tests, almapi.Entity{"id": id})
	}
	sort.Slice(tests, func(a, b int) bool { return tests[a]["id"] < tests[b]["id"] })
	return j.batches(ctx, "steps", tests, func(tx pgx.Tx, t almapi.Entity) error {
		c := j.cases[t["id"]]
		q := testsql.New(tx)
		state, err := q.CaseStepsState(ctx, c.id)
		if err != nil {
			return err
		}
		cur, version := state.Steps, state.StepsVersion
		if string(cur) != "[]" && version > 1 {
			return nil // già scritti o cambiati in Regia: non si toccano
		}
		ds := byTest[t["id"]]
		sort.SliceStable(ds, func(a, b int) bool { return atoi(ds[a]["step-order"]) < atoi(ds[b]["step-order"]) })
		steps := []Step{}
		for _, d := range ds {
			act := truncate(htmlText(d["description"]), maxStepText)
			if act == "" {
				act = "—"
			}
			steps = append(steps, Step{Action: act, Expected: truncate(htmlText(d["expected"]), maxStepText)})
		}
		if len(steps) > maxSteps {
			steps = steps[:maxSteps]
			j.counts["steps_truncated"]++
		}
		raw, err := json.Marshal(steps)
		if err != nil {
			return err
		}
		if string(raw) == string(cur) {
			return nil
		}
		if err := q.SetCaseStepsRaw(ctx, testsql.SetCaseStepsRawParams{ID: c.id, Steps: raw}); err != nil {
			return err
		}
		if err := q.UpsertCaseVersionSteps(ctx, testsql.UpsertCaseVersionStepsParams{CaseID: c.id, Version: version, Steps: raw, CreatedBy: sqlval.OptionalString(j.member)}); err != nil {
			return err
		}
		j.counts["steps"] += len(steps)
		return nil
	})
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// ---- Test set e test pianificati -----------------------------------------------------------

func (j *job) importSets(ctx context.Context) error {
	folders := map[string]almapi.Entity{}
	if err := j.read(ctx, "test-set-folders", "", []string{"id", "name", "parent-id"}, func(e almapi.Entity) error { folders[e["id"]] = e; return nil }); err != nil {
		return err
	}
	path := func(id string) string {
		parts := []string{}
		for cur, n := folders[id], 0; cur != nil && n < 50; cur, n = folders[cur["parent-id"]], n+1 {
			if cur["name"] != "" && cur["name"] != "Root" {
				parts = append([]string{cur["name"]}, parts...)
			}
		}
		return strings.Join(parts, " / ")
	}
	fields := []string{"id", "name", "parent-id", "status"}
	changeField := ""
	if j.cfg.ChangeSource == "" || j.cfg.ChangeSource == alm.ChangeTestSetField {
		changeField = j.cfg.ChangeField
		if changeField == "" {
			changeField = alm.DefaultChangeField
		}
		fields = append(fields, changeField)
	}
	list, err := j.all(ctx, "test-sets", "", fields)
	if err != nil && changeField != "" {
		// Il campo del change potrebbe non esistere nel progetto: si riprova senza.
		changeField = ""
		list, err = j.all(ctx, "test-sets", "", fields[:4])
	}
	if err != nil {
		return err
	}
	return j.batches(ctx, "sets", list, func(tx pgx.Tx, e almapi.Entity) error {
		change := ""
		switch {
		case changeField != "":
			change = strings.ToUpper(j.pattern.FindString(e[changeField]))
		case j.cfg.ChangeSource == alm.ChangeTestSetName:
			change = strings.ToUpper(j.pattern.FindString(e["name"]))
		}
		name := truncate(strings.TrimSpace(e["name"]), 300)
		if name == "" {
			name = "ALM " + e["id"]
		}
		id, err := testsql.New(tx).UpsertImportedSet(ctx, testsql.UpsertImportedSetParams{SourceKey: j.key("test-sets", e["id"]), ExternalID: e["id"],
			Project: j.dom + "/" + j.proj, Name: name, Folder: path(e["parent-id"]), ChangeNumber: change, ApplicationID: j.app,
			Url: j.link("TestLabModule-000000004243046514", "test-set", e["id"])})
		if err != nil {
			return err
		}
		j.sets[e["id"]] = setRow{id: id, change: change}
		j.counts["sets"]++
		return nil
	})
}

func (j *job) importItems(ctx context.Context) error {
	cycles := map[string]string{}   // id ciclo → nome
	cycleRel := map[string]string{} // id ciclo → id release
	releases := map[string]string{}
	_ = j.read(ctx, "releases", "", []string{"id", "name"}, func(e almapi.Entity) error { releases[e["id"]] = e["name"]; return nil })
	_ = j.read(ctx, "release-cycles", "", []string{"id", "name", "parent-id"}, func(e almapi.Entity) error {
		cycles[e["id"]], cycleRel[e["id"]] = e["name"], e["parent-id"]
		return nil
	})
	list, err := j.all(ctx, "test-instances", "", []string{"id", "cycle-id", "test-id", "status", "exec-date", "exec-time", "assign-rcyc"})
	if err != nil {
		return err
	}
	setCycle := map[string]string{}
	return j.batches(ctx, "items", list, func(tx pgx.Tx, e almapi.Entity) error {
		set, ok := j.sets[e["cycle-id"]]
		if !ok {
			return nil
		}
		c, hasCase := j.cases[e["test-id"]]
		var caseID *string
		testKey, testName := "ALM "+e["test-id"], ""
		if hasCase {
			caseID, testKey, testName = &c.id, c.key, c.title
		}
		var last *time.Time
		if e["exec-date"] != "" {
			last = j.cl.ParseTime(strings.TrimSpace(e["exec-date"] + " " + e["exec-time"]))
		}
		q := testsql.New(tx)
		id, err := q.UpsertImportedItem(ctx, testsql.UpsertImportedItemParams{TestSetID: set.id, SourceKey: j.key("test-instances", e["id"]), TestCaseID: caseID,
			TestKey: testKey, TestName: testName, Status: alm.NormStatus(e["status"]), RawStatus: e["status"], LastRunAt: last, Position: int32(atoi(e["id"]))})
		if err != nil {
			return err
		}
		j.items[e["id"]] = id
		j.itemSet[e["id"]] = set.id
		j.counts["items"]++
		if rc := e["assign-rcyc"]; rc != "" && setCycle[set.id] == "" {
			setCycle[set.id] = rc
			if err := q.SetSetCycle(ctx, testsql.SetSetCycleParams{ID: set.id, Cycle: cycles[rc], Release: releases[cycleRel[rc]]}); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---- Esecuzioni ----------------------------------------------------------------------------

func (j *job) importRuns(ctx context.Context) error {
	list, err := j.all(ctx, "runs", runsFilter(j.cl, j.opts.HistoryFrom),
		[]string{"id", "name", "cycle-id", "testcycl-id", "test-id", "status", "execution-date", "execution-time", "duration", "owner"})
	if err != nil {
		return err
	}
	return j.batches(ctx, "runs", list, func(tx pgx.Tx, e almapi.Entity) error {
		var setID, itemID, caseID *string
		if s, ok := j.sets[e["cycle-id"]]; ok {
			setID = &s.id
			j.runSet[e["id"]] = s.id
		}
		if it, ok := j.items[e["testcycl-id"]]; ok {
			itemID = &it
		}
		testKey, name := "ALM "+e["test-id"], e["name"]
		if c, ok := j.cases[e["test-id"]]; ok {
			caseID, testKey, name = &c.id, c.key, c.title
		}
		at := j.cl.ParseTime(strings.TrimSpace(e["execution-date"] + " " + e["execution-time"]))
		var dur *int32
		if d, err := strconv.Atoi(strings.TrimSpace(e["duration"])); err == nil && d >= 0 {
			d32, err := sqlval.Int32(d)
			if err != nil {
				return err
			}
			dur = &d32
		}
		owner := strings.TrimSpace(e["owner"])
		var member, tester *string
		if m, ok := j.opts.Users[owner]; ok && m != "" {
			member = &m
		} else if owner != "" {
			t := truncate(owner, 120)
			tester = &t
		}
		if err := testsql.New(tx).UpsertImportedRun(ctx, testsql.UpsertImportedRunParams{SourceKey: j.key("runs", e["id"]), TestSetID: setID, ItemID: itemID,
			TestCaseID: caseID, TestKey: testKey, Name: name, Status: alm.NormStatus(e["status"]), RawStatus: e["status"], At: at, Duration: dur, Tester: tester,
			MemberID: member, Url: j.link("TestLabModule-000000004243046514", "run", e["id"])}); err != nil {
			return err
		}
		j.counts["runs"]++
		return nil
	})
}

func (j *job) importRunSteps(ctx context.Context) error {
	// I passi si leggono per gruppi di esecuzioni importate: tutti i passi del progetto
	// potrebbero essere milioni.
	var ids []string
	if err := j.tx(ctx, func(tx pgx.Tx) (err error) {
		ids, err = testsql.New(tx).ImportedRunIDs(ctx, j.prefix)
		return err
	}); err != nil {
		return err
	}
	sort.Slice(ids, func(a, b int) bool { return atoi(ids[a]) < atoi(ids[b]) })
	for start := 0; start < len(ids); start += 100 {
		group := ids[start:min(start+100, len(ids))]
		var steps []almapi.Entity
		if err := j.read(ctx, "run-steps", almapi.IDs("parent-id", group),
			[]string{"id", "parent-id", "step-order", "description", "expected", "actual", "status", "execution-date", "execution-time"},
			func(e almapi.Entity) error { steps = append(steps, e); return nil }); err != nil {
			return err
		}
		byRun := map[string][]almapi.Entity{}
		for _, st := range steps {
			byRun[st["parent-id"]] = append(byRun[st["parent-id"]], st)
		}
		if err := j.tx(ctx, func(tx pgx.Tx) error {
			for runID, list := range byRun {
				q := testsql.New(tx)
				rid, err := q.ImportedRunByKey(ctx, j.key("runs", runID))
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				if err != nil {
					return err
				}
				if err := q.DeleteRunSteps(ctx, rid); err != nil {
					return err
				}
				sort.SliceStable(list, func(a, b int) bool { return atoi(list[a]["step-order"]) < atoi(list[b]["step-order"]) })
				for n, st := range list {
					status := stepStatusOf(st["status"])
					at := j.cl.ParseTime(strings.TrimSpace(st["execution-date"] + " " + st["execution-time"]))
					if err := q.InsertImportedRunStep(ctx, testsql.InsertImportedRunStepParams{RunID: rid, Position: int32(n + 1), Action: truncate(htmlText(st["description"]), maxStepText),
						Expected: truncate(htmlText(st["expected"]), maxStepText), Status: status, Actual: truncate(htmlText(st["actual"]), 20000), At: at}); err != nil {
						return err
					}
					j.counts["run_steps"]++
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if err := j.progress(ctx, "run_steps"); err != nil {
			return err
		}
	}
	return nil
}

// stepStatusOf traduce l'esito di un passo di ALM.
func stepStatusOf(s string) string {
	switch alm.NormStatus(s) {
	case "passed":
		return "passed"
	case "failed":
		return "failed"
	case "blocked":
		return "blocked"
	case "na":
		return "na"
	}
	return "no_run"
}

// ---- Difetti -------------------------------------------------------------------------------

var priorityOf = map[string]string{"critical": "Bloccante", "high": "Alta", "medium": "Normale", "low": "Bassa"}

func (j *job) importDefects(ctx context.Context) error {
	links := j.defectLinks(ctx)
	closed := closedDefectStatuses(j.cfg.DefectClosed)
	list, err := j.all(ctx, "defects", "", []string{"id", "name", "status", "severity", "description"})
	if err != nil {
		return err
	}
	priorities := map[string]bool{}
	if err := j.tx(ctx, func(tx pgx.Tx) error {
		names, err := bugPriorities(ctx, tx)
		for _, n := range names {
			priorities[n] = true
		}
		return err
	}); err != nil {
		return err
	}
	return j.batches(ctx, "defects", list, func(tx pgx.Tx, e almapi.Entity) error {
		return j.importDefect(ctx, tx, e, links, closed, priorities)
	})
}

// defectLinks legge i legami dei difetti e li porta ai test set di Regia (difetto → test set).
func (j *job) defectLinks(ctx context.Context) map[string][]string {
	links := map[string][]string{}
	_ = j.read(ctx, "defect-links", "", []string{"id", "first-endpoint-id", "second-endpoint-id", "second-endpoint-type"}, func(e almapi.Entity) error {
		var set string
		switch e["second-endpoint-type"] {
		case "run":
			set = j.runSet[e["second-endpoint-id"]]
		case "test-set", "cycle":
			set = j.sets[e["second-endpoint-id"]].id
		case "test-instance", "testcycl":
			set = j.itemSet[e["second-endpoint-id"]] // l'istanza porta al suo test set
		}
		if set != "" {
			links[e["first-endpoint-id"]] = append(links[e["first-endpoint-id"]], set)
		}
		return nil
	})
	return links
}

// closedDefectStatuses elenca gli stati che chiudono un difetto; senza configurazione sono «closed» e «rejected».
func closedDefectStatuses(cfg []string) map[string]bool {
	closed := map[string]bool{}
	for _, c := range cfg {
		closed[strings.ToLower(strings.TrimSpace(c))] = true
	}
	if len(closed) == 0 {
		closed["closed"], closed["rejected"] = true, true
	}
	return closed
}

// importDefect registra un difetto di ALM: se è ancora aperto e nuovo continua in Regia come bug.
func (j *job) importDefect(ctx context.Context, tx pgx.Tx, e almapi.Entity, links map[string][]string, closed, priorities map[string]bool) error {
	sets := links[e["id"]]
	changes := []string{}
	for _, sid := range sets {
		for _, s := range j.sets {
			if s.id == sid && s.change != "" && !containsS(changes, s.change) {
				changes = append(changes, s.change)
			}
		}
	}
	open := !closed[strings.ToLower(strings.TrimSpace(e["status"]))]
	sev := alm.NormSeverity(e["severity"])
	key := j.key("defects", e["id"])
	q := testsql.New(tx)
	var elementID *string
	// Senza riga già importata (o senza errore leggibile) il difetto si tratta come nuovo.
	existing, _ := q.ImportedDefectElement(ctx, key)
	if open && existing == nil {
		bugID, err := j.createDefectBug(ctx, tx, e, sev, priorities)
		if err != nil {
			return err
		}
		elementID = bugID
	} else if existing != nil {
		elementID = existing
	}
	if err := q.UpsertImportedDefect(ctx, testsql.UpsertImportedDefectParams{SourceKey: key, ExternalID: e["id"], Project: j.dom + "/" + j.proj, Summary: e["name"],
		Status: e["status"], Open: open, Severity: sev, RawSeverity: e["severity"], TestSetIds: uuids(sets), ChangeNumbers: changes, ElementID: elementID,
		Url: j.link("DefectsModule-000000003649890581", "defect", e["id"])}); err != nil {
		return err
	}
	if elementID != nil && len(sets) > 0 {
		// Il bug è verificato dai casi delle esecuzioni che l'hanno trovato.
		if err := q.LinkDefectToFailedCases(ctx, testsql.LinkDefectToFailedCasesParams{Relation: RelVerifies, BugID: *elementID,
			MemberID: sqlval.OptionalString(j.member), TestSetIds: uuids(sets)}); err != nil {
			return err
		}
	}
	j.counts["defects"]++
	return nil
}

// createDefectBug apre il bug di un difetto ancora aperto; se la validazione lo rifiuta lo salta e lo conta, e restituisce nil.
func (j *job) createDefectBug(ctx context.Context, tx pgx.Tx, e almapi.Entity, sev string, priorities map[string]bool) (*string, error) {
	fields := map[string]any{}
	if p := priorityOf[sev]; priorities[p] {
		fields["priorita"] = p
	}
	title := truncate(strings.TrimSpace(e["name"]), 500)
	if title == "" {
		title = "ALM " + e["id"]
	}
	body := htmlText(e["description"])
	if body != "" {
		body += "\n\n"
	}
	body += "ALM: " + j.dom + "/" + j.proj + " #" + e["id"]
	bug, err := j.s.eng.Create(ctx, tx, j.actor, engine.CreateInput{SpaceKey: j.space.Key, TypeKey: "bug", Title: title, BodyText: body, Fields: fields})
	if err != nil {
		var ve *engine.ValidationError
		if !errors.As(err, &ve) {
			return nil, err
		}
		j.counts["bugs_skipped"]++
		return nil, nil
	}
	j.counts["bugs"]++
	return &bug.ID, nil
}

func containsS(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func uuids(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// ---- Allegati --------------------------------------------------------------------------------

// Link è un allegato rimasto in ALM.
type Link struct {
	Name string `json:"name"`
	Size int    `json:"size"`
	URL  string `json:"url"`
}

func (j *job) importAttachments(ctx context.Context) error {
	list, err := j.all(ctx, "attachments", `parent-type["test" or "run"]`, []string{"id", "name", "parent-id", "parent-type", "file-size"})
	if err != nil {
		// Gli allegati sono un di più: una collezione negata non ferma la migrazione.
		j.counts["attachments_unreadable"] = 1
		return nil
	}
	byParent := map[string][]Link{}
	for _, e := range list {
		l := Link{Name: e["name"], Size: atoi(e["file-size"]), URL: j.cl.BaseURL() + "/rest/domains/" + url.PathEscape(j.dom) + "/projects/" + url.PathEscape(j.proj) +
			"/" + e["parent-type"] + "s/" + url.PathEscape(e["parent-id"]) + "/attachments/" + url.PathEscape(e["name"])}
		byParent[e["parent-type"]+"/"+e["parent-id"]] = append(byParent[e["parent-type"]+"/"+e["parent-id"]], l)
	}
	keys := make([]almapi.Entity, 0, len(byParent))
	for k := range byParent {
		keys = append(keys, almapi.Entity{"k": k})
	}
	sort.Slice(keys, func(a, b int) bool { return keys[a]["k"] < keys[b]["k"] })
	return j.batches(ctx, "attachments", keys, func(tx pgx.Tx, e almapi.Entity) error {
		typ, id, _ := strings.Cut(e["k"], "/")
		raw, err := json.Marshal(byParent[e["k"]])
		if err != nil {
			return err
		}
		var n int64
		q := testsql.New(tx)
		switch typ {
		case "test":
			c, ok := j.cases[id]
			if !ok {
				return nil
			}
			n, err = q.SetCaseLinks(ctx, testsql.SetCaseLinksParams{ID: c.id, Links: raw})
		case "run":
			n, err = q.SetRunLinks(ctx, testsql.SetRunLinksParams{SourceKey: j.key("runs", id), Links: raw})
		default:
			return nil
		}
		if err != nil {
			return err
		}
		if n > 0 {
			j.counts["attachments"] += len(byParent[e["k"]])
		}
		return nil
	})
}

// link è il collegamento «td://» all'interfaccia di ALM.
func (j *job) link(module, entityType, id string) string {
	u, err := url.Parse(j.cfg.BaseURL)
	if err != nil {
		return ""
	}
	return "td://" + j.proj + "." + j.dom + "." + u.Host + u.Path + "/" + module + "?EntityType=" + entityType + "&EntityID=" + id
}

// ---- Testo dall'HTML di ALM -------------------------------------------------------------------

var (
	reBreak = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/tr|/h[1-6])\s*/?>`)
	reItem  = regexp.MustCompile(`(?i)<\s*li[^>]*>`)
	reTag   = regexp.MustCompile(`<[^>]*>`)
	reSpace = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reLines = regexp.MustCompile(`\n{3,}`)
)

// htmlText toglie l'HTML dei campi di ALM (descrizioni, passi) e tiene gli a capo.
func htmlText(s string) string {
	if s == "" {
		return ""
	}
	s = reBreak.ReplaceAllString(s, "\n")
	s = reItem.ReplaceAllString(s, "\n- ")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = reSpace.ReplaceAllString(s, " ")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	s = strings.Join(lines, "\n")
	s = reLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
