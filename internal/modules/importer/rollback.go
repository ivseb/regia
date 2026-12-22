package importer

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Annullamento: si elimina ciò che l'import ha creato, se dopo nessuno l'ha toccato.
//   - Un elemento creato dall'import resta se è cambiato dopo (versione diversa da quella
//     scritta), se un import successivo l'ha aggiornato, o se ha commenti, ore o allegati
//     aggiunti in Regia.
//   - Commenti e ore dell'import si eliminano anche dagli elementi che restano (salvo i
//     commenti modificati).
//   - Campi, opzioni, tipi di relazione, membro «importato», spazio e team si eliminano solo
//     se nessuno li usa più.
// Gli aggiornamenti fatti a elementi che esistevano già non si annullano.

// RollbackReport è l'esito di un annullamento: quanto è stato eliminato e quanto è rimasto perché
// toccato dopo l'import. NotReverted conta gli elementi già esistenti che l'import aveva solo aggiornato.
type RollbackReport struct {
	Deleted      int  `json:"deleted"`
	Kept         int  `json:"kept"`
	KeptModified int  `json:"kept_modified"`
	KeptUpdated  int  `json:"kept_updated"` // aggiornati da un import successivo
	Comments     int  `json:"comments"`
	Worklogs     int  `json:"worklogs"`
	Relations    int  `json:"relations"`
	Fields       int  `json:"fields"`
	Options      int  `json:"options"`
	SpaceDeleted bool `json:"space_deleted"`
	NotReverted  int  `json:"not_reverted"` // elementi esistenti aggiornati: restano come li ha lasciati l'import
}

// Rollback avvia l'annullamento in background.
func (s *Service) Rollback(ctx context.Context, tenantID string, actor engine.Actor, runID string) (*Run, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	var out *Run
	err := s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		status, _, hb, err := lockRun(ctx, tx, runID)
		if err != nil {
			return err
		}
		interrupted := status == "running" && (hb == nil || time.Since(*hb) > staleAfter)
		if status != "done" && status != "failed" && !interrupted {
			return engine.InvalidCode("validation.importer.rollback_status", "status", "si annullano solo gli import completati o interrotti")
		}
		running, err := importsql.New(tx).CountOtherRunningImports(ctx, importsql.CountOtherRunningImportsParams{Target: Target, ID: runID})
		if err != nil {
			return err
		}
		if running > 0 {
			return engine.InvalidCode("validation.importer.import_running", "status", "c'è un import in corso: aspetta che finisca")
		}
		if err := importsql.New(tx).MarkRunRollingBack(ctx, importsql.MarkRunRollingBackParams{ID: runID, Progress: jsonb(Progress{Phase: "rolling_back"})}); err != nil {
			return err
		}
		out, err = s.run(ctx, tx, runID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if err := s.rollback(s.ctx, tenantID, runID, actor); err != nil && s.ctx.Err() == nil {
			s.log.Error("annullamento dell'import fallito", "run", runID, "errore", err)
			_ = s.db.InTenant(context.Background(), tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
				return importsql.New(tx).FailRollbackRun(context.Background(), importsql.FailRollbackRunParams{ID: runID, Message: "annullamento non riuscito: " + err.Error()})
			})
		}
	}()
	return out, nil
}

func (s *Service) rollback(ctx context.Context, tenantID, runID string, actor engine.Actor) error {
	rep := &RollbackReport{}
	inTx := func(fn func(tx pgx.Tx) error) error { return s.db.InTenant(ctx, tenantID, db.TenantOpts{}, fn) }
	var candidates []string
	if err := inTx(func(tx pgx.Tx) error {
		var err error
		candidates, err = collectRollbackCandidates(ctx, tx, runID, rep)
		return err
	}); err != nil {
		return err
	}
	rep.Kept = rep.KeptModified + rep.KeptUpdated
	// I figli prima dei genitori non serve: parent_id diventa null da solo. Si elimina a lotti.
	for i := 0; i < len(candidates); i += 500 {
		batch := candidates[i:min(i+500, len(candidates))]
		if err := inTx(func(tx pgx.Tx) error {
			n, err := deleteElements(ctx, tx, batch)
			rep.Deleted += n
			rep.Kept += len(batch) - n
			if err != nil {
				return err
			}
			return importsql.New(tx).UpdateRunProgress(ctx, importsql.UpdateRunProgressParams{ID: runID,
				Progress: jsonb(Progress{Phase: "rolling_back", Done: i + len(batch), Total: len(candidates)})})
		}); err != nil {
			return err
		}
	}
	return inTx(func(tx pgx.Tx) error {
		return finishRollback(ctx, tx, runID, actor, rep, len(candidates))
	})
}

// collectRollbackCandidates separa gli elementi da eliminare da quelli che si tengono perché cambiati dopo l'import.
func collectRollbackCandidates(ctx context.Context, tx pgx.Tx, runID string, rep *RollbackReport) ([]string, error) {
	var candidates []string
	// Elementi creati da questo import: si tengono quelli cambiati dopo.
	q := importsql.New(tx)
	rows, err := q.ListRollbackCandidates(ctx, runID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		switch r.Why {
		case "updated":
			rep.KeptUpdated++
		case "modified":
			rep.KeptModified++
		default:
			candidates = append(candidates, r.TargetID)
		}
	}
	n, err := q.CountRewrittenElements(ctx, runID)
	rep.NotReverted = int(n)
	return candidates, err
}

