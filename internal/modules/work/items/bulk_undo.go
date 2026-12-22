package items

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Annullamento

// LastBulk è l'ultimo comando in blocco dell'attore ancora annullabile.
type LastBulk struct {
	ID        string `json:"id"`
	Summary   string `json:"summary"`
	CreatedAt string `json:"created_at"`
	Elements  int    `json:"elements"`
}

// LastBulk restituisce l'ultimo comando annullabile (non annullato, di meno di un giorno).
func (s *Service) LastBulk(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*LastBulk, error) {
	q := boardsql.New(tx)
	last, err := q.LastBulkCommand(ctx, actor.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l, at := LastBulk{ID: last.ID, Summary: last.Summary}, last.CreatedAt
	undone, err := q.BulkCommandUndoneAt(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	if undone != nil || time.Since(at) > 24*time.Hour {
		return nil, nil
	}
	var ch []bulkChange
	_ = json.Unmarshal(last.Changes, &ch)
	els := map[string]bool{}
	for _, c := range ch {
		els[c.Element] = true
	}
	l.Elements, l.CreatedAt = len(els), at.Format(time.RFC3339)
	return &l, nil
}

// UndoResult è l'esito dell'annullamento.
type UndoResult struct {
	Summary  string     `json:"summary"`
	Restored int        `json:"restored"`
	Skipped  []BulkItem `json:"skipped"`
}

// UndoBulk annulla l'ultimo comando dell'attore. Ciò che è cambiato nel frattempo (un
// altro ha toccato lo stesso valore) non si tocca e si elenca fra i saltati.
func (s *Service) UndoBulk(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*UndoResult, error) {
	last, err := s.LastBulk(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if last == nil {
		return nil, engine.InvalidCode("validation.work.undo_nothing", "command", "non c'è un comando da annullare")
	}
	raw, err := boardsql.New(tx).BulkCommandChanges(ctx, last.ID)
	if err != nil {
		return nil, err
	}
	var changes []bulkChange
	if err := json.Unmarshal(raw, &changes); err != nil {
		return nil, err
	}
	res := &UndoResult{Summary: last.Summary, Skipped: []BulkItem{}}
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		reason, err := s.undoOne(ctx, sp, actor, ch)
		if err != nil || reason != "" {
			_ = sp.Rollback(ctx)
			if err != nil {
				reason = reasonOf(err)
			}
			res.Skipped = append(res.Skipped, BulkItem{ID: ch.Element, Key: ch.Key, Status: "blocked", Reason: reason})
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
		res.Restored++
	}
	if err := boardsql.New(tx).MarkBulkUndone(ctx, last.ID); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "work.bulk.undo", EntityType: "bulk_command", EntityID: last.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.BulkUndoAuditDTO{Restored: res.Restored, Skipped: len(res.Skipped)}); err != nil {
		return nil, err
	}
	return res, nil
}

// undoOne riporta un valore com'era; un motivo non vuoto = saltato.
func (s *Service) undoOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, ch bulkChange) (string, error) {
	if ch.Kind == BulkDelete {
		n, err := boardsql.New(tx).RestoreElement(ctx, boardsql.RestoreElementParams{ID: ch.Element, UpdatedBy: sqlval.OptionalString(actor.MemberID)})
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "già ripristinato", nil
		}
		return "", nil
	}
	el, actor, err := s.WorkItem(ctx, tx, actor, ch.Element, assignable...)
	if err != nil {
		return "", err
	}
	switch ch.Kind {
	case BulkAssign:
		if sqlval.Deref(el.AssigneeID) != toStr(ch.After) {
			return "l'assegnatario è cambiato nel frattempo", nil
		}
		return "", s.SetAssigneeOn(ctx, tx, actor, el, toStr(ch.Before), 0)
	case BulkPhase:
		if !strings.EqualFold(el.State, toStr(ch.After)) {
			return "la fase è cambiata nel frattempo", nil
		}
		_, err := s.Eng.Transition(ctx, tx, actor, el.ID, toStr(ch.Before), "Annullato il comando in blocco", engine.TransitionOpts{})
		return "", err
	case BulkField:
		if !reflect.DeepEqual(normalizeJSON(el.Fields[ch.Field]), normalizeJSON(ch.After)) {
			return "il campo è cambiato nel frattempo", nil
		}
		_, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Fields: map[string]any{ch.Field: ch.Before}})
		return "", err
	case BulkSprint:
		cur, err := currentSprint(ctx, tx, el.ID)
		if err != nil {
			return "", err
		}
		if cur != toStr(ch.After) {
			return "lo sprint è cambiato nel frattempo", nil
		}
		return "", s.PlanIn(ctx, tx, actor, el, toStr(ch.Before))
	case BulkLabels:
		_, _, err := s.bulkLabels(ctx, tx, actor, el, BulkCommand{Kind: BulkLabels, Add: toStrs(ch.Before), Remove: toStrs(ch.After)})
		return "", err
	}
	return "comando sconosciuto", nil
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func toStrs(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Contesto per la barra dei comandi

// BulkContext sono i valori che la barra dei comandi propone: persone, fasi, sprint, campi, etichette.
type BulkContext struct {
	Members []CtxMember `json:"members"`
	Phases  []string    `json:"phases"`
	Sprints []CtxSprint `json:"sprints"`
	Fields  []CtxField  `json:"fields"`
	Labels  []string    `json:"labels"`
}

// CtxMember è una persona tra cui scegliere nelle operazioni in blocco (BulkContext).
type CtxMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CtxSprint è uno sprint tra cui scegliere nelle operazioni in blocco (BulkContext).
type CtxSprint struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
}

