package docplan

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Versioni del piano documentale (migrazione 0363) e anteprima di «cosa cambia se salvi»: come per «Chi approva»,
// ogni salvataggio conserva il piano com'era, si vede cosa contenevano le versioni e si torna a una precedente.

// Version è una versione del piano nello storico.
type Version struct {
	Version      int        `json:"version"`
	Current      bool       `json:"current"`
	By           *string    `json:"by"` // chi l'ha salvata (nullo per il piano di partenza)
	At           *time.Time `json:"at"`
	RestoredFrom *int       `json:"restored_from"`
	Rows         []Row      `json:"rows"`
	Settings     Settings   `json:"settings"`
}

// Change è una differenza tra il piano in vigore e quello che si sta per salvare: il codice e i parametri li
// trasforma in frase l'interfaccia (row_added, row_removed, row_changed, order_changed, settings_changed).
type Change struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// Preview è «cosa cambia se salvi»: le differenze e quanti documenti già esistenti restano come sono.
type Preview struct {
	Changes  []Change `json:"changes"`
	Existing int      `json:"existing"`
	Version  int      `json:"version"`
}

type planState struct {
	Rows     []Row
	Settings Settings
}

func (p planState) json() ([]byte, []byte) {
	rows := p.Rows
	if rows == nil {
		rows = []Row{}
	}
	r, _ := json.Marshal(rows)
	st, _ := json.Marshal(p.Settings)
	return r, st
}

func sameState(a, b planState) bool {
	ar, as := a.json()
	br, bs := b.json()
	return string(ar) == string(br) && string(as) == string(bs)
}

func (s *Service) state(ctx context.Context, tx pgx.Tx) (planState, error) {
	rows, err := s.loadRows(ctx, tx, true)
	if err != nil {
		return planState{}, err
	}
	st, err := s.loadSettings(ctx, tx)
	return planState{Rows: rows, Settings: st}, err
}

func (s *Service) currentVersion(ctx context.Context, tx pgx.Tx) (int, error) {
	var v int
	err := tx.QueryRow(ctx, `select coalesce(max(version), 0) from document_plan_versions`).Scan(&v)
	return v, err
}

// recordVersion conserva lo stato dopo un salvataggio. Se non c'è ancora nessuna versione conserva prima il piano di
// partenza (before), e non aggiunge nulla se il salvataggio non ha cambiato niente.
func (s *Service) recordVersion(ctx context.Context, tx pgx.Tx, actor engine.Actor, before, after planState, restoredFrom int) error {
	if sameState(before, after) {
		return nil
	}
	cur, err := s.currentVersion(ctx, tx)
	if err != nil {
		return err
	}
	if cur == 0 {
		rb, sb := before.json()
		if _, err := tx.Exec(ctx, `insert into document_plan_versions (tenant_id, version, rows, settings, created_by, created_at)
			values (app_tenant(), 1, $1, $2, null, null)`, rb, sb); err != nil {
			return err
		}
		cur = 1
	}
	ra, sa := after.json()
	var by any
	if actor.MemberID != "" {
		by = actor.MemberID
	}
	var rf any
	if restoredFrom > 0 {
		rf = restoredFrom
	}
	_, err = tx.Exec(ctx, `insert into document_plan_versions (tenant_id, version, rows, settings, created_by, created_at, restored_from)
		values (app_tenant(), $1, $2, $3, $4, now(), $5)`, cur+1, ra, sa, by, rf)
	return err
}

