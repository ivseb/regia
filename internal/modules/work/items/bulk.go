package items

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/modules/work/teams"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Comandi in blocco: la stessa azione su
// più elementi di lavoro, dalla board, dal backlog e dalle liste. Ogni elemento è una
// unità: se un comando è bloccato (gate del processo, ruoli, motivazione, campo non valido)
// quell'elemento resta com'era, con il motivo, e gli altri proseguono. Il tutto in una
// transazione, con audit, anteprima (dry_run, annullata a fine corsa) e annullamento
// dell'ultimo comando di ciascuno.

// Tipi di comando.
const (
	BulkPhase  = "phase"  // value = nome della fase
	BulkAssign = "assign" // value = id del membro ("" = nessuno)
	BulkField  = "field"  // field = chiave del campo, raw = valore (vuoto = svuota)
	BulkLabels = "labels" // add e remove
	BulkSprint = "sprint" // value = chiave dello sprint ("" o "backlog" = backlog)
	BulkDelete = "delete"
)

// BulkCommand è un comando. Label è il testo per il riepilogo (nome della persona, dello sprint…).
type BulkCommand struct {
	Kind    string   `json:"kind"`
	Value   string   `json:"value"`
	Field   string   `json:"field"`
	Raw     any      `json:"raw"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
	Comment string   `json:"comment"` // motivazione, per i passaggi che la chiedono
	Label   string   `json:"label"`
}

// BulkInput: elementi (id o chiavi) e comandi.
type BulkInput struct {
	IDs          []string      `json:"ids"`
	Commands     []BulkCommand `json:"commands"`
	DryRun       bool          `json:"dry_run"`
	AllOrNothing bool          `json:"all_or_nothing"` // un solo bloccato annulla tutto
	Text         string        `json:"text"`           // il comando scritto, per il riepilogo
}

// BulkItem è l'esito su un elemento.
type BulkItem struct {
	ID      string   `json:"id"`
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Status  string   `json:"status"` // ok | unchanged | blocked
	Changes []string `json:"changes,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

// BulkResult è l'esito del comando.
type BulkResult struct {
	DryRun    bool       `json:"dry_run"`
	Applied   int        `json:"applied"`
	Unchanged int        `json:"unchanged"`
	Blocked   int        `json:"blocked"`
	Items     []BulkItem `json:"items"`
	Summary   string     `json:"summary"`
	CommandID string     `json:"command_id,omitempty"`
}

type bulkChange struct {
	Element string `json:"element"`
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Field   string `json:"field,omitempty"`
	Before  any    `json:"before"`
	After   any    `json:"after"`
}

const maxBulk = 500

// kindOrder: l'ordine in cui si applicano i comandi di un elemento (prima chi assegna, poi
// i campi, per soddisfare i gate di una fase che chiede un assegnatario o un campo).
var kindOrder = map[string]int{BulkAssign: 0, BulkField: 1, BulkLabels: 2, BulkSprint: 3, BulkPhase: 4, BulkDelete: 5}

// Bulk esegue i comandi sugli elementi.
func (s *Service) Bulk(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkInput) (*BulkResult, error) {
	cmds, err := validateBulk(actor, in)
	if err != nil {
		return nil, err
	}

	// Un punto di salvataggio esterno: l'anteprima e «tutto o niente» lo annullano.
	outer, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	res := &BulkResult{DryRun: in.DryRun, Items: make([]BulkItem, 0, len(in.IDs))}
	var changes []bulkChange
	seen := map[string]bool{}
	for _, ref := range in.IDs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		item, ch := s.bulkOne(ctx, outer, actor, ref, cmds)
		switch item.Status {
		case "ok":
			res.Applied++
			changes = append(changes, ch...)
		case "unchanged":
			res.Unchanged++
		default:
			res.Blocked++
		}
		res.Items = append(res.Items, item)
	}
	res.Summary = bulkSummary(cmds, res.Applied)
	if in.DryRun || (in.AllOrNothing && res.Blocked > 0) {
		if err := outer.Rollback(ctx); err != nil {
			return nil, err
		}
		if in.AllOrNothing && res.Blocked > 0 && !in.DryRun {
			res.Applied = 0
			return res, engine.InvalidParams("validation.work.bulk_blocked", "commands", map[string]any{"count": res.Blocked}, "%d elementi bloccati: non è stato cambiato niente", res.Blocked)
		}
		return res, nil
	}
	if res.Applied == 0 {
		return res, outer.Commit(ctx)
	}
	id, err := bulkRecord(ctx, outer, actor, in, cmds, changes, res)
	if err != nil {
		return nil, err
	}
	res.CommandID = id
	return res, outer.Commit(ctx)
}

