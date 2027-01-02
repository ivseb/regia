package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/testmgmt/internal/testsql"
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

// setRow è un ciclo letto: accepted dice che la sua accettazione è chiesta o firmata, quindi un esito diverso la fa decadere.
type setRow struct {
	id, change string
	accepted   bool
}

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
