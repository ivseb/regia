package board

import (
	"encoding/json"

	"regia/internal/modules/work/core"
)

// laneSQL è la corsia di una card e i join che servono a calcolarla: la stessa regola di boardScan.scan.
var laneSQL = map[string]struct{ expr, join string }{
	"assignee": {expr: `coalesce(e.assignee_id::text, '')`},
	"priority": {expr: `coalesce(e.fields->>'` + core.FieldPriority + `', '')`},
	"epic": {expr: `coalesce(case when pt.key = 'epic' then p.id::text end, case when gt.key = 'epic' then gp.id::text end, '')`, join: `
		left join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = e.tenant_id and p.id = e.parent_id
		left join element_types pt on pt.tenant_id = p.tenant_id and pt.id = p.type_id
		left join elements gp on (gp.confidential_root_id is null or conf_viewer_ok(gp.confidential_root_id)) and gp.tenant_id = p.tenant_id and gp.id = p.parent_id
		left join element_types gt on gt.tenant_id = gp.tenant_id and gt.id = gp.type_id`},
}

// laneTotals sono le card di ogni corsia dalla classifica della board, una volta sola: le porta la prima riga.
const laneTotals = `case when row_number() over (order by col, rn) = 1 then
	(select jsonb_object_agg(lane, n)::text from (select lane, count(*) as n from ranked group by lane) l) end`

// addLanes legge i totali delle corsie di una board paginata. In memoria c'è solo la prima pagina di ogni colonna: chi ha
// card solo nelle pagine dopo si segna fra le persone e gli epic da mostrare, altrimenti le sue card arriverebbero senza
// una corsia in cui stare.
func (b *boardScan) addLanes(totals *string) error {
	if totals == nil {
		return nil
	}
	if err := json.Unmarshal([]byte(*totals), &b.lanes); err != nil {
		return err
	}
	for key := range b.lanes {
		switch {
		case key == "":
		case b.st.Swimlane == "assignee":
			b.members[key] = true
		case b.st.Swimlane == "epic":
			b.epics[key] = true
		}
	}
	return nil
}
