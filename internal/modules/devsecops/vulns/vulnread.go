package vulns

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
)

// AllVulns legge in una volta sola tutte le vulnerabilità del filtro, nell'ordine dell'elenco. Serve a chi le compone
// tutte: a pagine, conteggio e ordinamento si rifarebbero a ogni pagina e il tempo crescerebbe col quadrato. Non dice
// dove girano né quali aggiornamenti le toccano: chi mostra una pagina usa ListVulns.
func (s *Service) AllVulns(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) ([]VulnItem, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	where, args := fl.Where(1, actor.MemberID, false, now, pol.SoonDays)
	fl.Offset = 0
	return readVulns(ctx, tx, fl, where, args, math.MaxInt32, now)
}

// readVulns legge le prime limit vulnerabilità dopo fl.Offset fra quelle di where, nell'ordine scelto.
func readVulns(ctx context.Context, tx pgx.Tx, fl VulnFilter, where string, args []any, limit int, now time.Time) ([]VulnItem, error) {
	order := vulnOrder(fl.Sort)
	rows, err := tx.Query(ctx, "select "+VulnCols+VulnFrom+" where "+where+" order by "+order+", f.id limit "+strconv.Itoa(limit)+" offset "+strconv.Itoa(max(fl.Offset, 0)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VulnItem{}
	for rows.Next() {
		v, err := ScanVuln(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, fillExtras(ctx, tx, out)
}

// vulnOrder è l'ordine dell'elenco: senza una scelta, prima le scadenze più vicine e poi le più gravi.
func vulnOrder(sort string) string {
	const severity = "case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc"
	const rest = ", f.first_seen, f.cve, f.service_id::text, f.package"
	switch sort {
	case "severity":
		return severity + ", f.due_at nulls last" + rest
	case "age":
		return "f.first_seen, f.cve"
	case "application":
		return "ae.title nulls last, f.due_at nulls last"
	default:
		return "f.due_at nulls last, " + severity + rest
	}
}