// validateBulk controlla permessi e comandi e li restituisce nell'ordine di applicazione.
func validateBulk(actor engine.Actor, in BulkInput) ([]BulkCommand, error) {
	if !actor.HasSomewhere("element.write") {
		// Il referente del team lavora sugli elementi del proprio spazio anche con il ruolo di
		// lettura (canWork, controllato elemento per elemento da workItem); eliminare resta a chi
		// può modificare gli elementi.
		if !actor.HasSomewhere("element.read") || slices.ContainsFunc(in.Commands, func(c BulkCommand) bool { return c.Kind == BulkDelete }) {
			return nil, engine.ErrForbidden
		}
	}
	if len(in.IDs) == 0 {
		return nil, engine.Required("ids", "scegli almeno un elemento")
	}
	if len(in.IDs) > maxBulk {
		return nil, engine.InvalidParams("validation.work.bulk_too_many", "ids", map[string]any{"max": maxBulk}, "al massimo %d elementi per volta", maxBulk)
	}
	if len(in.Commands) == 0 {
		return nil, engine.Required("commands", "scrivi almeno un comando")
	}
	cmds := slices.Clone(in.Commands)
	for _, c := range cmds {
		if _, ok := kindOrder[c.Kind]; !ok {
			return nil, engine.InvalidValue("commands", "comando sconosciuto: %q", c.Kind)
		}
		if c.Kind == BulkDelete && len(cmds) > 1 {
			return nil, engine.InvalidCode("validation.work.bulk_delete_alone", "commands", "«elimina» va da solo: non si combina con altri comandi")
		}
		if c.Kind == BulkField && strings.TrimSpace(c.Field) == "" {
			return nil, engine.Required("commands", "indica il campo da impostare")
		}
		if c.Kind == BulkPhase && strings.TrimSpace(c.Value) == "" {
			return nil, engine.Required("commands", "indica la fase")
		}
	}
	sort.SliceStable(cmds, func(i, j int) bool { return kindOrder[cmds[i].Kind] < kindOrder[cmds[j].Kind] })
	return cmds, nil
}

