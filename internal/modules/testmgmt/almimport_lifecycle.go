package testmgmt

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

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
	// Una firma è un documento: il ciclo su cui è stata messa non si cancella.
	if accepted, err := q.ImportedSetsWithAcceptance(ctx, prefix); err != nil {
		return nil, err
	} else if accepted > 0 {
		return nil, engine.InvalidParams("validation.testing.import_accepted", "import", i18n.P{"count": accepted},
			"per %d cicli importati è già stata chiesta la firma del business: la migrazione non si annulla", accepted)
	}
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
