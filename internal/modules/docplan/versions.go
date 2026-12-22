package docplan

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/platform/sqlval"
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
	Code string `json:"code"`
	// Params dipende dal codice (nome, campi, prima e dopo…): sono dati liberi per la frase dell'interfaccia, restano una mappa.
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
	v, err := docplansql.New(tx).CurrentVersion(ctx)
	return int(v), err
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
	q := docplansql.New(tx)
	if cur == 0 {
		rb, sb := before.json()
		if err := q.InsertInitialVersion(ctx, docplansql.InsertInitialVersionParams{Rows: rb, Settings: sb}); err != nil {
			return err
		}
		cur = 1
	}
	ra, sa := after.json()
	var rf *int32
	if restoredFrom > 0 {
		// restored_from arriva dall'utente: la colonna è a 32 bit, un numero più grande non si salva.
		if restoredFrom > math.MaxInt32 {
			return fmt.Errorf("restored_from fuori intervallo: %d", restoredFrom)
		}
		v := int32(restoredFrom)
		rf = &v
	}
	return q.InsertVersion(ctx, docplansql.InsertVersionParams{Version: int32(cur + 1), Rows: ra, Settings: sa, CreatedBy: sqlval.OptionalString(actor.MemberID), RestoredFrom: rf})
}

// History: la versione in vigore e le precedenti, dalla più recente.
func (s *Service) History(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Version, error) {
	// La configurazione non è lavoro di un'unità: la legge chi legge gli elementi anche solo di alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	list, err := docplansql.New(tx).History(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Version, 0, len(list))
	for _, r := range list {
		v := Version{Version: int(r.Version), At: r.CreatedAt, By: r.CreatedBy}
		if r.RestoredFrom != nil {
			n := int(*r.RestoredFrom)
			v.RestoredFrom = &n
		}
		if err := json.Unmarshal(r.Rows, &v.Rows); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(r.Settings, &v.Settings); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if len(out) > 0 {
		out[0].Current = true
	}
	return out, nil
}

// previewRows confronta le righe proposte con quelle in vigore: aggiunte e modifiche vanno in out; restituisce le righe nuove per chiave, quelle toccate e l'ordine proposto.
func previewRows(out *Preview, byKey map[string]Row, rows []Row) (next map[string]Row, touched, order []string) {
	next = map[string]Row{}
	for _, r := range rows {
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
	return next, touched, order
}

// previewRemoved elenca le righe in vigore che il pacchetto non ha più (si archiviano: i documenti già nati restano) e l'ordine di quelle attive.
func previewRemoved(out *Preview, current []Row, next map[string]Row, touched []string) (newTouched, oldOrder []string) {
	for _, r := range current {
		if r.Archived {
			continue
		}
		oldOrder = append(oldOrder, r.Key)
		if _, ok := next[r.Key]; !ok {
			out.Changes = append(out.Changes, Change{Code: "row_removed", Params: map[string]any{"name": displayName(r)}})
			touched = append(touched, r.Key)
		}
	}
	return touched, oldOrder
}

// keepKeys tiene, nell'ordine dato, solo le chiavi presenti in entrambe le mappe.
func keepKeys(keys []string, a, b map[string]Row) []string {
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

// previewSettings aggiunge le differenze tra le impostazioni in vigore e quelle proposte.
func previewSettings(out *Preview, cur Settings, in *Settings) {
	space := strings.ToUpper(strings.TrimSpace(in.SpaceKey))
	if space != cur.SpaceKey {
		out.Changes = append(out.Changes, Change{Code: "settings_changed", Params: map[string]any{"field": "space", "before": cur.SpaceKey, "after": space}})
	}
	gm := in.GateMode
	if gm == "" {
		gm = GateBlock
	}
	if gm != cur.GateMode {
		out.Changes = append(out.Changes, Change{Code: "settings_changed", Params: map[string]any{"field": "gate", "before": cur.GateMode, "after": gm}})
	}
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
	next, touched, order := previewRows(out, byKey, in.Rows)
	touched, oldOrder := previewRemoved(out, cur.Rows, next, touched)
	// L'ordine si confronta solo tra le righe che c'erano e restano.
	if a, b := keepKeys(oldOrder, byKey, next), keepKeys(order, byKey, next); len(a) > 1 && !slices.Equal(a, b) {
		out.Changes = append(out.Changes, Change{Code: "order_changed"})
	}
	if in.Settings != nil {
		previewSettings(out, cur.Settings, in.Settings)
	}
	if len(touched) > 0 {
		n, err := docplansql.New(tx).CountExistingDocs(ctx, touched)
		if err != nil {
			return nil, err
		}
		out.Existing = int(n)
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