// bulkRecord registra il comando di gruppo (per poterlo annullare) e la traccia nel registro; in caso d'errore annulla il punto di salvataggio.
func bulkRecord(ctx context.Context, outer pgx.Tx, actor engine.Actor, in BulkInput, cmds []BulkCommand, changes []bulkChange, res *BulkResult) (string, error) {
	id := db.NewID()
	rawCmds, _ := json.Marshal(cmds)
	rawChanges, _ := json.Marshal(changes)
	summary := bulkSummary(cmds, res.Applied)
	if err := boardsql.New(outer).InsertBulkCommand(ctx, boardsql.InsertBulkCommandParams{ID: id, MemberID: actor.MemberID, Summary: summary,
		Commands: rawCmds, Changes: rawChanges}); err != nil {
		_ = outer.Rollback(ctx)
		return "", err
	}
	if err := audit.AppendPayload(ctx, outer, audit.Event{Action: "work.bulk", EntityType: "bulk_command", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.BulkAuditDTO{Summary: summary, Text: in.Text, Applied: res.Applied, Blocked: res.Blocked, Unchanged: res.Unchanged}); err != nil {
		_ = outer.Rollback(ctx)
		return "", err
	}
	return id, nil
}

func bulkSummary(cmds []BulkCommand, n int) string {
	parts := make([]string, 0, len(cmds))
	for _, c := range cmds {
		parts = append(parts, describeBulk(c))
	}
	what := "elemento"
	if n != 1 {
		what = "elementi"
	}
	return fmt.Sprintf("%s su %d %s", strings.Join(parts, ", "), n, what)
}

func describeBulk(c BulkCommand) string {
	lab := teams.FirstNonEmpty(c.Label, c.Value)
	switch c.Kind {
	case BulkPhase:
		return "fase " + lab
	case BulkAssign:
		if strings.TrimSpace(c.Value) == "" {
			return "senza assegnatario"
		}
		return "assegna a " + lab
	case BulkField:
		if c.Raw == nil || fmt.Sprint(c.Raw) == "" {
			return "svuota " + teams.FirstNonEmpty(c.Label, c.Field)
		}
		return teams.FirstNonEmpty(c.Label, c.Field) + " " + fmt.Sprint(c.Raw)
	case BulkLabels:
		var p []string
		for _, a := range c.Add {
			p = append(p, "+"+a)
		}
		for _, r := range c.Remove {
			p = append(p, "-"+r)
		}
		return "etichette " + strings.Join(p, " ")
	case BulkSprint:
		if v := strings.TrimSpace(c.Value); v == "" || strings.EqualFold(v, "backlog") {
			return "sprint: backlog"
		}
		return "sprint " + lab
	case BulkDelete:
		return "elimina"
	}
	return c.Kind
}

// bulkOne applica i comandi a un elemento in un punto di salvataggio proprio.
func (s *Service) bulkOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, cmds []BulkCommand) (BulkItem, []bulkChange) {
	item := BulkItem{ID: ref, Key: ref, Status: "blocked"}
	el, actor, err := s.WorkItem(ctx, tx, actor, ref, assignable...)
	if err != nil {
		item.Reason = reasonOf(err)
		return item, nil
	}
	item.ID, item.Key, item.Title = el.ID, el.Key, el.Title
	sp, err := tx.Begin(ctx)
	if err != nil {
		item.Reason = reasonOf(err)
		return item, nil
	}
	var changes []bulkChange
	for _, c := range cmds {
		ch, desc, err := s.bulkApply(ctx, sp, actor, el, c)
		if err != nil {
			_ = sp.Rollback(ctx)
			item.Reason, item.Changes = reasonOf(err), nil
			return item, nil
		}
		if desc != "" {
			item.Changes = append(item.Changes, desc)
			changes = append(changes, ch...)
		}
		// Ricarica: ogni comando può avere cambiato versione e fase.
		if c.Kind != BulkDelete {
			if el, err = s.Eng.Get(ctx, sp, actor, el.ID); err != nil {
				_ = sp.Rollback(ctx)
				item.Reason, item.Changes = reasonOf(err), nil
				return item, nil
			}
		}
	}
	if err := sp.Commit(ctx); err != nil {
		item.Reason = reasonOf(err)
		return item, nil
	}
	for i := range changes {
		changes[i].Key = item.Key
	}
	item.Status = "ok"
	if len(item.Changes) == 0 {
		item.Status = "unchanged"
	}
	return item, changes
}

// reasonOf traduce un errore in un motivo leggibile.
func reasonOf(err error) string {
	var ve *engine.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg
	case errors.Is(err, engine.ErrForbidden):
		return "non hai il permesso di farlo su questo elemento"
	case errors.Is(err, engine.ErrNotFound):
		return "elemento non trovato"
	case errors.Is(err, engine.ErrConflict):
		return "modificato da qualcun altro nel frattempo"
	}
	return "errore imprevisto: " + err.Error()
}

// bulkApply esegue un comando su un elemento e restituisce ciò che è cambiato; desc vuota =
// niente da cambiare.
func (s *Service) bulkApply(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	switch c.Kind {
	case BulkPhase:
		return s.bulkPhase(ctx, tx, actor, el, c)
	case BulkAssign:
		return s.bulkAssign(ctx, tx, actor, el, c)
	case BulkField:
		return s.bulkField(ctx, tx, actor, el, c)
	case BulkLabels:
		return s.bulkLabels(ctx, tx, actor, el, c)
	case BulkSprint:
		return s.bulkSprint(ctx, tx, actor, el, c)
	case BulkDelete:
		return s.bulkDelete(ctx, tx, actor, el, c)
	}
	return nil, "", engine.InvalidValue("commands", "comando sconosciuto: %q", c.Kind)
}