// finishRollback toglie commenti, ore, relazioni e configurazione dell'import e chiude la corsa nel registro.
func finishRollback(ctx context.Context, tx pgx.Tx, runID string, actor engine.Actor, rep *RollbackReport, total int) error {
	// Commenti, ore e relazioni dell'import sugli elementi che restano, tranne quelli degli
	// elementi riscritti da un import successivo (che ne ha preso il posto).
	q := importsql.New(tx)
	n, err := q.DeleteImportedComments(ctx, runID)
	if err != nil {
		return err
	}
	rep.Comments = int(n)
	if n, err = q.DeleteImportedWorkLogs(ctx, runID); err != nil {
		return err
	}
	rep.Worklogs = int(n)
	if n, err = q.DeleteImportedRelations(ctx, runID); err != nil {
		return err
	}
	rep.Relations = int(n)
	if err := q.RemoveImportedAttachments(ctx, runID); err != nil {
		return err
	}
	// Le chiavi d'origine degli oggetti che non ci sono più.
	if err := q.DeleteOrphanOrigins(ctx, runID); err != nil {
		return err
	}
	if err := dropCreatedConfiguration(ctx, tx, q, runID, rep); err != nil {
		return err
	}
	var report Report
	raw, err := q.GetRunReport(ctx, runID)
	if err != nil {
		return err
	}
	_ = json.Unmarshal(raw, &report)
	report.Rollback = rep
	if err := q.FinishRollback(ctx, importsql.FinishRollbackParams{ID: runID, Report: jsonb(report),
		Progress: jsonb(Progress{Phase: "rolled_back", Done: total, Total: total})}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "import.rollback", EntityType: "import_run", EntityID: runID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		rollbackPayload{Deleted: rep.Deleted, Kept: rep.Kept, Comments: rep.Comments, Worklogs: rep.Worklogs})
}

// dropCreatedConfiguration elimina gli oggetti di configurazione creati dall'import, se nessuno li usa.
func dropCreatedConfiguration(ctx context.Context, tx pgx.Tx, q *importsql.Queries, runID string, rep *RollbackReport) error {
	// Oggetti di configurazione creati dall'import, se nessuno li usa.
	objs, err := q.ListCreatedConfiguration(ctx, runID)
	if err != nil {
		return err
	}
	for _, o := range objs {
		ok, err := deleteIfUnused(ctx, tx, o.Kind, o.TargetID)
		if err != nil {
			return err
		}
		if ok {
			switch o.Kind {
			case "field":
				rep.Fields++
			case "option":
				rep.Options++
			case "space":
				rep.SpaceDeleted = true
			}
		}
	}
	return nil
}

// deleteElements elimina gli elementi (con valori, commenti, relazioni e ore). Se un vincolo
// lo impedisce (es. voci di costo registrate a mano) si prova uno per uno e quelli bloccati restano.
func deleteElements(ctx context.Context, tx pgx.Tx, ids []string) (int, error) {
	del := func(tx pgx.Tx, ids []string) (int, error) {
		q := importsql.New(tx)
		if err := q.DeleteElementWorkLogs(ctx, ids); err != nil {
			return 0, err
		}
		if err := q.DeleteElementActivities(ctx, ids); err != nil {
			return 0, err
		}
		n, err := q.DeleteImportedElements(ctx, ids)
		return int(n), err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return 0, err
	}
	n, err := del(sp, ids)
	if err == nil {
		return n, sp.Commit(ctx)
	}
	_ = sp.Rollback(ctx)
	total := 0
	for _, id := range ids {
		sp, err := tx.Begin(ctx)
		if err != nil {
			return total, err
		}
		n, err := del(sp, []string{id})
		if err != nil {
			_ = sp.Rollback(ctx)
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// deleteIfUnused elimina un oggetto di configurazione creato dall'import se non è usato.
func deleteIfUnused(ctx context.Context, tx pgx.Tx, kind, id string) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	q := importsql.New(sp)
	var n int64
	switch kind {
	case "option":
		n, err = q.DeleteUnusedOption(ctx, id)
	case "field":
		n, err = q.DeleteUnusedField(ctx, id)
	case "relation_type":
		n, err = q.DeleteUnusedRelationType(ctx, id)
	case "member":
		n, err = q.DeleteUnusedMember(ctx, id)
	case "space":
		n, err = q.DeleteUnusedSpace(ctx, id)
	case "team":
		n, err = q.DeleteUnusedTeam(ctx, id)
	default:
		_ = sp.Rollback(ctx)
		return false, errors.New("tipo di oggetto sconosciuto: " + kind)
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		return false, nil // usato altrove (vincolo): resta
	}
	if kind == "field" {
		// Con il campo se ne va anche il suo insieme di valori: conta il campo.
		exists, err := q.FieldDefExists(ctx, id)
		if err != nil {
			_ = sp.Rollback(ctx)
			return false, err
		}
		return !exists, sp.Commit(ctx)
	}
	return n > 0, sp.Commit(ctx)
}
