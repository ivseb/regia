package api

import (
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
		actors, err = auditActors(r.Context(), tx, items)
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
	_ = cw.Write([]string{"seq", "data", "azione", "tipo_oggetto", "id_oggetto", "autore", "dettagli"})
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
		_ = cw.Write([]string{strconv.FormatInt(it.Seq, 10), it.At.Format(time.RFC3339), csvCellSafe(it.Action), csvCellSafe(it.EntityType), id, csvCellSafe(who), csvCellSafe(string(detail))})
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