// bulkPhase passa l'elemento alla fase indicata.
func (s *Service) bulkPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	to := strings.TrimSpace(c.Value)
	if strings.EqualFold(el.State, to) {
		return nil, "", nil
	}
	t, err := engine.LoadType(ctx, tx, el.TypeKey)
	if err != nil {
		return nil, "", err
	}
	name := ""
	for _, st := range t.States {
		if strings.EqualFold(st.Name, to) {
			name = st.Name
		}
	}
	if name == "" {
		return nil, "", engine.InvalidParams("validation.work.type_lacks_phase", "phase", map[string]any{"type": strings.ToLower(el.TypeName), "phase": to}, "un elemento %s non ha la fase «%s»", strings.ToLower(el.TypeName), to)
	}
	before := el.State
	if _, err := s.Eng.Transition(ctx, tx, actor, el.ID, name, c.Comment, engine.TransitionOpts{}); err != nil {
		return nil, "", err
	}
	return []bulkChange{{Element: el.ID, Kind: BulkPhase, Before: before, After: name}}, "fase " + before + " → " + name, nil
}

// bulkAssign cambia l'assegnatario.
func (s *Service) bulkAssign(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	member := strings.TrimSpace(c.Value)
	if sqlval.Deref(el.AssigneeID) == member {
		return nil, "", nil
	}
	before := sqlval.Deref(el.AssigneeID)
	if err := s.SetAssigneeOn(ctx, tx, actor, el, member, 0); err != nil {
		return nil, "", err
	}
	return []bulkChange{{Element: el.ID, Kind: BulkAssign, Before: before, After: member}}, "assegnato a " + teams.FirstNonEmpty(c.Label, nameOrNobody(ctx, tx, member)), nil
}

// bulkField imposta un campo scelto dall'utente.
func (s *Service) bulkField(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	key := strings.TrimSpace(c.Field)
	before := el.Fields[key]
	// Il campo è scelto dall'utente: la mappa dei campi personalizzati è dinamica.
	fresh, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Fields: map[string]any{key: c.Raw}, Manual: true})
	if err != nil {
		return nil, "", err
	}
	after := fresh.Fields[key]
	if reflect.DeepEqual(normalizeJSON(before), normalizeJSON(after)) {
		return nil, "", nil
	}
	return []bulkChange{{Element: el.ID, Kind: BulkField, Field: key, Before: before, After: after}},
		teams.FirstNonEmpty(c.Label, key) + " " + shown(after), nil
}

// bulkSprint sposta l'elemento in uno sprint o nel backlog.
func (s *Service) bulkSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	if ok, err := core.MatchesTypes(ctx, tx, el.TypeID, el.TypeKey, []string{core.AnyItem}); err != nil {
		return nil, "", err
	} else if !ok {
		return nil, "", engine.InvalidCode("validation.work.bulk_sprint_types", "sprint", "solo gli elementi di lavoro (non epic né sprint) si pianificano in uno sprint")
	}
	target := strings.TrimSpace(c.Value)
	if strings.EqualFold(target, "backlog") {
		target = ""
	}
	before, err := currentSprint(ctx, tx, el.ID)
	if err != nil {
		return nil, "", err
	}
	if err := s.PlanIn(ctx, tx, actor, el, target); err != nil {
		return nil, "", err
	}
	after, err := currentSprint(ctx, tx, el.ID)
	if err != nil {
		return nil, "", err
	}
	if before == after {
		return nil, "", nil
	}
	desc := "nel backlog"
	if after != "" {
		desc = "sprint " + teams.FirstNonEmpty(c.Label, c.Value)
	}
	return []bulkChange{{Element: el.ID, Kind: BulkSprint, Before: before, After: after}}, desc, nil
}

