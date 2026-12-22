package importer

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Scrittura degli elementi di un lotto: COPY nelle tabelle temporanee e INSERT … SELECT, storia e chiavi d'origine.

func uid(s string) pgtype.UUID {
	var u pgtype.UUID
	if len(s) != 36 {
		return u
	}
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != 16 {
		return u
	}
	copy(u.Bytes[:], b)
	u.Valid = true
	return u
}

func uidp(s *string) pgtype.UUID {
	if s == nil || *s == "" {
		return pgtype.UUID{}
	}
	return uid(*s)
}

func tsp(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// impElColumns sono le colonne della tabella temporanea imp_el, nell'ordine delle righe copiate.
var impElColumns = []string{"id", "type_id", "number", "title", "body_text", "state_id", "assignee_id", "reporter_id", "parent_id",
	"start_at", "due_at", "resolved_at", "fields", "created_at", "updated_at", "process_version_id"}

// writeIssues scrive un lotto di elementi (nuovi e già importati) con i valori dei campi,
// la voce della storia, le chiavi d'origine e lo sprint.
func (p *plan) writeIssues(ctx context.Context, tx pgx.Tx, runID string, batch []*pIssue, rec *recorder) error {
	if err := importMode(ctx, tx); err != nil {
		return err
	}
	var fresh, old []*pIssue
	for _, pi := range batch {
		if pi.existing {
			old = append(old, pi)
		} else {
			fresh = append(fresh, pi)
		}
	}
	q := importsql.New(tx)
	if err := p.reserveNumbers(ctx, tx, q, fresh); err != nil {
		return err
	}
	if err := p.mergeStoredFields(ctx, q, old); err != nil {
		return err
	}
	// Le tabelle temporanee non esistono nello schema delle migrazioni e si riempiono con COPY:
	// queste istruzioni restano testuali.
	if _, err := tx.Exec(ctx, `create temp table if not exists imp_el (id uuid, type_id uuid, number bigint, title text, body_text text,
		state_id uuid, assignee_id uuid, reporter_id uuid, parent_id uuid, start_at timestamptz, due_at timestamptz, resolved_at timestamptz,
		fields jsonb, created_at timestamptz, updated_at timestamptz, process_version_id uuid) on commit drop;
		create temp table if not exists imp_val (element_id uuid, field_id uuid, ord smallint, v_text text, v_num numeric, v_ts timestamptz, v_ref uuid) on commit drop;
		truncate imp_el, imp_val`); err != nil {
		return err
	}
	var vals [][]any
	addVals := func(pi *pIssue) {
		for _, v := range engine.IndexValues(p.types[pi.typ].defs, pi.fields) {
			vals = append(vals, []any{uid(pi.id), uid(v.FieldID), int16(v.Ord), v.Text, v.Num, tsp(v.TS), uidp(v.Ref)})
		}
	}
	if err := p.insertFresh(ctx, tx, fresh, addVals); err != nil {
		return err
	}
	if err := p.updateOld(ctx, tx, q, old, addVals); err != nil {
		return err
	}
	if len(vals) > 0 {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"imp_val"}, []string{"element_id", "field_id", "ord", "v_text", "v_num", "v_ts", "v_ref"},
			pgx.CopyFromRows(vals)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into element_values (tenant_id, element_id, field_id, ord, v_text, v_num, v_ts, v_ref)
			select app_tenant(), element_id, field_id, ord, v_text, v_num, v_ts, v_ref from imp_val
			on conflict (tenant_id, element_id, field_id, ord) do update set v_text = excluded.v_text, v_num = excluded.v_num, v_ts = excluded.v_ts, v_ref = excluded.v_ref`); err != nil {
			return err
		}
	}
	if err := p.writeHistory(ctx, q, runID, batch); err != nil {
		return err
	}
	if err := p.writeSprintRelations(ctx, q, batch, rec); err != nil {
		return err
	}
	return rec.flush(ctx, tx, runID)
}

// reserveNumbers dà ai nuovi elementi un blocco di numeri per il lotto (quelli d'origine sono già fissati).
func (p *plan) reserveNumbers(ctx context.Context, tx pgx.Tx, q *importsql.Queries, fresh []*pIssue) error {
	need := 0
	for _, pi := range fresh {
		if pi.number == 0 {
			need++
		}
	}
	if need == 0 {
		return nil
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return err
	}
	first, err := q.ReserveSpaceNumbers(ctx, importsql.ReserveSpaceNumbersParams{ID: p.space.id, Count: int64(need)})
	if err != nil {
		return err
	}
	for _, pi := range fresh {
		if pi.number == 0 {
			pi.number = first
			first++
		}
	}
	return nil
}

// mergeStoredFields completa i valori degli elementi da aggiornare con quelli già presenti: i campi non importati restano.
func (p *plan) mergeStoredFields(ctx context.Context, q *importsql.Queries, old []*pIssue) error {
	if len(old) == 0 {
		return nil
	}
	ids := make([]string, len(old))
	for i, pi := range old {
		ids[i] = pi.id
	}
	rows, err := q.LockElementFields(ctx, ids)
	if err != nil {
		return err
	}
	// I campi personalizzati hanno chiavi e tipi decisi dall'utente: restano una mappa.
	cur := map[string]map[string]any{}
	for _, r := range rows {
		var f map[string]any
		if err := json.Unmarshal(r.Fields, &f); err != nil {
			return err
		}
		cur[r.ID] = f
	}
	for _, pi := range old {
		merged := map[string]any{}
		for k, v := range cur[pi.id] {
			merged[k] = v
		}
		for k, v := range pi.fields {
			merged[k] = v
		}
		pi.fields = merged
	}
	return nil
}

// insertFresh scrive gli elementi nuovi: COPY nella tabella temporanea e un solo INSERT … SELECT.
func (p *plan) insertFresh(ctx context.Context, tx pgx.Tx, fresh []*pIssue, addVals func(*pIssue)) error {
	if len(fresh) == 0 {
		return nil
	}
	rows := make([][]any, len(fresh))
	for i, pi := range fresh {
		tt := p.types[pi.typ]
		var pv pgtype.UUID
		if tt.info.Process != nil {
			pv = uid(tt.info.Process.VersionID)
		}
		rows[i] = []any{uid(pi.id), uid(tt.info.ID), pi.number, pi.title, pi.body, uid(pi.state.ID), uidp(pi.assignee), uidp(pi.reporter),
			uidp(pi.parentID), tsp(pi.start), tsp(pi.due), tsp(pi.resolved), pi.fields, pi.created, pi.updated, pv}
		addVals(pi)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"imp_el"}, impElColumns, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	// Legge la tabella temporanea imp_el, che sqlc non conosce: resta testuale.
	_, err := tx.Exec(ctx, `insert into elements (tenant_id, id, space_id, type_id, number, title, body_text, state_id, assignee_id,
			reporter_id, parent_id, start_at, due_at, resolved_at, fields, created_by, updated_by, created_at, updated_at, process_version_id)
			select app_tenant(), id, $1, type_id, number, title, body_text, state_id, assignee_id, reporter_id, parent_id,
			       start_at, due_at, resolved_at, fields, $2, $2, created_at, updated_at, process_version_id
			from imp_el`, p.space.id, uid(p.actor.MemberID))
	return err
}

// updateOld riscrive gli elementi già importati dalla tabella temporanea e ne azzera l'indice tipizzato.
func (p *plan) updateOld(ctx context.Context, tx pgx.Tx, q *importsql.Queries, old []*pIssue, addVals func(*pIssue)) error {
	if len(old) == 0 {
		return nil
	}
	rows := make([][]any, len(old))
	var delIDs []string
	for i, pi := range old {
		rows[i] = []any{uid(pi.id), uid(p.types[pi.typ].info.ID), int64(0), pi.title, pi.body, uid(pi.state.ID), uidp(pi.assignee), uidp(pi.reporter),
			uidp(pi.parentID), tsp(pi.start), tsp(pi.due), tsp(pi.resolved), pi.fields, pi.created, pi.updated, pgtype.UUID{}}
		delIDs = append(delIDs, pi.id)
		addVals(pi)
	}
	if _, err := tx.Exec(ctx, `truncate imp_el`); err != nil {
		return err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"imp_el"}, impElColumns, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	// Legge la tabella temporanea imp_el, che sqlc non conosce: resta testuale.
	rs, err := tx.Query(ctx, `update elements e set title = x.title, body_text = x.body_text, state_id = x.state_id, assignee_id = x.assignee_id,
			reporter_id = coalesce(x.reporter_id, e.reporter_id), parent_id = coalesce(x.parent_id, e.parent_id),
			start_at = coalesce(x.start_at, e.start_at), due_at = coalesce(x.due_at, e.due_at), resolved_at = x.resolved_at,
			fields = x.fields, updated_at = x.updated_at, version = e.version + 1, updated_by = $1
			from imp_el x where e.id = x.id returning e.id::text, e.version`, uid(p.actor.MemberID))
	if err != nil {
		return err
	}
	versions := map[string]int{}
	var id string
	var v int
	if _, err := pgx.ForEachRow(rs, []any{&id, &v}, func() error { versions[id] = v; return nil }); err != nil {
		return err
	}
	for _, pi := range old {
		pi.version = versions[pi.id]
	}
	// L'indice tipizzato si riscrive per i campi dei loro tipi.
	return q.DeleteIndexedValues(ctx, delIDs)
}

// writeHistory scrive la storia (una voce per elemento: «importato da Jira, PROJ-123») e le chiavi d'origine.
func (p *plan) writeHistory(ctx context.Context, q *importsql.Queries, runID string, batch []*pIssue) error {
	var aIDs, aKinds, aAdded, oKeys []string
	var oVers []int32
	for _, pi := range batch {
		// La nota della storia include i dati dell'utente d'origine: chiavi libere, quindi mappa.
		note := map[string]any{"source": p.system, "key": pi.src.Key, "run_id": runID, "status": pi.src.Status}
		for k, v := range pi.userNote {
			note[k] = v
		}
		kind := "created"
		if pi.existing {
			kind = "updated"
		}
		aIDs, aKinds, aAdded = append(aIDs, pi.id), append(aKinds, kind), append(aAdded, string(jsonb(note)))
		oKeys = append(oKeys, pi.src.Key)
		v := int32(1)
		if pi.existing {
			v = int32(pi.version)
		}
		oVers = append(oVers, v)
	}
	if err := q.InsertImportActivities(ctx, importsql.InsertImportActivitiesParams{ActorID: sqlval.OptionalString(p.actor.MemberID),
		ElementIds: aIDs, Kinds: aKinds, Added: aAdded}); err != nil {
		return err
	}
	return q.UpsertElementOrigins(ctx, importsql.UpsertElementOriginsParams{System: p.system, RunID: runID, Keys: oKeys, TargetIds: aIDs, Versions: oVers})
}