// History: la versione in vigore e le precedenti, dalla più recente.
func (s *Service) History(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Version, error) {
	// La configurazione non è lavoro di un'unità: la legge chi legge gli elementi anche solo di alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	q, err := tx.Query(ctx, `select v.version, v.created_at, m.display_name, v.restored_from, v.rows, v.settings
		from document_plan_versions v left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
		order by v.version desc`)
	if err != nil {
		return nil, err
	}
	defer q.Close()
	out := []Version{}
	for q.Next() {
		var v Version
		var rows, st []byte
		if err := q.Scan(&v.Version, &v.At, &v.By, &v.RestoredFrom, &rows, &st); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rows, &v.Rows); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(st, &v.Settings); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := q.Err(); err != nil {
		return nil, err
	}
	if len(out) > 0 {
		out[0].Current = true
	}
	return out, nil
}

// Preview confronta il piano indicato con quello in vigore. Non scrive niente.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Package) (*Preview, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	cur, err := s.state(ctx, tx)
	if err != nil {
		return nil, err
	}
	ver, err := s.currentVersion(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Preview{Changes: []Change{}, Version: ver}
	byKey := map[string]Row{}
	for _, r := range cur.Rows {
		byKey[r.Key] = r
	}
	next := map[string]Row{}
	var touched, order []string
	for _, r := range in.Rows {
		r.Key = strings.TrimSpace(strings.ToLower(r.Key))
		if r.Key == "" {
			out.Changes = append(out.Changes, Change{Code: "row_added", Params: map[string]any{"name": r.Name}})
			continue
		}
		next[r.Key] = r
		if !r.Archived {
			order = append(order, r.Key)
		}
		old, had := byKey[r.Key]
		if !had {
			out.Changes = append(out.Changes, Change{Code: "row_added", Params: map[string]any{"name": r.Name}})
			continue
		}
		if f := changedFields(old, r); len(f) > 0 {
			out.Changes = append(out.Changes, Change{Code: "row_changed", Params: map[string]any{"name": displayName(r), "fields": f}})
			touched = append(touched, r.Key)
		}
	}
	// Le righe che mancano si archiviano (i documenti già nati restano).
	var oldOrder []string
	for _, r := range cur.Rows {
		if r.Archived {
			continue
		}
		oldOrder = append(oldOrder, r.Key)
		if _, ok := next[r.Key]; !ok {
			out.Changes = append(out.Changes, Change{Code: "row_removed", Params: map[string]any{"name": displayName(r)}})
			touched = append(touched, r.Key)
		}
	}
	// L'ordine si confronta solo tra le righe che c'erano e restano.
	keep := func(keys []string, a, b map[string]Row) []string {
		var o []string
		for _, k := range keys {
			_, inA := a[k]
			_, inB := b[k]
			if inA && inB {
				o = append(o, k)
			}
		}
		return o
	}
	if a, b := keep(oldOrder, byKey, next), keep(order, byKey, next); len(a) > 1 && !slices.Equal(a, b) {
		out.Changes = append(out.Changes, Change{Code: "order_changed"})
	}
	if in.Settings != nil {
		space := strings.ToUpper(strings.TrimSpace(in.Settings.SpaceKey))
		if space != cur.Settings.SpaceKey {
			out.Changes = append(out.Changes, Change{Code: "settings_changed", Params: map[string]any{"field": "space", "before": cur.Settings.SpaceKey, "after": space}})
		}
		gm := in.Settings.GateMode
		if gm == "" {
			gm = GateBlock
		}
		if gm != cur.Settings.GateMode {
			out.Changes = append(out.Changes, Change{Code: "settings_changed", Params: map[string]any{"field": "gate", "before": cur.Settings.GateMode, "after": gm}})
		}
	}
	if len(touched) > 0 {
		if err := tx.QueryRow(ctx, `select count(*) from ext_deliverable d
			join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
			where d.internal and d.status <> 'cancelled' and d.plan_row_key = any($1)`, touched).Scan(&out.Existing); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func displayName(r Row) string {
	if r.Name != "" {
		return r.Name
	}
	return r.Key
}

// changedFields: quali parti della riga sono diverse (nomi per l'interfaccia).
func changedFields(a, b Row) []string {
	var f []string
	add := func(diff bool, name string) {
		if diff {
			f = append(f, name)
		}
	}
	add(a.Name != strings.TrimSpace(b.Name), "name")
	add(a.Condition != strings.TrimSpace(b.Condition), "condition")
	add(a.Phase != strings.TrimSpace(b.Phase), "phase")
	add(a.AuthorRole != b.AuthorRole || a.AuthorGroup != strings.TrimSpace(b.AuthorGroup), "author")
	add(a.ReviewerRole != b.ReviewerRole, "reviewer")
	add(a.ApproverRole != b.ApproverRole || a.ApproverGroup != strings.TrimSpace(b.ApproverGroup), "approver")
	add(a.Template != strings.TrimSpace(b.Template), "template")
	add(a.Source != strings.TrimSpace(b.Source), "source")
	add(a.Archived != b.Archived, "archived")
	return f
}