// bulkDelete elimina l'elemento se non ha figli né ore registrate.
func (s *Service) bulkDelete(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	if !engine.WritesOn(actor, el.UnitID, el.SharedWrite) {
		return nil, "", engine.ErrForbidden
	}
	if el.TypeKey == core.RequestType {
		return nil, "", engine.InvalidCode("validation.work.bulk_delete_requests", "delete", "le richieste non si eliminano in blocco")
	}
	q := boardsql.New(tx)
	facts, err := q.BulkDeleteFacts(ctx, el.ID)
	if err != nil {
		return nil, "", err
	}
	if facts.Children > 0 {
		return nil, "", engine.InvalidParams("validation.work.bulk_delete_children", "delete", map[string]any{"count": int(facts.Children)}, "ha %d elementi figli: eliminali o spostali prima", facts.Children)
	}
	if facts.Logs > 0 {
		return nil, "", engine.InvalidCode("validation.work.bulk_delete_logged", "delete", "ha ore registrate: i costi non si perdono, annullalo invece di eliminarlo")
	}
	if err := q.SoftDeleteElement(ctx, boardsql.SoftDeleteElementParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, "", err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.delete", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.KeyDTO{Key: el.Key}); err != nil {
		return nil, "", err
	}
	return []bulkChange{{Element: el.ID, Kind: BulkDelete}}, "eliminato", nil
}

func nameOrNobody(ctx context.Context, tx pgx.Tx, id string) string {
	if id == "" {
		return "nessuno"
	}
	n, _ := boardsql.New(tx).MemberName(ctx, id)
	return n
}

func shown(v any) string {
	switch x := v.(type) {
	case nil:
		return "svuotato"
	case string:
		return x
	case float64:
		return fmt.Sprint(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// normalizeJSON porta un valore alla forma che ha dopo il giro in JSON, per confrontarlo.
func normalizeJSON(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func currentSprint(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	id, err := boardsql.New(tx).PlannedSprintOf(ctx, boardsql.PlannedSprintOfParams{ElementID: elementID, RelationKey: core.RelPlannedIn})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	return id, nil
}

// bulkLabels aggiunge e toglie etichette (tag condivisi del tenant).
func (s *Service) bulkLabels(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	var added, removed []string
	for _, name := range c.Add {
		name = strings.TrimSpace(strings.TrimPrefix(name, "#"))
		if name == "" {
			continue
		}
		if len(name) > 50 {
			return nil, "", engine.TooLong("labels", 50, "etichetta troppo lunga (massimo 50 caratteri)")
		}
		id, err := tagID(ctx, tx, name, true)
		if err != nil {
			return nil, "", err
		}
		n, err := boardsql.New(tx).AddElementTag(ctx, boardsql.AddElementTagParams{ElementID: el.ID, TagID: id})
		if err != nil {
			return nil, "", err
		}
		if n > 0 {
			added = append(added, name)
		}
	}
	for _, name := range c.Remove {
		name = strings.TrimSpace(strings.TrimPrefix(name, "#"))
		id, err := tagID(ctx, tx, name, false)
		if err != nil {
			return nil, "", err
		}
		if id == "" {
			continue
		}
		n, err := boardsql.New(tx).RemoveElementTag(ctx, boardsql.RemoveElementTagParams{ElementID: el.ID, TagID: id})
		if err != nil {
			return nil, "", err
		}
		if n > 0 {
			removed = append(removed, name)
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil, "", nil
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "labels", added, removed); err != nil {
		return nil, "", err
	}
	var parts []string
	for _, a := range added {
		parts = append(parts, "+"+a)
	}
	for _, r := range removed {
		parts = append(parts, "-"+r)
	}
	return []bulkChange{{Element: el.ID, Kind: BulkLabels, Before: removed, After: added}}, "etichette " + strings.Join(parts, " "), nil
}

// tagID cerca (o crea) l'etichetta condivisa con quel nome.
func tagID(ctx context.Context, tx pgx.Tx, name string, create bool) (string, error) {
	q := boardsql.New(tx)
	id, err := q.SharedTagID(ctx, name)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if !create {
		return "", nil
	}
	nid := db.NewID()
	if err := q.InsertTag(ctx, boardsql.InsertTagParams{ID: nid, Name: name}); err != nil {
		return "", err
	}
	return nid, nil
}
