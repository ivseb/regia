package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// GET /api/v1/audit/export: i risultati del Registro di audit in CSV, con gli stessi filtri (azione, area, tipo,
// oggetto, autore, date) e lo stesso permesso della lista (audit.read). Dal più recente, fino a auditExportMax righe:
// oltre il tetto il file si ferma e l'intestazione X-Regia-Truncated lo dice (simulazione Voltaria, F83).
const auditExportMax = 20000

func (s *Server) auditExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	f, ok := auditFilters(w, r)
	if !ok {
		return
	}
	var items []auditEntry
	var actors map[string]string
	var elems map[string][2]string
	truncated := false
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var before *int64
		const page = 1000
		for len(items) < auditExportMax {
			var rows pgx.Rows
			var err error
			if f.prefixes != nil {
				rows, err = tx.Query(r.Context(), "select * from audit_search_area($1, $2, $3, $4, $5, $6, $7, $8, $9, null, null)",
					before, page, f.action, f.entityType, f.entity, f.actor, f.from, f.to, f.prefixes)
			} else {
				rows, err = tx.Query(r.Context(), "select * from audit_search($1, $2, $3, $4, $5, $6, $7, $8)",
					before, page, f.action, f.entityType, f.entity, f.actor, f.from, f.to)
			}
			if err != nil {
				return err
			}
			got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[auditEntry])
			if err != nil {
				return err
			}
			items = append(items, got...)
			if len(got) < page {
				break
			}
			last := got[len(got)-1].Seq
			before = &last
			if len(items) >= auditExportMax {
				truncated = true
			}
		}
		var err error
		if actors, err = auditActors(r.Context(), tx, items); err != nil {
			return err
		}
		elems, err = auditElements(r.Context(), tx, items)
		return err
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="registro-di-audit-`+time.Now().Format("2006-01-02")+`.csv"`)
	if truncated {
		w.Header().Set("X-Regia-Truncated", strconv.Itoa(auditExportMax))
	}
	_, _ = w.Write([]byte("\xEF\xBB\xBF")) // BOM: Excel legge l'UTF-8
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"seq", "data", "azione", "tipo_oggetto", "id_oggetto", "autore", "dettagli", "chiave_oggetto", "titolo_oggetto"})
	for _, it := range items {
		who := ""
		if it.ActorMemberID != nil {
			who = actors[*it.ActorMemberID]
		}
		id := ""
		if it.EntityID != nil {
			id = *it.EntityID
		}
		detail, _ := json.Marshal(it.Payload)
		el := elems[id] // chiave e titolo, quando l'oggetto è un elemento visibile a chi esporta
		_ = cw.Write([]string{strconv.FormatInt(it.Seq, 10), it.At.Format(time.RFC3339), csvCellSafe(it.Action), csvCellSafe(it.EntityType), id, csvCellSafe(who), csvCellSafe(string(detail)), csvCellSafe(el[0]), csvCellSafe(el[1])})
	}
	cw.Flush()
}

// csvCellSafe neutralizza le formule dei fogli di calcolo (=, +, -, @ in testa).
func csvCellSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// auditElements risolve gli identificativi degli oggetti che sono elementi (id -> chiave e titolo): il CSV li
// affianca all'UUID. Gli oggetti di altro tipo, o non visibili a chi esporta, restano senza chiave né titolo.
func auditElements(ctx context.Context, tx pgx.Tx, items []auditEntry) (map[string][2]string, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, it := range items {
		if it.EntityID != nil && !seen[*it.EntityID] {
			seen[*it.EntityID] = true
			ids = append(ids, *it.EntityID)
		}
	}
	out := map[string][2]string{}
	if len(ids) == 0 {
		return out, nil
	}
	// Un identificativo che non è un UUID non è un elemento: il cast si fa solo su quelli ben formati.
	valid := ids[:0:0]
	for _, id := range ids {
		if len(id) == 36 {
			valid = append(valid, id)
		}
	}
	rows, err := tx.Query(ctx, "select id::text, coalesce(ref, ''), title from elements where id::text = any($1)", valid)
	if err != nil {
		return nil, err
	}
	var id, key, title string
	_, err = pgx.ForEachRow(rows, []any{&id, &key, &title}, func() error {
		out[id] = [2]string{key, title}
		return nil
	})
	return out, err
}