// CtxField è un campo modificabile in blocco, con i valori ammessi se è a scelta; Multi dice se accetta più
// valori.
type CtxField struct {
	Key      string              `json:"key"`
	Name     string              `json:"name"`
	DataType string              `json:"data_type"`
	Multi    bool                `json:"multi"`
	Options  []engine.OptionView `json:"options,omitempty"`
}

// BulkContext raccoglie i valori ammessi (di uno spazio, se indicato per gli sprint).
//
// requests = true dà il contesto per le richieste (fasi e campi del tipo richiesta, nessuno sprint): serve alla
// selezione multipla della lista richieste.
func (s *Service) BulkContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, requests bool) (*BulkContext, error) {
	// Persone, fasi, campi e sprint ammessi: configurazione, che serve anche a chi lavora su alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	out := &BulkContext{Members: []CtxMember{}, Phases: []string{}, Sprints: []CtxSprint{}, Fields: []CtxField{}, Labels: []string{}}
	q := boardsql.New(tx)
	people, err := q.ActiveMembers(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		out.Members = append(out.Members, CtxMember(p))
	}
	seen := map[string]bool{}
	fieldIdx := map[string]int{}
	types := []string{core.RequestType}
	if !requests {
		var err error
		if types, err = core.WorkItemTypes(ctx, tx, true); err != nil {
			return nil, err
		}
	}
	for _, tk := range types {
		t, err := engine.LoadType(ctx, tx, tk)
		if err != nil {
			continue
		}
		for _, st := range t.States {
			if !seen[strings.ToLower(st.Name)] {
				seen[strings.ToLower(st.Name)] = true
				out.Phases = append(out.Phases, st.Name)
			}
		}
		fs, err := s.Eng.TypeFields(ctx, tx, tk)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			if f.Archived || slices.Contains([]string{"text", "element", "group"}, f.DataType) {
				continue
			}
			if _, ok := fieldIdx[f.Key]; ok {
				continue
			}
			fieldIdx[f.Key] = len(out.Fields)
			out.Fields = append(out.Fields, CtxField{Key: f.Key, Name: f.Name, DataType: f.DataType, Multi: f.Multi, Options: f.Options})
		}
	}
	var space *string
	if spaceKey != "" {
		upper := strings.ToUpper(spaceKey)
		space = &upper
	}
	// Le richieste non stanno negli sprint: con requests la lista resta vuota.
	choices, err := q.OpenSprintChoices(ctx, boardsql.OpenSprintChoicesParams{SpaceKey: space, Requests: requests})
	if err != nil {
		return nil, err
	}
	for _, c := range choices {
		out.Sprints = append(out.Sprints, CtxSprint(c))
	}
	if out.Labels, err = q.SharedTagNames(ctx); err != nil {
		return nil, err
	}
	return out, nil
}
